// 财务域接口回归检查。用法见 docs/testing/finance-uat/README.md。
//
//	go run ./docs/testing/finance-uat/scripts/api_check \
//	  -base http://localhost:29090/api/v1 -user uat_admin -pass Test123456 \
//	  -prefix UATPROJ -db 'postgres://...'
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

var (
	base   = flag.String("base", "http://localhost:29090/api/v1", "API 基地址")
	user   = flag.String("user", "uat_admin", "管理员账号")
	pass   = flag.String("pass", "Test123456", "管理员密码")
	prefix = flag.String("prefix", "UATPROJ", "测试数据前缀")
	dbDSN  = flag.String("db", "", "PostgreSQL DSN，可选；设置后检查迁移与数据一致性")
	delay  = flag.Duration("delay", 120*time.Millisecond, "每次请求间隔，避免限流")
	sched  = flag.Bool("sched", false, "触发并检查资产调度任务")
)

type client struct {
	base   string
	token  string
	http   *http.Client
	prefix string
	stamp  string

	pass, fail, skip int
	failures         []string
}

type apiResp struct {
	status int
	raw    []byte
	env    map[string]any
}

func (r apiResp) code() int {
	if v, ok := r.env["code"].(float64); ok {
		return int(v)
	}
	return -1
}

func (r apiResp) msg() string {
	m, _ := r.env["message"].(string)
	d, _ := r.env["detail"].(string)
	return strings.TrimSpace(m + " " + d)
}

func clip(b []byte) string {
	s := string(b)
	if len(s) > 500 {
		return s[:500] + "..."
	}
	return s
}

func (c *client) do(method, path string, body any) apiResp {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return apiResp{status: -1, raw: []byte(err.Error())}
		}
	}
	var last apiResp
	for attempt := 0; attempt < 4; attempt++ {
		if *delay > 0 {
			time.Sleep(*delay)
		}
		var rdr io.Reader
		if raw != nil {
			rdr = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, c.base+path, rdr)
		if err != nil {
			return apiResp{status: -1, raw: []byte(err.Error())}
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		if raw != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return apiResp{status: -1, raw: []byte(err.Error())}
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		last = apiResp{status: resp.StatusCode, raw: data}
		_ = json.Unmarshal(data, &last.env)
		if resp.StatusCode != http.StatusTooManyRequests {
			return last
		}
		time.Sleep(3 * time.Second)
	}
	return last
}

func (c *client) ok(name, method, path string, body any) (any, bool) {
	r := c.do(method, path, body)
	if r.status == 200 && r.code() == 0 {
		c.pass++
		fmt.Printf("PASS %s\n", name)
		return r.env["data"], true
	}
	c.fail++
	msg := fmt.Sprintf("FAIL %s | status=%d body=%s", name, r.status, clip(r.raw))
	c.failures = append(c.failures, msg)
	fmt.Println(msg)
	return nil, false
}

func (c *client) expectErr(name, method, path string, body any, contains string) bool {
	r := c.do(method, path, body)
	msg := r.msg()
	if r.status >= 400 && r.code() != 0 && (contains == "" || strings.Contains(msg, contains)) {
		c.pass++
		fmt.Printf("PASS %s\n", name)
		return true
	}
	c.fail++
	m := fmt.Sprintf("FAIL %s | 期望错误包含 %q，实际 status=%d body=%s", name, contains, r.status, clip(r.raw))
	c.failures = append(c.failures, m)
	fmt.Println(m)
	return false
}

func (c *client) skipf(name, detail string) {
	c.skip++
	fmt.Printf("SKIP %s | %s\n", name, detail)
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asList(v any) []any         { a, _ := v.([]any); return a }

func num(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case json.Number:
		f, _ := n.Float64()
		return f
	case string:
		var f float64
		_, _ = fmt.Sscanf(n, "%f", &f)
		return f
	}
	return 0
}

func str(v any) string { s, _ := v.(string); return s }
func get(m map[string]any, k string) any {
	if m == nil {
		return nil
	}
	return m[k]
}
func idOf(m map[string]any) int64 { return int64(num(get(m, "id"))) }

func (c *client) upload(path, filename string, data []byte, fields map[string]string) apiResp {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	fw, _ := w.CreateFormFile("file", filename)
	_, _ = fw.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return apiResp{status: -1, raw: []byte(err.Error())}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	out := apiResp{status: resp.StatusCode, raw: body}
	_ = json.Unmarshal(body, &out.env)
	return out
}

func (c *client) mcp(payload any, headers map[string]string) apiResp {
	raw, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", c.base+"/integration/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("Authorization") == "" && req.Header.Get("X-API-Key") == "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return apiResp{status: -1, raw: []byte(err.Error())}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return apiResp{status: resp.StatusCode, raw: body}
}

func (c *client) mcpCall(name string, args map[string]any) apiResp {
	return c.mcp(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}}, nil)
}

func (c *client) mcpCallWith(name string, args map[string]any, headers map[string]string) apiResp {
	return c.mcp(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args}}, headers)
}

func mcpResult(r apiResp) (map[string]any, bool) {
	var body struct {
		Result map[string]any `json:"result"`
		Error  map[string]any `json:"error"`
	}
	_ = json.Unmarshal(r.raw, &body)
	if r.status == 200 && body.Error == nil && body.Result != nil {
		if isErr, _ := body.Result["isError"].(bool); isErr {
			return body.Result, false
		}
		return body.Result, true
	}
	return nil, false
}

