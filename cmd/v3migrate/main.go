// Command v3migrate V2 MySQL → V3 PostgreSQL 受控数据引导工具。
//
//	go run ./cmd/v3migrate plan
//	go run ./cmd/v3migrate dump -file backups/v3_bootstrap.json
//	go run ./cmd/v3migrate load -file backups/v3_bootstrap.json
//	go run ./cmd/v3migrate verify
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database/mysql"
	"github.com/Allinost/go-backend-core/internal/database/postgres"
	"github.com/Allinost/go-backend-core/internal/services/migrate"
)

type tableSpec struct {
	Source string
	Target string
}

// tableSpecs 只迁移已完成 V3 迁移的业务模块表；未迁移模块默认拒绝。
// Source 是 V2 表名，Target 是 V3 表名（部分 GORM 表已改名）。
var tableSpecs = []tableSpec{
	{"users", "users"}, {"role_models", "roles"}, {"permissions", "permissions"},
	{"role_permissions", "role_permissions"}, {"user_roles", "user_roles"}, {"api_keys", "api_keys"},
	{"tasks", "scheduler_tasks"}, {"task_logs", "scheduler_task_logs"},
	{"file_references", "file_references"}, {"scan_targets", "scan_targets"},
	{"audit_log", "audit_log"}, {"feature_flags", "feature_flags"},
	{"zzz_integration_connectors", "zzz_integration_connectors"},
	{"zzz_integration_outbox", "zzz_integration_outbox"},
	{"zzz_integration_action_logs", "zzz_integration_action_logs"},
	{"zzz_webhook_configs", "zzz_webhook_configs"},
	{"zzz_webhook_delivery_logs", "zzz_webhook_delivery_logs"},
	{"zzz_servicenav_type", "zzz_servicenav_type"}, {"zzz_servicenav_item", "zzz_servicenav_item"},
	{"zzz_development_manager_project", "zzz_development_manager_project"},
	{"zzz_development_manager_project_relation", "zzz_development_manager_project_relation"},
	{"zzz_development_manager_project_asset", "zzz_development_manager_project_asset"},
	{"zzz_development_manager_requirement", "zzz_development_manager_requirement"},
	{"zzz_development_manager_requirement_version", "zzz_development_manager_requirement_version"},
	{"zzz_development_manager_container", "zzz_development_manager_container"},
	{"zzz_development_manager_resource_alloc", "zzz_development_manager_resource_alloc"},
	{"zzz_development_manager_volume_mapping", "zzz_development_manager_volume_mapping"},
	{"zzz_development_manager_whitelist", "zzz_development_manager_whitelist"},
	{"zzz_development_manager_whitelist_member", "zzz_development_manager_whitelist_member"},
	{"zzz_development_manager_access_point", "zzz_development_manager_access_point"},
	{"zzz_development_manager_backup", "zzz_development_manager_backup"},
	{"zzz_development_manager_db_table", "zzz_development_manager_db_table"},
	{"zzz_development_manager_db_column", "zzz_development_manager_db_column"},
	{"zzz_development_manager_generation", "zzz_development_manager_generation"},

	// Goodser（V2 MySQL → V3 PG）：表名保持一致，按依赖顺序排列。
	{"zzz_goodser_inventories", "zzz_goodser_inventories"},
	{"zzz_goodser_status_codes", "zzz_goodser_status_codes"},
	{"zzz_goodser_tags", "zzz_goodser_tags"},
	{"zzz_goodser_dictionaries", "zzz_goodser_dictionaries"},
	{"zzz_goodser_seq_counters", "zzz_goodser_seq_counters"},
	{"zzz_goodser_recycled_seq_numbers", "zzz_goodser_recycled_seq_numbers"},
	{"zzz_goodser_products", "zzz_goodser_products"},
	{"zzz_goodser_product_characters", "zzz_goodser_product_characters"},
	{"zzz_goodser_combos", "zzz_goodser_combos"},
	{"zzz_goodser_combo_items", "zzz_goodser_combo_items"},
	{"zzz_goodser_bundles", "zzz_goodser_bundles"},
	{"zzz_goodser_bundle_main_products", "zzz_goodser_bundle_main_products"},
	{"zzz_goodser_bundle_sub_products", "zzz_goodser_bundle_sub_products"},
	{"zzz_goodser_bundle_pools", "zzz_goodser_bundle_pools"},
	{"zzz_goodser_bundle_pool_items", "zzz_goodser_bundle_pool_items"},
	{"zzz_goodser_inbound_logs", "zzz_goodser_inbound_logs"},
	{"zzz_goodser_outbound_orders", "zzz_goodser_outbound_orders"},
	{"zzz_goodser_returns", "zzz_goodser_returns"},
	{"zzz_goodser_stock_movements", "zzz_goodser_stock_movements"},

	// Shopchecker（V2 MySQL → V3 PG）：3 张表。
	{"zzz_shopchecker_products", "zzz_shopchecker_products"},
	{"zzz_shopchecker_price_records", "zzz_shopchecker_price_records"},
	{"zzz_shopchecker_notification_logs", "zzz_shopchecker_notification_logs"},

	// Login3rd（V2 MySQL → V3 PG）：平台表先于账号表。
	{"zzz_login3rd_platforms", "zzz_login3rd_platforms"},
	{"zzz_login3rd_accounts", "zzz_login3rd_accounts"},

	// 投资分析 ia（V2 MySQL → V3 PG）：13 张表，按依赖顺序排列。
	{"zzz_ia_accounts", "zzz_ia_accounts"},
	{"zzz_ia_assets", "zzz_ia_assets"},
	{"zzz_ia_fx_rates", "zzz_ia_fx_rates"},
	{"zzz_ia_cash_flows", "zzz_ia_cash_flows"},
	{"zzz_ia_transactions", "zzz_ia_transactions"},
	{"zzz_ia_fees", "zzz_ia_fees"},
	{"zzz_ia_positions", "zzz_ia_positions"},
	{"zzz_ia_price_history", "zzz_ia_price_history"},
	{"zzz_ia_portfolio_snapshots", "zzz_ia_portfolio_snapshots"},
	{"zzz_ia_realized_pnl", "zzz_ia_realized_pnl"},
	{"zzz_ia_dca_plans", "zzz_ia_dca_plans"},
	{"zzz_ia_allocations", "zzz_ia_allocations"},
	{"zzz_ia_price_alerts", "zzz_ia_price_alerts"},
}

