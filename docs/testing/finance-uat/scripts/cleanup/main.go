// 按前缀清理财务测试数据。用法：
//
//	go run ./docs/testing/finance-uat/scripts/cleanup \
//	  -db 'postgres://...' -prefix UATPROJ
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"

	"github.com/jackc/pgx/v5"
)

var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func main() {
	db := flag.String("db", "", "PostgreSQL DSN")
	prefix := flag.String("prefix", "UATPROJ", "测试数据前缀")
	dry := flag.Bool("dry-run", false, "只打印将执行的 SQL，不修改")
	flag.Parse()

	if *db == "" {
		fmt.Println("必须提供 -db")
		os.Exit(1)
	}
	if !prefixPattern.MatchString(*prefix) {
		fmt.Println("prefix 仅允许字母、数字、下划线、短横线")
		os.Exit(1)
	}
	p := *prefix
	like := p + "%"

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, *db)
	if err != nil {
		fmt.Println("连接失败:", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)
	_, _ = conn.Exec(ctx, "SET search_path TO gobackendcore, public")

	tx, err := conn.Begin(ctx)
	if err != nil {
		fmt.Println("begin:", err)
		os.Exit(1)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	steps := []struct{ name, sql string }{
		{"主体", fmt.Sprintf(`CREATE TEMP TABLE _s AS SELECT id FROM zzz_fin_subject WHERE name LIKE '%s'`, like)},
		{"账户", fmt.Sprintf(`CREATE TEMP TABLE _a AS SELECT id FROM zzz_asset_account WHERE subject_id IN (SELECT id FROM _s) OR name LIKE '%s'`, like)},
		{"分类", fmt.Sprintf(`CREATE TEMP TABLE _c AS SELECT id FROM zzz_asset_category WHERE name LIKE '%s'`, like)},
		{"保单", fmt.Sprintf(`CREATE TEMP TABLE _p AS SELECT id FROM zzz_insurance_policy WHERE subject_id IN (SELECT id FROM _s) OR name LIKE '%s'`, like)},
		{"凭证", fmt.Sprintf(`CREATE TEMP TABLE _j AS SELECT DISTINCT j.id FROM zzz_asset_journal j
			WHERE j.subject_id IN (SELECT id FROM _s) OR j.external_id ILIKE '%s' OR j.note ILIKE '%s'
			   OR EXISTS (SELECT 1 FROM zzz_asset_posting p WHERE p.journal_id = j.id AND p.account_id IN (SELECT id FROM _a))`, like, like)},
		{"系统科目", fmt.Sprintf(`CREATE TEMP TABLE _touched AS
			SELECT DISTINCT p.account_id FROM zzz_asset_posting p
			JOIN zzz_asset_account a ON a.id = p.account_id
			WHERE p.journal_id IN (SELECT id FROM _j) AND p.account_id NOT IN (SELECT id FROM _a)
			  AND a.account_type IN ('expense','revenue')`)},
		{"IA 账户", fmt.Sprintf(`CREATE TEMP TABLE _ia AS SELECT id::text AS id FROM zzz_ia_accounts WHERE subject_id IN (SELECT id FROM _s) OR name LIKE '%s'`, like)},

		{"保险被保人", `DELETE FROM zzz_insurance_insured WHERE policy_id IN (SELECT id FROM _p)`},
		{"保险期次", `DELETE FROM zzz_insurance_premium WHERE policy_id IN (SELECT id FROM _p) OR journal_id IN (SELECT id FROM _j)`},
		{"保险保单", `DELETE FROM zzz_insurance_policy WHERE id IN (SELECT id FROM _p)`},
		{"提醒", fmt.Sprintf(`DELETE FROM zzz_fin_reminder WHERE subject_id IN (SELECT id FROM _s) OR title ILIKE '%s' OR content ILIKE '%s'`, like, like)},
		{"预算", fmt.Sprintf(`DELETE FROM zzz_fin_budget WHERE subject_id IN (SELECT id FROM _s) OR category_id IN (SELECT id FROM _c) OR name LIKE '%s'`, like)},
		{"规则", fmt.Sprintf(`DELETE FROM zzz_fin_category_rule WHERE subject_id IN (SELECT id FROM _s) OR category_id IN (SELECT id FROM _c) OR name LIKE '%s'`, like)},
		{"归档", `DELETE FROM zzz_fin_archive WHERE subject_id IN (SELECT id FROM _s)`},
		{"回收站", fmt.Sprintf(`DELETE FROM zzz_asset_journal_trash WHERE journal_id IN (SELECT id FROM _j) OR payload::text ILIKE '%s'`, like)},
		{"IA 交易", `DELETE FROM zzz_ia_transactions WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 持仓", `DELETE FROM zzz_ia_positions WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 流水", `DELETE FROM zzz_ia_cash_flows WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 费用", `DELETE FROM zzz_ia_fees WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 定投", `DELETE FROM zzz_ia_dca_plans WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 配置", `DELETE FROM zzz_ia_allocations WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 告警", `DELETE FROM zzz_ia_price_alerts WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 已实现收益", `DELETE FROM zzz_ia_realized_pnl WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 快照", `DELETE FROM zzz_ia_portfolio_snapshots WHERE account_id IN (SELECT id FROM _ia)`},
		{"IA 账户删除", `DELETE FROM zzz_ia_accounts WHERE id::text IN (SELECT id FROM _ia)`},
		{"IA 测试标的", fmt.Sprintf(`DELETE FROM zzz_ia_assets WHERE name LIKE '%s' AND id::text NOT IN (SELECT asset_id FROM zzz_ia_transactions)`, like)},

		{"估值", `DELETE FROM zzz_asset_valuation WHERE account_id IN (SELECT id FROM _a)`},
		{"旧流水", `DELETE FROM zzz_asset_ledger WHERE account_id IN (SELECT id FROM _a) OR category_id IN (SELECT id FROM _c)`},
		{"条目", fmt.Sprintf(`DELETE FROM zzz_asset_item WHERE account_id IN (SELECT id FROM _a) OR category_id IN (SELECT id FROM _c) OR name LIKE '%s'`, like)},
		{"账户共享", `DELETE FROM zzz_asset_account_share WHERE account_id IN (SELECT id FROM _a) OR subject_id IN (SELECT id FROM _s)`},
		{"主体成员", `DELETE FROM zzz_fin_subject_member WHERE subject_id IN (SELECT id FROM _s)`},
		{"凭证删除", `DELETE FROM zzz_asset_journal WHERE id IN (SELECT id FROM _j)`},
		{"系统科目余额", `UPDATE zzz_asset_account a SET balance = COALESCE((
				SELECT SUM(p.amount) FROM zzz_asset_posting p
				JOIN zzz_asset_journal j ON j.id = p.journal_id
				WHERE p.account_id = a.id AND j.status = 'posted'), 0), updated_at = now()
			WHERE a.id IN (SELECT account_id FROM _touched)`},
		{"账户资金链", `UPDATE zzz_asset_account SET linked_account_id = NULL WHERE id IN (SELECT id FROM _a)`},
		{"账户删除", `DELETE FROM zzz_asset_account WHERE id IN (SELECT id FROM _a)`},
		{"分类删除", `DELETE FROM zzz_asset_category WHERE id IN (SELECT id FROM _c)`},
		{"主体删除", `DELETE FROM zzz_fin_subject WHERE id IN (SELECT id FROM _s)`},
		{"API Key", fmt.Sprintf(`DELETE FROM api_keys WHERE name LIKE '%s' OR user_id IN (SELECT id FROM users WHERE username LIKE '%s')`, like, like)},
		{"用户角色", fmt.Sprintf(`DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE username LIKE '%s')`, like)},
		{"测试用户", fmt.Sprintf(`DELETE FROM users WHERE username LIKE '%s'`, like)},
	}

	for _, st := range steps {
		if *dry {
			fmt.Printf("[dry-run] %s: %s\n", st.name, st.sql)
			continue
		}
		tag, err := tx.Exec(ctx, st.sql)
		if err != nil {
			fmt.Printf("FAIL %s: %v\n已回滚，数据库未修改\n", st.name, err)
			os.Exit(1)
		}
		if tag.RowsAffected() > 0 {
			fmt.Printf("%s: %d 行\n", st.name, tag.RowsAffected())
		}
	}
	if *dry {
		return
	}
	if err := tx.Commit(ctx); err != nil {
		fmt.Println("commit:", err)
		os.Exit(1)
	}
	fmt.Printf("清理完成 prefix=%s\n", p)
}