func main() {
	flag.Parse()
	c := &client{
		base:   strings.TrimRight(*base, "/"),
		http:   &http.Client{Timeout: 120 * time.Second},
		prefix: *prefix,
		stamp:  time.Now().Format("150405"),
	}
	fmt.Printf("=== 财务域接口检查 prefix=%s base=%s ===\n", c.prefix, c.base)

	health := c.do("GET", "/health/health", nil)
	if health.status == 200 {
		c.pass++
		fmt.Println("PASS 基础: 健康检查")
	} else {
		c.fail++
		c.failures = append(c.failures, "FAIL 基础: 健康检查")
		fmt.Printf("FAIL 基础: 健康检查 status=%d\n", health.status)
	}

	login := c.do("POST", "/auth/login", map[string]any{"username": *user, "password": *pass})
	if login.status != 200 || login.code() != 0 {
		fmt.Println("登录失败，终止:", clip(login.raw))
		os.Exit(1)
	}
	c.token = str(get(asMap(login.env["data"]), "access_token"))
	c.pass++
	fmt.Println("PASS 基础: 登录")

	if d, ok := c.ok("汇率: 状态接口", "GET", "/zzz-asset/fx-rates/status", nil); ok && len(asList(d)) > 0 {
		first := asMap(asList(d)[0])
		if str(get(first, "currency")) != "" && num(get(first, "rate_to_cny")) > 0 {
			c.pass++
			fmt.Println("PASS 汇率: 字段完整")
		}
	}

	// 主体
	sub, _ := c.ok("主体: 创建", "POST", "/zzz-asset/subjects", map[string]any{
		"name": c.prefix + "-SUB-" + c.stamp, "subject_type": "person", "currency": "CNY",
	})
	subjectID := idOf(asMap(sub))
	child, _ := c.ok("主体: 创建子主体", "POST", "/zzz-asset/subjects", map[string]any{
		"name": c.prefix + "-SUB-C-" + c.stamp, "parent_id": subjectID,
	})
	childID := idOf(asMap(child))
	if subjectID > 0 && childID > 0 {
		c.expectErr("主体: 成环拒绝", "PUT", fmt.Sprintf("/zzz-asset/subjects/%d", subjectID), map[string]any{"parent_id": childID}, "环")
		c.expectErr("主体: 有子主体不可删除", "DELETE", fmt.Sprintf("/zzz-asset/subjects/%d", subjectID), nil, "子主体")
	}

	// 账户 6 字段
	acc6, _ := c.ok("账户: 6 字段创建", "POST", "/zzz-asset/accounts", map[string]any{
		"name": c.prefix + "-ACC6-" + c.stamp, "account_type": "bank_card", "institution": "UAT Bank",
		"currency": "CNY", "subject_id": subjectID, "ownership": "joint",
		"include_in_stats": false, "share_scope": "household", "bill_currency": "USD", "liquidity_class": "long_term",
	})
	acc6ID := idOf(asMap(acc6))
	if acc6ID > 0 {
		m := asMap(acc6)
		if str(get(m, "ownership")) == "joint" && get(m, "include_in_stats") == false &&
			str(get(m, "share_scope")) == "household" && str(get(m, "bill_currency")) == "USD" {
			c.pass++
			fmt.Println("PASS 账户: 6 字段保存")
		} else {
			c.fail++
			fmt.Println("FAIL 账户: 6 字段保存")
		}
	}

	bank, _ := c.ok("账户: 银行", "POST", "/zzz-asset/accounts", map[string]any{
		"name": c.prefix + "-BANK-" + c.stamp, "account_type": "bank_card", "currency": "CNY", "subject_id": subjectID,
	})
	bankID := idOf(asMap(bank))
	expense, _ := c.ok("账户: 费用科目", "POST", "/zzz-asset/accounts", map[string]any{
		"name": c.prefix + "-EXP-" + c.stamp, "account_type": "expense", "currency": "CNY", "subject_id": subjectID,
	})
	expenseID := idOf(asMap(expense))
	usd, _ := c.ok("账户: 美元", "POST", "/zzz-asset/accounts", map[string]any{
		"name": c.prefix + "-USD-" + c.stamp, "account_type": "bank_card", "currency": "USD", "subject_id": subjectID,
	})
	usdID := idOf(asMap(usd))

	c.expectErr("账户: 系统科目不可删除", "DELETE", fmt.Sprintf("/zzz-asset/accounts/%d", expenseID), nil, "系统科目")
	if bankID > 0 && usdID > 0 {
		c.ok("账户: 关联资金链", "PUT", fmt.Sprintf("/zzz-asset/accounts/%d", bankID), map[string]any{"linked_account_id": usdID})
		c.expectErr("账户: 资金链成环拒绝", "PUT", fmt.Sprintf("/zzz-asset/accounts/%d", usdID), map[string]any{"linked_account_id": bankID}, "环")
		c.ok("账户: 解除资金链", "PUT", fmt.Sprintf("/zzz-asset/accounts/%d", bankID), map[string]any{"linked_account_id": 0})
	}

	cat, _ := c.ok("分类: 创建支出分类", "POST", "/zzz-asset/categories", map[string]any{
		"kind": "expense", "name": c.prefix + "-CAT-" + c.stamp,
	})
	catID := idOf(asMap(cat))

	// 凭证
	c.expectErr("凭证: 不平衡拒绝", "POST", "/zzz-asset/journals", map[string]any{
		"entry_type": "expense", "occurred_at": "2026-12-14", "subject_id": subjectID,
		"postings": []any{
			map[string]any{"account_id": bankID, "amount": "-10"},
			map[string]any{"account_id": expenseID, "amount": "9"},
		},
	}, "不平衡")

	xyz, _ := c.ok("凭证: 无汇率币种账户", "POST", "/zzz-asset/accounts", map[string]any{
		"name": c.prefix + "-XYZ-" + c.stamp, "account_type": "bank_card", "currency": "XYZ", "subject_id": subjectID,
	})
	xyzID := idOf(asMap(xyz))
	if xyzID > 0 {
		c.expectErr("凭证: 缺汇率拒绝", "POST", "/zzz-asset/journals", map[string]any{
			"entry_type": "expense", "occurred_at": "2026-12-14", "subject_id": subjectID,
			"postings": []any{
				map[string]any{"account_id": xyzID, "amount": "-10"},
				map[string]any{"account_id": expenseID, "amount": "10"},
			},
		}, "汇率")
	}

	jr, _ := c.ok("凭证: 创建并归类", "POST", "/zzz-asset/journals", map[string]any{
		"entry_type": "expense", "occurred_at": "2026-12-14", "posted_at": "2026-12-15",
		"subject_id": subjectID, "source": "manual", "external_id": c.prefix + "-J-" + c.stamp,
		"postings": []any{
			map[string]any{"account_id": bankID, "amount": "-100", "category_id": catID},
			map[string]any{"account_id": expenseID, "amount": "100", "category_id": catID},
		},
	})
	journalID := idOf(asMap(jr))
	if journalID > 0 {
		c.pass++
		categoryRefOK := func() bool {
			r := c.do("DELETE", fmt.Sprintf("/zzz-asset/categories/%d", catID), nil)
			return r.status >= 400 && strings.Contains(r.msg(), "分类")
		}
		if categoryRefOK() {
			c.pass++
			fmt.Println("PASS 分类: 被凭证引用不可删除")
		} else {
			c.fail++
			fmt.Println("FAIL 分类: 被凭证引用不可删除")
		}
		again, _ := c.ok("凭证: external_id 幂等", "POST", "/zzz-asset/journals", map[string]any{
			"entry_type": "expense", "occurred_at": "2026-12-14", "subject_id": subjectID, "source": "manual",
			"external_id": c.prefix + "-J-" + c.stamp,
			"postings": []any{
				map[string]any{"account_id": bankID, "amount": "-100"},
				map[string]any{"account_id": expenseID, "amount": "100"},
			},
		})
		if idOf(asMap(again)) == journalID {
			c.pass++
			fmt.Println("PASS 凭证: 幂等返回原凭证")
		}
		got, _ := c.ok("凭证: 详情", "GET", fmt.Sprintf("/zzz-asset/journals/%d", journalID), nil)
		if strings.HasPrefix(str(get(asMap(got), "occurred_at")), "2026-12-14") {
			c.pass++
			fmt.Println("PASS 凭证: 双日期")
		}
	}

	if usdID > 0 && expenseID > 0 {
		cross, _ := c.ok("凭证: 跨币种", "POST", "/zzz-asset/journals", map[string]any{
			"entry_type": "expense", "occurred_at": "2026-12-14", "subject_id": subjectID, "source": "manual",
			"external_id": c.prefix + "-CROSS-" + c.stamp,
			"postings": []any{
				map[string]any{"account_id": usdID, "amount": "-10", "currency": "USD", "amount_cny": "-70"},
				map[string]any{"account_id": expenseID, "amount": "70", "currency": "CNY"},
			},
		})
		if m := asMap(cross); m != nil {
			sum := 0.0
			for _, p := range asList(get(m, "postings")) {
				sum += num(get(asMap(p), "amount_cny"))
			}
			if sum == 0 {
				c.pass++
				fmt.Println("PASS 凭证: 跨币种平衡")
			}
		}
	}

	if bankID > 0 && usdID > 0 {
		c.ok("凭证: 转账", "POST", "/zzz-asset/journals/transfer", map[string]any{
			"from_account_id": bankID, "to_account_id": usdID, "amount": "7", "to_amount": "1",
			"occurred_at": "2026-12-14", "external_id": c.prefix + "-TR-" + c.stamp,
		})
	}

	if journalID > 0 {
		before, _ := c.ok("凭证: 删除前余额", "GET", fmt.Sprintf("/zzz-asset/accounts/%d", bankID), nil)
		c.ok("凭证: 删除到回收站", "DELETE", fmt.Sprintf("/zzz-asset/journals/%d", journalID), map[string]any{"reason": "UAT check"})
		trash, _ := c.ok("凭证: 回收站列表", "GET", "/zzz-asset/journals/trash", nil)
		var trashID int64
		for _, it := range asList(trash) {
			m := asMap(it)
			if int64(num(get(m, "journal_id"))) == journalID {
				trashID = idOf(m)
			}
		}
		if trashID > 0 {
			c.pass++
			fmt.Println("PASS 凭证: 回收站包含已删凭证")
			c.ok("凭证: 恢复", "POST", fmt.Sprintf("/zzz-asset/journals/trash/%d/restore", trashID), nil)
			after, _ := c.ok("凭证: 恢复后余额", "GET", fmt.Sprintf("/zzz-asset/accounts/%d", bankID), nil)
			if num(get(asMap(before), "balance")) == num(get(asMap(after), "balance")) {
				c.pass++
				fmt.Println("PASS 凭证: 恢复后余额还原")
			}
		}
	}

	if rec, ok := c.ok("凭证: 对账", "GET", "/zzz-asset/journals/reconciliation", nil); ok {
		if num(get(asMap(rec), "diff_count")) == 0 {
			c.pass++
			fmt.Println("PASS 凭证: 对账无差异")
		}
	}

	// 预算
	c.expectErr("预算: 非法 period_key", "POST", "/zzz-asset/budgets", map[string]any{
		"name": c.prefix + "-BAD-" + c.stamp, "period_type": "month", "period_key": "2026-13", "amount": "10",
	}, "period")
	c.expectErr("预算: 非法 period_type", "POST", "/zzz-asset/budgets", map[string]any{
		"name": c.prefix + "-BAD2-" + c.stamp, "period_type": "week", "period_key": "2026-12", "amount": "10",
	}, "period")
	budget, _ := c.ok("预算: 创建", "POST", "/zzz-asset/budgets", map[string]any{
		"name": c.prefix + "-BUD-" + c.stamp, "period_type": "month", "period_key": "2026-12",
		"amount": "50", "category_id": catID, "subject_id": subjectID,
	})
	budgetID := idOf(asMap(budget))
	if budgetID > 0 {
		progress, _ := c.ok("预算: 进度", "GET", "/zzz-asset/budgets/progress?period_type=month&period_key=2026-12", nil)
		found := false
		exceeded := false
		usage := ""
		for _, it := range asList(progress) {
			m := asMap(it)
			if int64(num(get(m, "budget_id"))) == budgetID {
				found = true
				exceeded, _ = get(m, "exceeded").(bool)
				usage = str(get(m, "usage_percent"))
			}
		}
		if found && exceeded && num(usage) > 100 {
			c.pass++
			fmt.Println("PASS 预算: 超支与使用率")
		} else {
			c.fail++
			fmt.Println("FAIL 预算: 超支与使用率")
		}
	}

	// 保险
	policy, _ := c.ok("保险: 创建保单", "POST", "/zzz-asset/insurance/policies", map[string]any{
		"name": c.prefix + "-POL-" + c.stamp, "insurer": "UAT", "premium_amount": "100", "currency": "CNY",
		"payment_frequency": "monthly", "start_date": "2026-12-14", "next_payment_date": "2026-12-14",
		"subject_id": subjectID, "attachments": []any{map[string]any{"name": "uat.pdf", "size": 12, "url": "/files/uat"}},
	})
	policyID := idOf(asMap(policy))
	if policyID > 0 {
		m := asMap(policy)
		attachments := asList(get(m, "attachments"))
		if len(attachments) == 1 {
			c.pass++
			fmt.Println("PASS 保险: 附件保存")
		}
		c.ok("保险: 清空附件", "PUT", fmt.Sprintf("/zzz-asset/insurance/policies/%d", policyID), map[string]any{"attachments": []any{}})
		premiums, _ := c.ok("保险: 生成期次", "POST", fmt.Sprintf("/zzz-asset/insurance/policies/%d/premiums", policyID), map[string]any{
			"count": 2, "start_date": "2026-12-14",
		})
		if len(asList(premiums)) > 0 {
			pid := idOf(asMap(asList(premiums)[0]))
			c.ok("保险: CNY 缴费", "POST", fmt.Sprintf("/zzz-asset/insurance/premiums/%d/pay", pid), map[string]any{
				"account_id": bankID, "paid_date": "2026-12-14",
			})
			c.expectErr("保险: 重复缴费拒绝", "POST", fmt.Sprintf("/zzz-asset/insurance/premiums/%d/pay", pid), map[string]any{
				"account_id": bankID, "paid_date": "2026-12-14",
			}, "已缴")
		}
	}

	// 报表
	if annual, ok := c.ok("报表: 年度", "GET", "/zzz-asset/reports/annual?year=2026", nil); ok {
		if len(asList(get(asMap(annual), "months"))) == 12 {
			c.pass++
			fmt.Println("PASS 报表: 12 个月")
		}
	}
	c.ok("报表: 空年度", "GET", "/zzz-asset/reports/annual?year=1999", nil)
	tax := c.do("GET", fmt.Sprintf("/zzz-asset/reports/tax/export?year=2026&subject_id=%d", subjectID), nil)
	if tax.status == 200 && len(tax.raw) >= 3 && tax.raw[0] == 0xEF && tax.raw[1] == 0xBB && tax.raw[2] == 0xBF {
		c.pass++
		fmt.Println("PASS 报表: 税务 CSV BOM")
	} else {
		c.fail++
		fmt.Println("FAIL 报表: 税务 CSV BOM")
	}

	// IA
	ia, _ := c.ok("IA: 创建账户", "POST", "/zzz-ia/accounts", map[string]any{
		"name": c.prefix + "-IA-" + c.stamp, "type": "broker", "currency": "CNY", "subject_id": subjectID,
	})
	iaID := str(get(asMap(ia), "id"))
	if iaID != "" {
		listed, _ := c.ok("IA: 主体过滤", "GET", fmt.Sprintf("/zzz-ia/accounts?subject_id=%d&page=1&page_size=20", subjectID), nil)
		found := false
		for _, it := range asList(get(asMap(listed), "items")) {
			if str(get(asMap(it), "id")) == iaID {
				found = true
			}
		}
		if found {
			c.pass++
			fmt.Println("PASS IA: 账户按主体过滤")
		}
		c.ok("IA: 清除主体", "PUT", "/zzz-ia/accounts/"+iaID, map[string]any{"subject_id": 0})
		detail, _ := c.ok("IA: 账户详情", "GET", "/zzz-ia/accounts/"+iaID, nil)
		if get(asMap(detail), "subject_id") == nil {
			c.pass++
			fmt.Println("PASS IA: 主体清除")
		}
		c.ok("IA: 恢复主体", "PUT", "/zzz-ia/accounts/"+iaID, map[string]any{"subject_id": subjectID})
	}

	asset, _ := c.ok("IA: 创建标的", "POST", "/zzz-ia/assets", map[string]any{
		"code": fmt.Sprintf("9%06d", time.Now().UnixNano()%1000000), "name": c.prefix + "-ASSET-" + c.stamp,
		"asset_type": "stock", "market": "CN-SH", "currency": "CNY",
	})
	assetID := str(get(asMap(asset), "id"))
	if iaID != "" && assetID != "" {
		tx, _ := c.ok("IA: 创建交易", "POST", "/zzz-ia/transactions", map[string]any{
			"account_id": iaID, "asset_id": assetID, "trade_type": "buy",
			"shares": 100, "price": 10, "fee": 5, "trade_at": "2026-12-14 10:00:00", "status": "pending",
		})
		txID := str(get(asMap(tx), "id"))
		if txID != "" {
			c.ok("IA: 确认交易", "POST", "/zzz-ia/transactions/"+txID+"/confirm", nil)
			positions, _ := c.ok("IA: 持仓", "GET", "/zzz-ia/positions?account_id="+iaID, nil)
			has := false
			for _, it := range asList(positions) {
				if num(get(asMap(it), "shares")) == 100 {
					has = true
				}
			}
			if has {
				c.pass++
				fmt.Println("PASS IA: 确认后持仓 100 股")
			}
			c.ok("IA: 删除交易", "DELETE", "/zzz-ia/transactions/"+txID, nil)
		}
		c.ok("IA: 现金流水", "POST", "/zzz-ia/cash-flows", map[string]any{
			"account_id": iaID, "flow_type": "deposit", "amount": 1000, "currency": "CNY", "flow_date": "2026-12-14",
		})
		c.ok("IA: 费用", "POST", "/zzz-ia/fees", map[string]any{
			"account_id": iaID, "fee_type": "commission", "amount": 5, "currency": "CNY", "charge_date": "2026-12-14",
		})
	}

	if iaID != "" {
		payload := map[string]any{"account_id": iaID, "auto_create": true, "transactions": []any{map[string]any{
			"trade_date": "2026-12-14", "trade_type": "buy", "code": "000001", "market": "CN-SZ",
			"name": "UAT", "asset_type": "stock", "shares": 100, "price": 10, "fee": 5,
		}}}
		c.ok("IA: JSON 导入", "POST", "/zzz-ia/import/transactions/json", payload)
		dup, _ := c.ok("IA: JSON 重复导入", "POST", "/zzz-ia/import/transactions/json", payload)
		if num(get(asMap(dup), "duplicates")) == 1 {
			c.pass++
			fmt.Println("PASS IA: JSON 查重")
		}
		csvText := "trade_date,trade_type,code,market,name,asset_type,shares,price,fee\n2026-12-14,buy,600001,CN-SH,UAT,stock,100,10,5\n"
		c.ok("IA: CSV 文本导入", "POST", "/zzz-ia/import/transactions", map[string]any{"account_id": iaID, "csv": csvText, "auto_create": true})
		bad := c.do("POST", "/zzz-ia/import/transactions", map[string]any{
			"account_id": iaID, "auto_create": true,
			"csv": "trade_date,trade_type,code,market,name,asset_type,shares,price,fee\n2026-12-14,buy,600002,CN-SH,UAT,stock,abc,10,5\n",
		})
		if (bad.status >= 400 && strings.Contains(bad.msg(), "第 2 行")) || (bad.status == 200 && bad.code() == 0 && strings.Contains(string(bad.raw), "第 2 行")) {
			c.pass++
			fmt.Println("PASS IA: 错误行行号")
		} else {
			c.fail++
			fmt.Println("FAIL IA: 错误行行号")
		}
		gbk := "trade_date,trade_type,code,market,name,asset_type,shares,price,fee\r\n2026-12-14,buy,600003,CN-SH,贵州茅台,stock,10,100,1\r\n"
		gbkBytes, _ := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(gbk))
		if r := c.upload("/zzz-ia/import/transactions", "uat-gbk.csv", gbkBytes, map[string]string{"account_id": iaID, "auto_create": "true"}); r.status == 200 && r.code() == 0 {
			c.pass++
			fmt.Println("PASS IA: GBK 导入")
		} else {
			c.fail++
			fmt.Println("FAIL IA: GBK 导入")
		}
		f := excelize.NewFile()
		sheet := f.GetSheetName(0)
		rows := [][]any{
			{"trade_date", "trade_type", "code", "market", "name", "asset_type", "shares", "price", "fee"},
			{"2026-12-14", "buy", "600004", "CN-SH", "UAT", "stock", 10, 20, 1},
		}
		for i, row := range rows {
			cell, _ := excelize.CoordinatesToCellName(1, i+1)
			_ = f.SetSheetRow(sheet, cell, &row)
		}
		var xbuf bytes.Buffer
		_ = f.Write(&xbuf)
		if r := c.upload("/zzz-ia/import/transactions", "uat.xlsx", xbuf.Bytes(), map[string]string{"account_id": iaID, "auto_create": "true"}); r.status == 200 && r.code() == 0 {
			c.pass++
			fmt.Println("PASS IA: XLSX 导入")
		} else {
			c.fail++
			fmt.Println("FAIL IA: XLSX 导入")
		}
		xls := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 256)...)
		if r := c.upload("/zzz-ia/import/transactions", "uat.xls", xls, map[string]string{"account_id": iaID}); r.status >= 400 && strings.Contains(r.msg(), "另存") {
			c.pass++
			fmt.Println("PASS IA: 旧版 XLS 提示")
		} else {
			c.fail++
			fmt.Println("FAIL IA: 旧版 XLS 提示")
		}
	}

	for _, ep := range []string{
		"/zzz-ia/overview", "/zzz-ia/positions", "/zzz-ia/advice", "/zzz-ia/analytics/equity-curve",
		"/zzz-ia/analytics/returns", "/zzz-ia/analytics/trades-review", "/zzz-ia/analytics/risk",
		"/zzz-ia/analytics/fees", "/zzz-ia/analytics/dividends", "/zzz-ia/analytics/index-analysis",
		"/zzz-ia/allocations", "/zzz-ia/allocations/review", "/zzz-ia/alerts", "/zzz-ia/dca-plans",
	} {
		c.ok("IA 接口 "+ep, "GET", ep, nil)
	}

	// 使用真实标的验证腾讯备用源/定投（600519 通常存在）
	dcaAsset := c.findAsset("600519")
	if dcaAsset == "" && iaID != "" {
		a, _ := c.ok("IA: 创建茅台标的", "POST", "/zzz-ia/assets", map[string]any{
			"code": "600519", "name": "贵州茅台", "asset_type": "stock", "market": "CN-SH", "currency": "CNY",
		})
		dcaAsset = str(get(asMap(a), "id"))
	}
	if dcaAsset != "" {
		r := c.do("GET", "/zzz-ia/analytics/dca-simulate?asset_id="+dcaAsset+"&cycle=monthly&exec_day=1&amount=1000&start=2026-01-01", nil)
		if r.status == 200 && r.code() == 0 {
			c.pass++
			fmt.Println("PASS IA: 定投模拟/行情回退")
		} else if r.code() == 42303 {
			c.skipf("IA: 定投模拟", "上游行情不可用")
		} else {
			c.fail++
			fmt.Println("FAIL IA: 定投模拟", clip(r.raw))
		}
	}

	// MCP
	initR := c.mcp(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "uat", "version": "1"},
	}}, nil)
	var initBody struct {
		Result map[string]any `json:"result"`
	}
	_ = json.Unmarshal(initR.raw, &initBody)
	if initR.status == 200 && initBody.Result != nil {
		c.pass++
		fmt.Println("PASS MCP: initialize")
	} else {
		c.fail++
		fmt.Println("FAIL MCP: initialize")
	}
	toolsR := c.mcp(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}}, nil)
	var toolsBody struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	_ = json.Unmarshal(toolsR.raw, &toolsBody)
	names := map[string]bool{}
	for _, t := range toolsBody.Result.Tools {
		names[str(get(t, "name"))] = true
	}
	for _, want := range []string{"asset_fx_sync", "asset_journal_create", "ia_import_transactions_json", "asset_insurance_premium_pay"} {
		if names[want] || names[strings.ReplaceAll(want, "_", ".")] {
			c.pass++
			fmt.Println("PASS MCP: tools/list 包含 " + want)
		} else {
			c.fail++
			fmt.Println("FAIL MCP: tools/list 缺少 " + want)
		}
	}
	if bankID > 0 && expenseID > 0 {
		if _, ok := mcpResult(c.mcpCall("asset.journal.create", map[string]any{
			"entry_type": "expense", "occurred_at": "2026-12-14", "subject_id": subjectID, "source": "openclaw",
			"external_id": c.prefix + "-MCPJ-" + c.stamp,
			"postings": []any{
				map[string]any{"account_id": bankID, "amount": "-3"},
				map[string]any{"account_id": expenseID, "amount": "3"},
			},
		})); ok {
			c.pass++
			fmt.Println("PASS MCP: asset.journal.create")
		} else {
			c.fail++
			fmt.Println("FAIL MCP: asset.journal.create")
		}
	}
	if r := c.mcpCall("asset.journal.create", map[string]any{"entry_type": "expense"}); r.status == 200 {
		var b struct {
			Result map[string]any `json:"result"`
			Error  map[string]any `json:"error"`
		}
		_ = json.Unmarshal(r.raw, &b)
		if b.Error != nil || (b.Result != nil && b.Result["isError"] == true) {
			c.pass++
			fmt.Println("PASS MCP: 错误参数明确返回")
		} else {
			c.fail++
			fmt.Println("FAIL MCP: 错误参数明确返回")
		}
	}
	big := strings.Repeat("a", 1024*1024+100)
	if r := c.mcp(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "asset.journal.create", "arguments": map[string]any{"note": big}}}, nil); r.status == http.StatusRequestEntityTooLarge {
		c.pass++
		fmt.Println("PASS MCP: 1MB 限制")
	} else {
		c.fail++
		fmt.Println("FAIL MCP: 1MB 限制")
	}

	// API Key scope
	readKey := ""
	if d, ok := c.ok("鉴权: 创建 read Key", "POST", "/auth/api-keys", map[string]any{
		"name": c.prefix + "-read-" + c.stamp, "scopes": "owner:read",
	}); ok {
		readKey = str(get(asMap(d), "raw_key"))
	}
	if readKey != "" {
		r := c.mcp(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/list", "params": map[string]any{}},
			map[string]string{"X-API-Key": readKey})
		if r.status == 200 {
			c.pass++
			fmt.Println("PASS 鉴权: read Key tools/list")
		}
		wr := c.mcpCallWith("asset.fx.sync", map[string]any{}, map[string]string{"X-API-Key": readKey})
		var body struct {
			Result map[string]any `json:"result"`
			Error  map[string]any `json:"error"`
		}
		_ = json.Unmarshal(wr.raw, &body)
		if wr.status == 403 || body.Error != nil || (body.Result != nil && body.Result["isError"] == true) {
			c.pass++
			fmt.Println("PASS 鉴权: read Key 不可写")
		} else {
			c.fail++
			fmt.Println("FAIL 鉴权: read Key 不可写")
		}
	}

	// viewer/editor
	viewerID, editorID := c.createUser("viewer"), c.createUser("editor")
	if editorID > 0 && subjectID > 0 {
		c.ok("鉴权: editor 加入主体", "POST", fmt.Sprintf("/zzz-asset/subjects/%d/members", subjectID), map[string]any{"user_id": editorID, "role": "editor"})
	}
	if viewerID > 0 {
		vt := c.loginAs(c.prefix + "_viewer_" + c.stamp)
		if vt != "" {
			if r := c.authGet(vt, "/zzz-asset/accounts"); r.status == 200 {
				c.pass++
				fmt.Println("PASS 鉴权: viewer 可读")
			}
			if r := c.authJSON(vt, "POST", "/zzz-asset/accounts", map[string]any{"name": "UAT-FORBID", "account_type": "bank_card"}); r.status == 403 {
				c.pass++
				fmt.Println("PASS 鉴权: viewer 写 403")
			}
			if bankID > 0 {
				if r := c.authGet(vt, fmt.Sprintf("/zzz-asset/accounts/%d", bankID)); r.status == 403 {
					c.pass++
					fmt.Println("PASS 鉴权: viewer 非成员 403")
				}
			}
			c.ok("鉴权: viewer 加入主体", "POST", fmt.Sprintf("/zzz-asset/subjects/%d/members", subjectID), map[string]any{"user_id": viewerID, "role": "viewer"})
			if bankID > 0 {
				if r := c.authGet(vt, fmt.Sprintf("/zzz-asset/accounts/%d", bankID)); r.status == 200 {
					c.pass++
					fmt.Println("PASS 鉴权: viewer 成员可读")
				}
			}
		}
	}
	if editorID > 0 {
		et := c.loginAs(c.prefix + "_editor_" + c.stamp)
		if et != "" && acc6ID > 0 {
			if r := c.authJSON(et, "PUT", fmt.Sprintf("/zzz-asset/accounts/%d", acc6ID), map[string]any{"note": "editor"}); r.status == 200 {
				c.pass++
				fmt.Println("PASS 鉴权: editor 可写")
			}
			if bankID > 0 {
				if r := c.authJSON(et, "DELETE", fmt.Sprintf("/zzz-asset/accounts/%d", bankID), nil); r.status == 403 {
					c.pass++
					fmt.Println("PASS 鉴权: editor 不可删除")
				}
			}
		}
	}

	// 调度
	tasks, _ := c.ok("调度: 任务列表", "GET", "/scheduler/tasks", nil)
	assetTasks := []map[string]any{}
	for _, it := range asList(tasks) {
		m := asMap(it)
		if strings.HasPrefix(str(get(m, "name")), "asset_") {
			assetTasks = append(assetTasks, m)
		}
	}
	if len(assetTasks) >= 4 {
		c.pass++
		fmt.Printf("PASS 调度: 资产任务 %d 个\n", len(assetTasks))
	} else {
		c.fail++
		fmt.Printf("FAIL 调度: 资产任务仅 %d 个\n", len(assetTasks))
	}
	if *sched {
		for _, t := range assetTasks {
			tid := idOf(t)
			c.ok("调度: 触发 "+str(get(t, "name")), "POST", fmt.Sprintf("/scheduler/tasks/%d/run", tid), nil)
		}
		time.Sleep(8 * time.Second)
		for _, t := range assetTasks {
			logs, _ := c.ok("调度: 日志 "+str(get(t, "name")), "GET", fmt.Sprintf("/scheduler/tasks/%d/logs", idOf(t)), nil)
			list := asList(get(asMap(map[string]any{"items": logs}), "items"))
			if list == nil {
				list = asList(logs)
			}
			if len(list) > 0 && str(get(asMap(list[0]), "status")) == "success" {
				c.pass++
				fmt.Println("PASS 调度: 最近执行 success")
			}
		}
	}

	// 数据库
	if *dbDSN != "" {
		c.checkDB()
	} else {
		c.skipf("数据库: 一致性", "未设置 -db")
	}

	fmt.Printf("\n=== 结果: pass=%d fail=%d skip=%d ===\n", c.pass, c.fail, c.skip)
	if c.fail > 0 {
		fmt.Println("失败列表:")
		for _, f := range c.failures {
			fmt.Println(" -", f)
		}
		fmt.Printf("\n清理测试数据: go run ./docs/testing/finance-uat/scripts/cleanup -db '<DSN>' -prefix %s\n", c.prefix)
		os.Exit(1)
	}
	fmt.Printf("\n清理测试数据: go run ./docs/testing/finance-uat/scripts/cleanup -db '<DSN>' -prefix %s\n", c.prefix)
}