func sourceTables(specs []tableSpec) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range specs {
		if !seen[s.Source] {
			seen[s.Source] = true
			out = append(out, s.Source)
		}
	}
	return out
}

// scopedTableSpecs 按迁移范围筛选表。
// scope 可取 all / core / public / pm / business / goodser / shopchecker / login3rd / ia。
func scopedTableSpecs(scope string) []tableSpec {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" || scope == "all" {
		return tableSpecs
	}

	coreTables := map[string]bool{
		"users": true, "roles": true, "permissions": true,
		"role_permissions": true, "user_roles": true, "api_keys": true,
		"file_references": true,
	}
	publicTables := map[string]bool{
		"zzz_integration_connectors": true, "zzz_integration_outbox": true,
		"zzz_integration_action_logs": true,
		"zzz_webhook_configs":         true, "zzz_webhook_delivery_logs": true,
		"zzz_servicenav_type": true, "zzz_servicenav_item": true,
	}
	businessPrefixes := []string{
		"zzz_goodser_", "zzz_shopchecker_", "zzz_login3rd_", "zzz_ia_",
	}

	prefixes := map[string]string{
		"goodser":     "zzz_goodser_",
		"shopchecker": "zzz_shopchecker_",
		"login3rd":    "zzz_login3rd_",
		"ia":          "zzz_ia_",
	}

	out := make([]tableSpec, 0, 24)
	for _, spec := range tableSpecs {
		switch scope {
		case "core":
			if coreTables[spec.Target] {
				out = append(out, spec)
			}
		case "public":
			if publicTables[spec.Target] {
				out = append(out, spec)
			}
		case "pm":
			if strings.HasPrefix(spec.Target, "zzz_development_manager_") &&
				spec.Target != "zzz_development_manager_db_table" &&
				spec.Target != "zzz_development_manager_db_column" {
				out = append(out, spec)
			}
		case "business":
			for _, p := range businessPrefixes {
				if strings.HasPrefix(spec.Target, p) {
					out = append(out, spec)
					break
				}
			}
		default:
			p, ok := prefixes[scope]
			if !ok {
				return nil
			}
			if strings.HasPrefix(spec.Target, p) {
				out = append(out, spec)
			}
		}
	}
	return out
}

