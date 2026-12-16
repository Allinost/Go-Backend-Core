// Package quote 腾讯行情备用源：东方财富不可用时提供 A 股/ETF/港股实时行情与日 K 线。
package quote

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	pkgNet "github.com/Allinost/go-backend-core/pkg/net"
)

const (
	tencentQuoteURL = "https://qt.gtimg.cn/q=%s"
	tencentKlineURL = "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=%s,day,%s,%s,%d,qfq"
)

// TencentProvider 腾讯证券行情提供方。
type TencentProvider struct {
	client *pkgNet.HTTPClient
}

// NewTencentProvider 创建腾讯行情提供方。
func NewTencentProvider(client *pkgNet.HTTPClient) *TencentProvider {
	return &TencentProvider{client: client}
}

// Name 数据源名称。
func (p *TencentProvider) Name() string { return "tencent" }

// Support 支持沪深股票/ETF、港股与美股。
func (p *TencentProvider) Support(asset AssetInfo) bool {
	if asset.AssetType != "stock" && asset.AssetType != "etf" {
		return false
	}
	if providerSymbol(asset, "tencent") != "" {
		return true
	}
	_, ok := tencentCode(asset.Market, asset.Code)
	return ok
}

// Fetch 拉取实时行情。
func (p *TencentProvider) Fetch(ctx context.Context, asset AssetInfo) (*Quote, error) {
	code := providerSymbol(asset, "tencent")
	if code == "" {
		var ok bool
		code, ok = tencentCode(asset.Market, asset.Code)
		if !ok {
			return nil, fmt.Errorf("quote: tencent 不支持 %s.%s", asset.Market, asset.Code)
		}
	}
	resp, err := p.client.Get(ctx, fmt.Sprintf(tencentQuoteURL, code))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("quote: tencent HTTP %d", resp.StatusCode)
	}
	q, err := parseTencentQuote(resp.Body, code)
	if err != nil {
		return nil, err
	}
	q.Code = asset.Code
	return q, nil
}

func tencentCode(market, code string) (string, bool) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", false
	}
	switch market {
	case "CN-SH":
		return "sh" + code, true
	case "CN-SZ":
		return "sz" + code, true
	case "HK":
		for len(code) < 5 {
			code = "0" + code
		}
		return "hk" + code, true
	case "US":
		return "us" + strings.ToUpper(code), true
	}
	return "", false
}

func tencentCodeFromSecid(secid string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(secid), ".", 2)
	if len(parts) != 2 || parts[1] == "" {
		return "", false
	}
	switch parts[0] {
	case "1":
		return "sh" + parts[1], true
	case "0":
		return "sz" + parts[1], true
	case "116":
		code := parts[1]
		for len(code) < 5 {
			code = "0" + code
		}
		return "hk" + code, true
	case "105", "106", "107":
		return "us" + strings.ToUpper(parts[1]), true
	}
	return "", false
}

// parseTencentQuote 解析 qt.gtimg.cn 的 `v_sh600000="..."` 文本。
func parseTencentQuote(body []byte, code string) (*Quote, error) {
	text := string(body)
	if !utf8.Valid(body) {
		decoded, err := simplifiedchinese.GBK.NewDecoder().String(text)
		if err == nil {
			text = decoded
		}
	}
	marker := "v_" + code + "=\""
	idx := strings.Index(text, marker)
	if idx < 0 {
		// 兼容指数或市场前缀被服务端调整的情况，取第一条记录。
		idx = strings.Index(text, "v_")
		if idx < 0 {
			return nil, fmt.Errorf("quote: tencent 响应缺少行情记录")
		}
		eq := strings.Index(text[idx:], "=\"")
		if eq < 0 {
			return nil, fmt.Errorf("quote: tencent 响应格式错误")
		}
		idx += eq + 2
	} else {
		idx += len(marker)
	}
	end := strings.Index(text[idx:], "\"")
	if end < 0 {
		return nil, fmt.Errorf("quote: tencent 行情未闭合")
	}
	fields := strings.Split(text[idx:idx+end], "~")
	if len(fields) < 5 {
		return nil, fmt.Errorf("quote: tencent 行情字段不足")
	}
	price, err := strconv.ParseFloat(fields[3], 64)
	if err != nil || price <= 0 {
		return nil, fmt.Errorf("quote: tencent 最新价无效")
	}
	prev, _ := strconv.ParseFloat(fields[4], 64)
	q := &Quote{
		Name:      strings.TrimSpace(fields[1]),
		Price:     price,
		PrevClose: prev,
		Source:    "official",
	}
	if len(fields) > 30 {
		q.NavDate = tencentDate(fields[30])
	}
	return q, nil
}

func tencentDate(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{"20060102150405", "2006/01/02 15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.Format(dateLayoutQuote)
		}
	}
	return ""
}

// FetchTencentKline 拉取腾讯日 K 线收盘序列。
func FetchTencentKline(ctx context.Context, client *pkgNet.HTTPClient, code, beg string) ([]KLinePoint, error) {
	start := strings.ReplaceAll(strings.TrimSpace(beg), "-", "")
	if len(start) == 8 {
		start = start[:4] + "-" + start[4:6] + "-" + start[6:]
	}
	if start == "" {
		start = "1990-01-01"
	}
	end := time.Now().Format(dateLayoutQuote)
	url := fmt.Sprintf(tencentKlineURL, code, start, end, 640)
	resp, err := client.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("quote: tencent kline HTTP %d", resp.StatusCode)
	}
	return parseTencentKline(resp.Body, code, start)
}

func parseTencentKline(body []byte, code, start string) ([]KLinePoint, error) {
	var raw struct {
		Data map[string]struct {
			Qfqday [][]any `json:"qfqday"`
			Day    [][]any `json:"day"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("quote: 解析 tencent kline 失败: %w", err)
	}
	item, ok := raw.Data[code]
	if !ok {
		return nil, fmt.Errorf("quote: tencent kline 无数据 (%s)", code)
	}
	rows := item.Qfqday
	if len(rows) == 0 {
		rows = item.Day
	}
	out := make([]KLinePoint, 0, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		date, ok := row[0].(string)
		if !ok {
			continue
		}
		date = strings.TrimSpace(date)
		if start != "" && date < start {
			continue
		}
		rawClose, ok := row[2].(string)
		if !ok {
			continue
		}
		closeVal, err := strconv.ParseFloat(rawClose, 64)
		if err != nil || closeVal <= 0 {
			continue
		}
		out = append(out, KLinePoint{Date: date, Close: closeVal})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("quote: tencent kline 解析结果为空 (%s)", code)
	}
	return out, nil
}