func (c *client) findAsset(code string) string {
	r := c.do("GET", "/zzz-ia/assets?keyword="+code+"&page=1&page_size=10", nil)
	if r.code() != 0 {
		return ""
	}
	for _, it := range asList(get(asMap(r.env["data"]), "items")) {
		m := asMap(it)
		if str(get(m, "code")) == code {
			return str(get(m, "id"))
		}
	}
	return ""
}

func (c *client) createUser(role string) int64 {
	username := c.prefix + "_" + role + "_" + c.stamp
	u, ok := c.ok("鉴权: 创建 "+role, "POST", "/auth/users", map[string]any{
		"username": username, "password": "Test123456", "role": "user",
	})
	if !ok {
		return 0
	}
	uid := idOf(asMap(u))
	if uid <= 0 {
		return 0
	}
	c.ok("鉴权: 设置 "+role+" 角色", "PUT", fmt.Sprintf("/auth/users/%d/roles", uid), map[string]any{"roles": []any{role}})
	return uid
}

func (c *client) loginAs(username string) string {
	r := c.do("POST", "/auth/login", map[string]any{"username": username, "password": "Test123456"})
	if r.status == 200 && r.code() == 0 {
		return str(get(asMap(r.env["data"]), "access_token"))
	}
	return ""
}