func existingSourceTables(ctx context.Context, db *sql.DB, specs []tableSpec) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		have[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, name := range sourceTables(specs) {
		if have[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out, nil
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "用法: v3migrate plan|dump|load|verify [-file path]")
	}
	flag.Parse()
	cmd := "plan"
	if flag.NArg() > 0 {
		cmd = flag.Arg(0)
	}
	file := ""
	out := "reports/v3_bootstrap_report.md"
	schema := "v3_rehearsal"
	keep := false
	sourceTZ := ""
	scope := "all"
	flagSet := flag.NewFlagSet(cmd, flag.ExitOnError)
	flagSet.StringVar(&file, "file", "backups/v3_bootstrap.json", "dump/load 文件")
	flagSet.StringVar(&out, "out", out, "report 输出文件")
	flagSet.StringVar(&schema, "schema", "v3_rehearsal", "rehearsal 目标 schema")
	flagSet.BoolVar(&keep, "keep", false, "rehearsal 后保留 schema")
	flagSet.StringVar(&sourceTZ, "source-tz", "Asia/Shanghai", "V2 MySQL DATETIME 时区")
	flagSet.StringVar(&scope, "scope", "all", "迁移范围：all | core | public | pm | business | goodser | shopchecker | login3rd | ia")
	_ = flagSet.Parse(flag.Args()[1:])
	if sourceTZ != "" {
		if loc, err := time.LoadLocation(sourceTZ); err == nil {
			sourceLocation = loc
		}
	}
	specs := scopedTableSpecs(scope)
	if len(specs) == 0 {
		fail("未知 -scope: " + scope + "（仅支持 all / core / public / pm / business / goodser / shopchecker / login3rd / ia）")
	}

	cfg, err := config.Load("config.yaml")
	if err != nil {
		fail("加载配置失败: " + err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	mysqlCfg := cfg.Database.MySQL["main"]
	if mysqlCfg.DBName == "" {
		fail("MySQL main 未配置")
	}
	mysqlPool, err := mysql.NewPool(mysqlCfg, false)
	if err != nil {
		fail("连接 V2 MySQL 失败: " + err.Error())
	}
	defer mysqlPool.Close()
	pgPool, err := postgres.NewPool(cfg.Database.Postgres["main"], false)
	if err != nil {
		fail("连接 V3 PostgreSQL 失败: " + err.Error())
	}
	defer pgPool.Close()

	switch cmd {
	case "plan":
		if err := plan(ctx, mysqlPool.DB, pgPool.SQLDB, specs); err != nil {
			fail(err.Error())
		}
	case "dump":
		if err := dump(ctx, mysqlPool.DB, file, specs); err != nil {
			fail(err.Error())
		}
	case "load":
		if err := load(ctx, pgPool.SQLDB, file, specs); err != nil {
			fail(err.Error())
		}
	case "verify":
		if err := verify(ctx, mysqlPool.DB, pgPool.SQLDB, specs); err != nil {
			fail(err.Error())
		}
	case "rehearsal":
		if err := rehearsal(ctx, mysqlPool.DB, cfg, file, schema, keep, specs); err != nil {
			fail(err.Error())
		}
	case "report":
		if err := report(ctx, mysqlPool.DB, pgPool.SQLDB, out, specs); err != nil {
			fail(err.Error())
		}
	default:
		fail("未知命令: " + cmd)
	}
}

func plan(ctx context.Context, mysqlDB, pgDB *sql.DB, specs []tableSpec) error {
	fmt.Printf("%-46s %-46s %10s %10s\n", "source", "target", "v2_rows", "v3_rows")
	var totalV2, totalV3 int64
	for _, spec := range specs {
		v2, err := countRows(ctx, mysqlDB, "`"+spec.Source+"`")
		if err != nil {
			fmt.Printf("%-46s %-46s %10s %10s  (V2 不存在)\n", spec.Source, spec.Target, "-", "-")
			continue
		}
		v3, _ := countRows(ctx, pgDB, `"`+spec.Target+`"`)
		totalV2 += v2
		totalV3 += v3
		fmt.Printf("%-46s %-46s %10d %10d\n", spec.Source, spec.Target, v2, v3)
	}
	fmt.Printf("%-46s %-46s %10d %10d\n", "TOTAL", "", totalV2, totalV3)
	return nil
}

func dump(ctx context.Context, mysqlDB *sql.DB, file string, specs []tableSpec) error {
	tables, err := existingSourceTables(ctx, mysqlDB, specs)
	if err != nil {
		return fmt.Errorf("读取 V2 表清单失败: %w", err)
	}
	if len(tables) == 0 {
		return fmt.Errorf("V2 没有可导出的 allowlist 表")
	}
	adapter := migrate.NewMySQLAdapter(mysqlDB)
	result, err := migrate.Dump(ctx, adapter, migrate.DumpOptions{
		Tables: tables, Format: migrate.FormatJSON, BatchSize: 1000,
	})
	if err != nil {
		return fmt.Errorf("导出失败: %w", err)
	}
	if err := os.MkdirAll(dirOf(file), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file, result.Data, 0o644); err != nil {
		return err
	}
	fmt.Printf("导出完成：tables=%d rows=%d file=%s\n", result.TableCount, result.RowCount, file)
	return nil
}

func load(ctx context.Context, pgDB *sql.DB, file string, specs []tableSpec) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("读取 dump 失败: %w", err)
	}
	var dumpData map[string][]map[string]any
	if err := json.Unmarshal(data, &dumpData); err != nil {
		return fmt.Errorf("解析 dump 失败: %w", err)
	}
	return loadData(ctx, pgDB, dumpData, specs)
}

