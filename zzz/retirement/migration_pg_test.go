package retirement

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/migrate"
	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestLegacyRetirementConversionMigrationPostgres(t *testing.T) {
	ctx := context.Background()
	db := testutil.OpenPG(t)
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "migrations", "postgres")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.HasPrefix(name, "046_") || strings.HasPrefix(name, "047_") {
			continue
		}
		content, rerr := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, rerr)
		for _, stmt := range migrate.SplitSQL(string(content)) {
			_, eerr := db.ExecContext(ctx, stmt)
			require.NoError(t, eerr, "apply %s", name)
		}
	}
	// 插入旧方案：30 岁、60 岁退休、净资产 1,000,000、月支出 8,000、月储蓄 10,000、5% 收益、3% 通胀、养老金 3,000
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_asset_retirement_plan
		(name, current_age, retire_age, net_worth, monthly_expense, monthly_saving, expected_return, inflation, pension, scenario, note)
		VALUES ('旧版方案', 30, 60, 1000000, 8000, 10000, 0.05, 0.03, 3000, 'base', 'legacy note')`)
	require.NoError(t, err)
	// 应用 046
	content, err := os.ReadFile(filepath.Join(dir, "046_retirement_plan.sql"))
	require.NoError(t, err)
	for _, stmt := range migrate.SplitSQL(string(content)) {
		_, eerr := db.ExecContext(ctx, stmt)
		require.NoError(t, eerr)
	}
	// 应用 047 修复旧迁移阶段边界（end_date 含当月至下一阶段 start_date 导致“阶段日期重叠”）
	content, err = os.ReadFile(filepath.Join(dir, "047_retirement_stage_boundary_fix.sql"))
	require.NoError(t, err)
	for _, stmt := range migrate.SplitSQL(string(content)) {
		_, eerr := db.ExecContext(ctx, stmt)
		require.NoError(t, eerr)
	}
	// 旧表已删除
	var oldExists bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT to_regclass('zzz_asset_retirement_plan') IS NOT NULL`).Scan(&oldExists))
	require.False(t, oldExists)

	var planID int64
	var name, targetMode string
	var swr float64
	require.NoError(t, db.QueryRowContext(ctx, `SELECT id, name, target_mode, safe_withdrawal_rate::float8 FROM zzz_retirement_plan LIMIT 1`).
		Scan(&planID, &name, &targetMode, &swr))
	require.Equal(t, "旧版方案", name)
	require.Equal(t, "full_fi", targetMode)
	require.InDelta(t, 0.04, swr, 1e-6)

	var stages, benefits, links, scenarios int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_stage WHERE plan_id=$1`, planID).Scan(&stages))
	require.Equal(t, 2, stages)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_benefit WHERE plan_id=$1`, planID).Scan(&benefits))
	require.Equal(t, 1, benefits)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_asset_link WHERE plan_id=$1`, planID).Scan(&links))
	require.Equal(t, 1, links)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_scenario WHERE plan_id=$1`, planID).Scan(&scenarios))
	require.Equal(t, 1, scenarios)

	var reportCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_migration_report WHERE legacy_plan_id IS NOT NULL AND new_plan_id=$1`, planID).Scan(&reportCount))
	require.Equal(t, 1, reportCount)
	// 旧 savings 保留：收入 - 支出 = 10000
	var income string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT monthly_employment_income::text FROM zzz_retirement_stage WHERE plan_id=$1 AND stage_type='current_job'`, planID).Scan(&income))
	require.Equal(t, "18000.0000", income)
	// 旧 pension 保留并标记未核实
	var quality string
	var payout string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT data_quality, payout_amount::text FROM zzz_retirement_benefit WHERE plan_id=$1`, planID).Scan(&quality, &payout))
	require.Equal(t, "unverified", quality)
	require.Equal(t, "3000.0000", payout)

	// 047 修复后：当前工作阶段 end_date = 退休月 - 1 月，迁移方案可直接模拟不报阶段重叠。
	var endMonth, retireMonth string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT to_char(end_date, 'YYYY-MM') FROM zzz_retirement_stage WHERE plan_id=$1 AND stage_type='current_job'`, planID).Scan(&endMonth))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT to_char(start_date, 'YYYY-MM') FROM zzz_retirement_stage WHERE plan_id=$1 AND stage_type='full_retirement'`, planID).Scan(&retireMonth))
	require.Equal(t, "2055-12", endMonth) // base=2026-12 当前年龄 30 -> birth 1996-01，退休年龄 60 -> 2056-01
	require.Equal(t, "2056-01", retireMonth)
	svc := NewService(NewRepository(db))
	scope := AccessScope{UserID: 1, All: true}
	sim, _, err := svc.Simulate(ctx, planID, &SimulateReq{
		IncludeCurve: boolPtr(false), IncludeMonteCarlo: boolPtr(false), IncludeSensitivity: boolPtr(false), SaveRun: false,
	}, "tester", scope)
	require.NoError(t, err)
	require.NotNil(t, sim)
	require.NotZero(t, sim.InputHash)
}