func (c *client) authGet(token, path string) apiResp {
	return c.authJSON(token, "GET", path, nil)
}

func (c *client) authJSON(token, method, path string, body any) apiResp {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rdr)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return apiResp{status: -1, raw: []byte(err.Error())}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := apiResp{status: resp.StatusCode, raw: raw}
	_ = json.Unmarshal(raw, &out.env)
	return out
}

func (c *client) checkDB() {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, *dbDSN)
	if err != nil {
		c.skipf("数据库: 连接", err.Error())
		return
	}
	defer conn.Close(ctx)
	_, _ = conn.Exec(ctx, "SET search_path TO gobackendcore, public")

	var migrations int
	if err := conn.QueryRow(ctx, "SELECT COUNT(*) FROM _migrations WHERE version BETWEEN 20 AND 27").Scan(&migrations); err != nil {
		c.fail++
		fmt.Println("FAIL 数据库: 迁移检查", err)
	} else if migrations == 8 {
		c.pass++
		fmt.Println("PASS 数据库: 迁移 020–027")
	} else {
		c.fail++
		fmt.Printf("FAIL 数据库: 迁移 020–027 仅 %d 个\n", migrations)
	}

	var unbalanced int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM zzz_asset_journal j WHERE j.status='posted'
		AND ABS(COALESCE((SELECT SUM(p.amount_cny) FROM zzz_asset_posting p WHERE p.journal_id=j.id),0)) > 0.01`).Scan(&unbalanced); err != nil {
		c.fail++
		fmt.Println("FAIL 数据库: 凭证平衡", err)
	} else if unbalanced == 0 {
		c.pass++
		fmt.Println("PASS 数据库: 已过账凭证平衡")
	} else {
		c.fail++
		fmt.Printf("FAIL 数据库: 不平衡凭证 %d 张\n", unbalanced)
	}

	var badBalance int
	err = conn.QueryRow(ctx, `SELECT COUNT(*) FROM zzz_asset_account a
		WHERE a.deleted=false AND a.name LIKE $1
		AND ABS(a.balance - COALESCE((SELECT SUM(p.amount) FROM zzz_asset_posting p
			JOIN zzz_asset_journal j ON j.id=p.journal_id
			WHERE p.account_id=a.id AND j.status='posted'),0)) > 0.01`, c.prefix+"%").Scan(&badBalance)
	if err != nil {
		c.fail++
		fmt.Println("FAIL 数据库: 账户余额", err)
	} else if badBalance == 0 {
		c.pass++
		fmt.Println("PASS 数据库: 测试账户余额=分录合计")
	} else {
		c.fail++
		fmt.Printf("FAIL 数据库: 不一致账户 %d 个\n", badBalance)
	}
}