func loadData(ctx context.Context, pgDB *sql.DB, dumpData map[string][]map[string]any, specs []tableSpec) error {
	type pendingRow struct {
		table string
		row   map[string]any
	}
	// 这些表依赖用户/权限/任务 ID，先加载基础表，再按名称重映射。
	dependent := map[string]bool{
		"user_roles": true, "api_keys": true, "role_permissions": true, "scheduler_task_logs": true,
	}
	var pending []pendingRow
	var dependentRows []pendingRow
	inserted := 0
	failed := 0
	skipped := 0
	typeCache := make(map[string]colMeta)

	for _, spec := range specs {
		for _, row := range dumpData[spec.Source] {
			if dependent[spec.Target] {
				dependentRows = append(dependentRows, pendingRow{table: spec.Target, row: row})
				continue
			}
			ok, err := insertRow(ctx, pgDB, spec.Target, row, typeCache)
			if err != nil {
				if isForeignKeyError(err) {
					pending = append(pending, pendingRow{table: spec.Target, row: row})
				} else {
					failed++
					fmt.Printf("插入失败 %s: %v\n", spec.Target, err)
				}
				continue
			}
			if ok {
				inserted++
			}
		}
	}

	// 基础表加载完成后，按名称重映射依赖 ID。
	sourceUsers := idNameMap(dumpData["users"], "id", "username")
	sourcePermissions := idNameMap(dumpData["permissions"], "id", "name")
	sourceTasks := idNameMap(dumpData["tasks"], "id", "name")
	targetUsers := queryNameID(ctx, pgDB, "users", "username")
	targetPermissions := queryNameID(ctx, pgDB, "permissions", "name")
	targetTasks := queryNameID(ctx, pgDB, "scheduler_tasks", "name")
	for _, pr := range dependentRows {
		switch pr.table {
		case "user_roles", "api_keys":
			srcID := toInt64(pr.row["user_id"])
			name := sourceUsers[srcID]
			targetID, ok := targetUsers[name]
			if !ok || targetID == 0 {
				skipped++
				continue
			}
			pr.row["user_id"] = targetID
		case "role_permissions":
			srcID := toInt64(pr.row["permission_id"])
			name := sourcePermissions[srcID]
			targetID, ok := targetPermissions[name]
			if !ok || targetID == 0 {
				skipped++
				continue
			}
			pr.row["permission_id"] = targetID
		case "scheduler_task_logs":
			srcID := toInt64(pr.row["task_id"])
			name := sourceTasks[srcID]
			if name == "" {
				name = fmt.Sprint(pr.row["task_name"])
			}
			targetID, ok := targetTasks[name]
			if !ok || targetID == 0 {
				skipped++
				continue
			}
			pr.row["task_id"] = targetID
		}
		ok, err := insertRow(ctx, pgDB, pr.table, pr.row, typeCache)
		if err != nil {
			if isForeignKeyError(err) {
				pending = append(pending, pr)
			} else {
				failed++
				fmt.Printf("插入失败 %s: %v\n", pr.table, err)
			}
			continue
		}
		if ok {
			inserted++
		}
	}

	for pass := 0; pass < 3 && len(pending) > 0; pass++ {
		fmt.Printf("重试 FK 失败行：%d\n", len(pending))
		current := pending
		pending = nil
		for _, pr := range current {
			ok, err := insertRow(ctx, pgDB, pr.table, pr.row, typeCache)
			if err != nil {
				if isForeignKeyError(err) {
					pending = append(pending, pr)
				} else {
					failed++
					fmt.Printf("插入失败 %s: %v\n", pr.table, err)
				}
				continue
			}
			if ok {
				inserted++
			}
		}
	}
	for _, spec := range specs {
		_ = resetSequence(ctx, pgDB, spec.Target)
	}
	if hasGoodserSpecs(specs) {
		if err := ensureGoodserDefaultSeries(ctx, pgDB); err != nil {
			return fmt.Errorf("初始化默认系列失败: %w", err)
		}
	}
	if len(pending) > 0 {
		counts := make(map[string]int)
		for _, pr := range pending {
			counts[pr.table]++
		}
		tables := make([]string, 0, len(counts))
		for name := range counts {
			tables = append(tables, name)
		}
		sort.Strings(tables)
		for _, name := range tables {
			fmt.Printf("FK 未导入 %-46s %d\n", name, counts[name])
		}
	}
	fmt.Printf("导入完成：inserted=%d failed=%d skipped=%d pending=%d\n", inserted, failed, skipped, len(pending))
	return nil
}

func hasGoodserSpecs(specs []tableSpec) bool {
	for _, spec := range specs {
		if strings.HasPrefix(spec.Target, "zzz_goodser_") {
			return true
		}
	}
	return false
}

