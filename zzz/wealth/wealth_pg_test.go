package wealth

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func newPGWealthService(t *testing.T) (*Service, *Repository, *sql.DB) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo, db
}

func TestWealthOverviewAggregationPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := newPGWealthService(t)
	_ = repo

	// 资产账户：银行卡 1000 CNY、信用卡 200 USD（汇率 7 -> 负债 1400 CNY）、关联 IA 包装账户 5000 CNY（不计入资产）
	var wrapperID int64
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, institution, currency, balance, include_in_assets, liquidity_class, status, deleted)
		VALUES ('财富银行卡', 'bank_card', '', 'CNY', 1000, true, 'liquid', 'active', false)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, institution, currency, balance, include_in_assets, liquidity_class, status, deleted)
		VALUES ('财富信用卡', 'credit_card', '', 'USD', 200, true, 'liability', 'active', false)`)
	require.NoError(t, err)
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, institution, currency, balance, include_in_assets, liquidity_class, ia_account_id, status, deleted)
		VALUES ('财富投资包装账户', 'investment', '', 'CNY', 5000, true, 'fixed', 'ia-wealth-test', 'active', false)
		RETURNING id`).Scan(&wrapperID))
	require.Greater(t, wrapperID, int64(0))
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_asset_fx_rate (currency, rate_to_cny, rate_date, note)
		VALUES ('USD', 7, CURRENT_DATE, 'manual: test')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_asset_item
		(name, item_type, currency, balance, include_in_assets, liquidity_class)
		VALUES ('财富储值卡', 'stored_value', 'CNY', 500, true, 'liquid')`)
	require.NoError(t, err)

	// 投资分析账户：持仓 100×50=5000，现金净额 100-20=80，合计 5080 CNY
	iaAccountID := "ia-wealth-test"
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_accounts
		(id, name, type, broker, currency, cost_method, status)
		VALUES ($1, '财富投资账户', 'broker', '', 'CNY', 'fifo', 'active')`, iaAccountID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_assets
		(id, code, name, asset_type, market, currency)
		VALUES ('ia-wealth-asset', 'WEALTH-001', '财富测试标的', 'stock', 'CN-SH', 'CNY')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_positions
		(account_id, asset_id, shares, available_shares, locked_shares, avg_cost, cost_amount, last_price, currency, status)
		VALUES ($1, 'ia-wealth-asset', 100, 100, 0, 40, 4000, 50, 'CNY', 'holding')`, iaAccountID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_cash_flows (account_id, flow_type, amount, currency, flow_date)
		VALUES ($1, 'deposit', 100, 'CNY', CURRENT_DATE), ($2, 'withdraw', 20, 'CNY', CURRENT_DATE)`,
		iaAccountID, iaAccountID)
	require.NoError(t, err)

	resp, err := svc.Overview(ctx, nil)
	require.NoError(t, err)
	require.Equal(t, time.Now().Format("2006-01-02"), resp.AsOf)
	require.Equal(t, "CNY", resp.Currency)

	// 资产部分：银行卡 1000 + 独立条目 500 = 1500；负债 1400；关联 IA 包装账户 5000 不重复计入。
	require.InDelta(t, 1500, resp.Assets.TotalAssets, 1e-4)
	require.InDelta(t, 1400, resp.Assets.TotalLiabilities, 1e-4)
	require.InDelta(t, 100, resp.Assets.NetWorth, 1e-4)
	require.InDelta(t, 1500, resp.Assets.LiquidAssets, 1e-4)

	// 投资部分：账户价值 5080，持仓成本 4000，现金 80，未实现收益 1000。
	require.Equal(t, 1, resp.Investments.Accounts)
	require.InDelta(t, 5080, resp.Investments.TotalValueCNY, 1e-4)
	require.InDelta(t, 4000, resp.Investments.CostCNY, 1e-4)
	require.InDelta(t, 80, resp.Investments.CashBalanceCNY, 1e-4)
	require.InDelta(t, 1000, resp.Investments.UnrealizedPnL, 1e-4)

	// 合并口径：总资产 1500+5080=6580，负债 1400，净资产 5180，流动资产 1500+80=1580。
	require.InDelta(t, 6580, resp.Totals.TotalAssets, 1e-4)
	require.InDelta(t, 1400, resp.Totals.TotalLiabilities, 1e-4)
	require.InDelta(t, 5180, resp.Totals.NetWorth, 1e-4)
	require.InDelta(t, 1580, resp.Totals.LiquidAssets, 1e-4)
	require.InDelta(t, 5080, resp.Totals.InvestmentValue, 1e-4)

	// 关联包装账户对账：资产余额 5000 vs IA 价值 5080，差异 -80。
	require.Equal(t, 1, resp.Reconciliation.LinkedCount)
	require.Equal(t, 1, resp.Reconciliation.DiffCount)
	require.Len(t, resp.Reconciliation.Items, 1)
	recon := resp.Reconciliation.Items[0]
	require.Equal(t, wrapperID, recon.AssetAccountID)
	require.Equal(t, iaAccountID, recon.IAAccountID)
	require.Equal(t, "diff", recon.Status)
	require.InDelta(t, -80, recon.Difference, 1e-4)
	require.NotNil(t, resp.Metrics["total_net_worth"].Value)
	require.InDelta(t, 5180, *resp.Metrics["total_net_worth"].Value, 1e-4)
}