// ensureGoodserDefaultSeries 确保存在「默认系列」，并把未归属系列的商品回填进去。
// V2 数据没有系列概念，迁移后统一挂到默认系列，后续再人工调整。
func ensureGoodserDefaultSeries(ctx context.Context, db *sql.DB) error {
	var id string
	err := db.QueryRowContext(ctx,
		`SELECT id FROM zzz_goodser_dictionaries WHERE kind = 'series' AND code = 'default' LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		id = uuid.NewString()
		if _, err := db.ExecContext(ctx,
			`INSERT INTO zzz_goodser_dictionaries
			 (id, kind, code, name, parent_id, sort_order, enabled, extra, created_at, updated_at)
			 VALUES ($1, 'series', 'default', '默认系列', NULL, 0, true, '{}'::jsonb, now(), now())`,
			id); err != nil {
			return err
		}
		fmt.Printf("默认系列已创建：%s\n", id)
	} else if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx,
		`UPDATE zzz_goodser_products SET series_id = $1, updated_at = now() WHERE series_id IS NULL`, id)
	if err != nil {
		return err
	}
	updated, _ := res.RowsAffected()
	fmt.Printf("默认系列回填：products=%d\n", updated)
	return nil
}

func report(ctx context.Context, mysqlDB, pgDB *sql.DB, out string, specs []tableSpec) error {
	var b strings.Builder
	b.WriteString("# V3 Bootstrap Report\n\n")
	b.WriteString("Generated: " + time.Now().Format(time.RFC3339) + "\n\n")
	b.WriteString("| source | target | v2_rows | v3_rows | status |\n")
	b.WriteString("|---|---|---:|---:|---|\n")
	var totalV2, totalV3 int64
	var diffs int
	for _, spec := range specs {
		v2, err := sourceCount(ctx, mysqlDB, spec.Source)
		if err != nil {
			b.WriteString(fmt.Sprintf("| %s | %s | - | - | V2_MISSING |\n", spec.Source, spec.Target))
			continue
		}
		v3, err := countRows(ctx, pgDB, `"`+spec.Target+`"`)
		status := "OK"
		if err != nil {
			status = "TARGET_MISSING"
			diffs++
		} else if v2 != v3 {
			status = "DIFF"
			diffs++
		}
		totalV2 += v2
		totalV3 += v3
		b.WriteString(fmt.Sprintf("| %s | %s | %d | %d | %s |\n", spec.Source, spec.Target, v2, v3, status))
	}
	b.WriteString(fmt.Sprintf("\nTOTAL: v2=%d v3=%d diffs=%d\n", totalV2, totalV3, diffs))
	if err := os.MkdirAll(dirOf(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Printf("报告已生成：%s (diffs=%d)\n", out, diffs)
	return nil
}

func rehearsal(ctx context.Context, mysqlDB *sql.DB, cfg *config.Config, file, schema string, keep bool, specs []tableSpec) error {
	if schema == "public" || !strings.HasPrefix(schema, "v3_rehearsal") || !isIdent(schema) {
		return fmt.Errorf("rehearsal schema 必须是 v3_rehearsal* 的安全标识符")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("读取 dump 失败: %w", err)
	}
	var dumpData map[string][]map[string]any
	if err := json.Unmarshal(data, &dumpData); err != nil {
		return fmt.Errorf("解析 dump 失败: %w", err)
	}

	pgCfg := cfg.Database.Postgres["main"]
	pgCfg.SearchPath = schema + ",public"
	pool, err := postgres.NewPool(pgCfg, false)
	if err != nil {
		return fmt.Errorf("连接 rehearsal schema 失败: %w", err)
	}
	defer pool.Close()

	migrator := migrate.NewSchemaMigrator(migrate.NewPostgresAdapter(pool.Pool), "migrations/postgres")
	// rehearsal 每次从空 schema 开始，避免上次残留影响校验。
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS "`+schema+`" CASCADE`); err != nil {
		return fmt.Errorf("清理 rehearsal schema 失败: %w", err)
	}
	if err := migrator.EnsureSchema(ctx, schema); err != nil {
		return err
	}
	if err := migrator.Init(ctx); err != nil {
		return err
	}
	applied, err := migrator.ApplyAll(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("rehearsal schema=%s migrations=%d\n", schema, len(applied))

	if err := loadData(ctx, pool.SQLDB, dumpData, specs); err != nil {
		return err
	}
	if err := verify(ctx, mysqlDB, pool.SQLDB, specs); err != nil {
		return err
	}
	if keep {
		fmt.Printf("rehearsal 通过，保留 schema=%s\n", schema)
		return nil
	}
	if _, err := pool.Exec(ctx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
		return fmt.Errorf("清理 rehearsal schema 失败: %w", err)
	}
	fmt.Printf("rehearsal 通过，已清理 schema=%s\n", schema)
	return nil
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func verify(ctx context.Context, mysqlDB, pgDB *sql.DB, specs []tableSpec) error {
	var bad int
	// 这些表在 V3 启动后会由种子/管理员新增行，允许 target >= source。
	allowTargetExtra := map[string]bool{
		"users": true, "roles": true, "permissions": true, "role_permissions": true,
		"api_keys": true, "scheduler_tasks": true, "scheduler_task_logs": true, "feature_flags": true,
		"user_roles":                  true,
		"zzz_integration_action_logs": true,
		// V3 会补系统默认项（如 Goodser 默认系列、login3rd 平台 seed），允许目标表多出行。
		"zzz_goodser_dictionaries": true,
		"zzz_login3rd_platforms":   true,
	}
	allowExtra := func(table string) bool {
		return allowTargetExtra[table] || strings.HasPrefix(table, "zzz_development_manager_")
	}
	// V3 原生模块/不一致数据：不参与行数比对。
	// - developmentManager：V3 有自己的种子项目，V2 数据是旧开发台账（含大量孤儿外键），合并会重复/错挂。
	// - user_roles：V2 有 8 条引用已删除用户的孤儿记录，迁移时按用户名称重映射后会被跳过。
	skipVerify := map[string]bool{
		"user_roles": true,
	}
	for _, spec := range specs {
		if strings.HasPrefix(spec.Target, "zzz_development_manager_") {
			skipVerify[spec.Target] = true
		}
	}
	for _, spec := range specs {
		if skipVerify[spec.Target] {
			continue
		}
		v2, err := sourceCount(ctx, mysqlDB, spec.Source)
		if err != nil {
			continue
		}
		v3, err := countRows(ctx, pgDB, `"`+spec.Target+`"`)
		if err != nil {
			fmt.Printf("MISSING  %-46s v2=%d v3=?\n", spec.Target, v2)
			bad++
			continue
		}
		if v2 == v3 {
			continue
		}
		if allowExtra(spec.Target) && v3 > v2 {
			continue
		}
		fmt.Printf("DIFF     %-46s v2=%d v3=%d\n", spec.Target, v2, v3)
		bad++
	}
	if bad > 0 {
		fmt.Printf("校验失败：%d 张表不一致\n", bad)
		return fmt.Errorf("verify failed")
	}
	if err := verifyPGSequences(ctx, pgDB, specs); err != nil {
		fmt.Printf("SEQUENCE %v\n", err)
		bad++
	}
	if err := verifyUnvalidatedFKs(ctx, pgDB); err != nil {
		fmt.Printf("CONSTRAINT %v\n", err)
		bad++
	}
	if err := verifyTaskNumbers(ctx, pgDB); err != nil {
		fmt.Printf("DATA     %v\n", err)
		bad++
	}
	if err := verifyGoodser(ctx, pgDB); err != nil {
		fmt.Printf("GOODSER  %v\n", err)
		bad++
	}
	if bad > 0 {
		return fmt.Errorf("verify failed")
	}
	fmt.Println("校验通过：allowlist 行数、序列、外键约束、任务工时均正常")
	return nil
}

// verifyPGSequences 检查 identity/sequence 是否落后于表内最大 ID。
func verifyPGSequences(ctx context.Context, db *sql.DB, specs []tableSpec) error {
	var issues []string
	for _, spec := range specs {
		var seq sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT pg_get_serial_sequence($1, 'id')", spec.Target).Scan(&seq); err != nil || !seq.Valid || seq.String == "" {
			continue
		}
		var maxID int64
		if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT COALESCE(MAX(id), 0) FROM %q", spec.Target)).Scan(&maxID); err != nil {
			continue
		}
		var lastValue int64
		if err := db.QueryRowContext(ctx, "SELECT COALESCE(last_value, 0) FROM "+seq.String).Scan(&lastValue); err != nil {
			continue
		}
		if lastValue < maxID {
			issues = append(issues, fmt.Sprintf("%s(max=%d,seq=%d)", spec.Target, maxID, lastValue))
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("序列落后：%s", strings.Join(issues, ", "))
	}
	return nil
}

// verifyUnvalidatedFKs 检查是否存在未验证的外键约束。
func verifyUnvalidatedFKs(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM pg_constraint
		WHERE contype = 'f'
		  AND connamespace = current_schema()::regnamespace
		  AND NOT convalidated`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("存在 %d 个未验证外键", n)
	}
	return nil
}

// verifyTaskNumbers 检查任务工时是否为负数。
func verifyTaskNumbers(ctx context.Context, db *sql.DB) error {
	var exists sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('zzz_development_manager_task')").Scan(&exists); err != nil || !exists.Valid {
		return nil
	}
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM zzz_development_manager_task
		WHERE deleted = false AND (estimate_hours < 0 OR actual_hours < 0)`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("发现 %d 条任务工时为负数", n)
	}
	return nil
}

// sourceCount 对 V2 孤儿关联做过滤，避免把已删除用户/任务的关联算入应迁移行数。
func sourceCount(ctx context.Context, db *sql.DB, table string) (int64, error) {
	var query string
	switch table {
	case "user_roles":
		query = `SELECT COUNT(*) FROM user_roles ur JOIN users u ON u.id = ur.user_id`
	case "api_keys":
		query = `SELECT COUNT(*) FROM api_keys k JOIN users u ON u.id = k.user_id`
	case "scheduler_task_logs", "task_logs":
		query = `SELECT COUNT(*) FROM task_logs tl JOIN tasks t ON t.id = tl.task_id`
	case "role_permissions":
		query = `SELECT COUNT(*) FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id`
	default:
		return countRows(ctx, db, "`"+table+"`")
	}
	var n int64
	err := db.QueryRowContext(ctx, query).Scan(&n)
	return n, err
}

type colMeta struct {
	types    map[string]string
	nullable map[string]bool
}

func insertRow(ctx context.Context, pgDB *sql.DB, table string, row map[string]any, typeCache map[string]colMeta) (bool, error) {
	meta, ok := typeCache[table]
	if !ok {
		var err error
		meta, err = pgColumns(ctx, pgDB, table)
		if err != nil {
			return false, err
		}
		typeCache[table] = meta
	}

	// 这些表使用自然键做幂等，不迁移 V2 自增 ID，避免与 V3 已有记录冲突。
	omitIdentity := map[string]bool{
		"users": true, "permissions": true, "api_keys": true,
		"user_roles": true, "role_permissions": true,
	}

	keys := make([]string, 0, len(row))
	for k := range row {
		if omitIdentity[table] && k == "id" {
			continue
		}
		if _, ok := meta.types[k]; !ok {
			continue
		}
		// NOT NULL 列遇到 NULL 时跳过，让数据库默认值生效（如 users.avatar_url）。
		if row[k] == nil && !meta.nullable[k] {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return false, nil
	}
	sort.Strings(keys)
	placeholders := make([]string, len(keys))
	args := make([]any, len(keys))
	for i, k := range keys {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		value := row[k]
		if table == goodserProductsTable && k == "image_url" {
			value = normalizeMigratedImageURL(value)
		}
		args[i] = normalizeValue(value, meta.types[k])
	}
	query := "INSERT INTO \"" + table + "\" (" + quoteCols(keys) + ") VALUES (" + strings.Join(placeholders, ", ") + ") ON CONFLICT DO NOTHING"
	res, err := pgDB.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func pgColumns(ctx context.Context, db *sql.DB, table string) (colMeta, error) {
	meta := colMeta{types: make(map[string]string), nullable: make(map[string]bool)}
	rows, err := db.QueryContext(ctx, `SELECT column_name, udt_name, is_nullable FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1`, table)
	if err != nil {
		return meta, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, udt, nullable string
		if err := rows.Scan(&name, &udt, &nullable); err != nil {
			return meta, err
		}
		meta.types[name] = udt
		meta.nullable[name] = strings.EqualFold(nullable, "YES")
	}
	return meta, rows.Err()
}

func idNameMap(rows []map[string]any, idKey, nameKey string) map[int64]string {
	out := make(map[int64]string, len(rows))
	for _, row := range rows {
		out[toInt64(row[idKey])] = fmt.Sprint(row[nameKey])
	}
	return out
}

func queryNameID(ctx context.Context, db *sql.DB, table, nameCol string) map[string]int64 {
	out := make(map[string]int64)
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`SELECT id, %s FROM "%s"`, nameCol, table))
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			out[name] = id
		}
	}
	return out
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case json.Number:
		n, _ := x.Int64()
		return n
	case []byte:
		n, _ := strconv.ParseInt(string(x), 10, 64)
		return n
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	default:
		return 0
	}
}

// sourceLocation 是 V2 MySQL DATETIME 的时区。
// V3 的 timestamptz 连接默认 UTC，若不显式换算，V2 的本地时间会整体偏移。
var sourceLocation = time.FixedZone("CST", 8*3600)

func normalizeValue(v any, udt string) any {
	switch udt {
	case "timestamptz":
		if t, ok := sourceWallTime(v); ok {
			return t
		}
	case "bool":
		switch x := v.(type) {
		case bool:
			return x
		case int64:
			return x != 0
		case float64:
			return x != 0
		case []byte:
			s := strings.ToLower(strings.TrimSpace(string(x)))
			return s == "1" || s == "true" || s == "t"
		case string:
			s := strings.ToLower(strings.TrimSpace(x))
			return s == "1" || s == "true" || s == "t"
		}
	case "json", "jsonb":
		switch x := v.(type) {
		case []byte:
			return string(x)
		case string:
			return x
		default:
			b, _ := json.Marshal(x)
			return string(b)
		}
	case "bytea":
		if x, ok := v.([]byte); ok {
			return x
		}
	default:
		if x, ok := v.([]byte); ok {
			return string(x)
		}
	}
	return v
}

const goodserProductsTable = "zzz_goodser_products"

// sourceWallTime 把 V2 的“墙上时间”重新解释为 sourceLocation 时区。
// MySQL DATETIME 不带时区；驱动 parseTime 后得到的是进程本地时区的 time.Time，
// 这里只取年月日时分秒，再按 sourceLocation 解释，避免迁移机时区不同导致整体偏移。
func sourceWallTime(v any) (time.Time, bool) {
	switch x := v.(type) {
	case time.Time:
		if x.IsZero() {
			return time.Time{}, false
		}
		return time.Date(x.Year(), x.Month(), x.Day(), x.Hour(), x.Minute(), x.Second(), x.Nanosecond(), sourceLocation), true
	case []byte:
		return parseSourceTime(string(x))
	case string:
		return parseSourceTime(x)
	default:
		return time.Time{}, false
	}
}

func parseSourceTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "0000-00-00") {
		return time.Time{}, false
	}
	layouts := []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, sourceLocation); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// normalizeMigratedImageURL 去掉对象存储预签名 URL 的查询串/片段。
// 与运行时的 goodser.normalizeImageURL 规则一致，避免迁移后再逐条修复。
func normalizeMigratedImageURL(v any) any {
	s := strings.TrimSpace(valueString(v))
	if !strings.Contains(s, "/goodser/images/") {
		return v
	}
	if cut := strings.IndexAny(s, "?#"); cut >= 0 {
		s = s[:cut]
	}
	return s
}

func valueString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return ""
	}
}

// verifyGoodser 校验 Goodser 迁移结果的业务不变量。
func verifyGoodser(ctx context.Context, db *sql.DB) error {
	var exists sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass($1)::text", goodserProductsTable).Scan(&exists); err != nil || !exists.Valid {
		return nil
	}
	checks := []struct {
		name  string
		query string
	}{
		{"商品负库存", `SELECT COUNT(*) FROM zzz_goodser_products WHERE quantity < 0 OR reserved_quantity < 0`},
		{"流水负数量", `SELECT COUNT(*) FROM zzz_goodser_stock_movements WHERE quantity_after < 0 OR reserved_after < 0`},
		{"商品标签非数组", `SELECT COUNT(*) FROM zzz_goodser_products WHERE tags IS NOT NULL AND jsonb_typeof(tags) <> 'array'`},
		{"商品图片非数组", `SELECT COUNT(*) FROM zzz_goodser_products WHERE images IS NOT NULL AND jsonb_typeof(images) <> 'array'`},
		{"订单明细非数组", `SELECT COUNT(*) FROM zzz_goodser_outbound_orders WHERE items IS NOT NULL AND jsonb_typeof(items) <> 'array'`},
		{"图片仍带签名参数", `SELECT COUNT(*) FROM zzz_goodser_products WHERE image_url LIKE '%/goodser/images/%?%'`},
	}
	var issues []string
	for _, c := range checks {
		var n int
		if err := db.QueryRowContext(ctx, c.query).Scan(&n); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "does not exist") {
				continue
			}
			return fmt.Errorf("%s: %w", c.name, err)
		}
		if n > 0 {
			issues = append(issues, fmt.Sprintf("%s=%d", c.name, n))
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("%s", strings.Join(issues, ", "))
	}
	return nil
}

func resetSequence(ctx context.Context, db *sql.DB, table string) error {
	var seq sql.NullString
	if err := db.QueryRowContext(ctx, `SELECT pg_get_serial_sequence($1, 'id')`, table).Scan(&seq); err != nil {
		return err
	}
	if !seq.Valid || seq.String == "" {
		return nil
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf(
		`SELECT setval('%s', COALESCE((SELECT MAX(id) FROM "%s"), 0) + 1, false)`, seq.String, table))
	return err
}

func countRows(ctx context.Context, db *sql.DB, quoted string) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+quoted).Scan(&n)
	return n, err
}

func quoteCols(cols []string) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = `"` + strings.ReplaceAll(c, `"`, `""`) + `"`
	}
	return strings.Join(out, ", ")
}

func isForeignKeyError(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "foreign key")
}

func dirOf(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[:i]
	}
	return "."
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "v3migrate: "+msg)
	os.Exit(1)
}
