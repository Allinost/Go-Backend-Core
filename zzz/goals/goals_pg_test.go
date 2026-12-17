package goals

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func newPGGoalsService(t *testing.T) (*Service, *Repository, *sql.DB) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo, db
}

func TestGoalsCRUDValuationProjectionPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := newPGGoalsService(t)
	adminScope := AccessScope{UserID: 1, All: true}

	var subjectID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('目标测试主体', 'person', 1, 'active') RETURNING id`).Scan(&subjectID))
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role)
		VALUES ($1, 99, 'viewer')`, subjectID)
	require.NoError(t, err)

	var assetAccountID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('目标资产账户', 'bank_card', 'CNY', 100000, 'active', false, $1) RETURNING id`, subjectID).Scan(&assetAccountID))

	iaAccountID := "ia-goal-test-account"
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_accounts
		(id, name, type, broker, currency, cost_method, status) VALUES ($1, '目标投资账户', 'broker', '', 'CNY', 'fifo', 'active')`, iaAccountID)
	require.NoError(t, err)
	iaAssetID := "ia-goal-test-asset"
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_assets
		(id, code, name, asset_type, market, currency) VALUES ($1, 'GOAL-001', '目标测试标的', 'stock', 'CN-SH', 'CNY')`, iaAssetID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_positions
		(account_id, asset_id, shares, available_shares, locked_shares, avg_cost, cost_amount, last_price, currency, status)
		VALUES ($1, $2, 100, 100, 0, 40, 4000, 50, 'CNY', 'holding')`, iaAccountID, iaAssetID)
	require.NoError(t, err)
	// 现金净额 = 入金 500 - 出金 200 = 300，账户总价值 = 5000 + 300 = 5300
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_cash_flows (account_id, flow_type, amount, currency, flow_date)
		VALUES ($1, 'deposit', 500, 'CNY', CURRENT_DATE), ($2, 'withdraw', 200, 'CNY', CURRENT_DATE)`, iaAccountID, iaAccountID)
	require.NoError(t, err)

	targetDate := time.Now().AddDate(5, 0, 0).Format(goalDateLayout)
	view, err := svc.CreateGoal(ctx, &CreateGoalReq{
		SubjectID: &subjectID, Name: "购房首付", GoalType: "home", TargetAmount: 200000,
		TargetDate: targetDate, MonthlyContribution: 2000, Note: "测试目标",
	}, "tester", adminScope)
	require.NoError(t, err)
	require.Equal(t, goalID(view), view.ID)
	require.InDelta(t, 0.03, view.ConservativeReturn, 1e-9)
	require.InDelta(t, 0.05, view.BaseReturn, 1e-9)
	require.InDelta(t, 0.08, view.OptimisticReturn, 1e-9)
	require.InDelta(t, 0, view.CurrentValue, 1e-6)

	// 绑定账户份额：资产账户 50% = 50000，投资账户 20% = 1060，合计 51060
	updated, err := svc.ReplaceGoalShares(ctx, view.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: "asset", AccountID: int64Text(assetAccountID), SharePercent: 50},
		{AccountKind: "ia", AccountID: iaAccountID, SharePercent: 20},
	}}, adminScope)
	require.NoError(t, err)
	require.InDelta(t, 51060, updated.CurrentValue, 1e-4)
	require.InDelta(t, 25.53, updated.ProgressPercent, 0.01)
	require.Len(t, updated.Shares, 2)
	require.Len(t, updated.ShareBreakdown, 2)
	var foundAsset, foundIA bool
	for _, b := range updated.ShareBreakdown {
		switch b.AccountKind {
		case "asset":
			foundAsset = true
			require.InDelta(t, 100000, b.AccountValueCNY, 1e-4)
			require.InDelta(t, 50000, b.AllocatedValue, 1e-4)
		case "ia":
			foundIA = true
			require.InDelta(t, 5300, b.AccountValueCNY, 1e-4)
			require.InDelta(t, 1060, b.AllocatedValue, 1e-4)
		}
	}
	require.True(t, foundAsset && foundIA)

	// 同账户跨目标份额合计不得超过 100%
	second, err := svc.CreateGoal(ctx, &CreateGoalReq{
		Name: "应急金", TargetAmount: 50000, TargetDate: targetDate,
	}, "tester", adminScope)
	require.NoError(t, err)
	_, err = svc.ReplaceGoalShares(ctx, second.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: "asset", AccountID: int64Text(assetAccountID), SharePercent: 60},
	}}, adminScope)
	require.Error(t, err)
	var ge *GoalError
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrShareExceeded, ge.Code)
	_, err = svc.ReplaceGoalShares(ctx, second.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: "asset", AccountID: int64Text(assetAccountID), SharePercent: 40},
	}}, adminScope)
	require.NoError(t, err)

	// 更新目标字段
	newTarget := 250000.0
	newMonthly := 3000.0
	updGoal, err := svc.UpdateGoal(ctx, view.ID, &UpdateGoalReq{
		TargetAmount: &newTarget, MonthlyContribution: &newMonthly,
	}, "editor", adminScope)
	require.NoError(t, err)
	require.InDelta(t, 250000, updGoal.TargetAmount, 1e-4)
	require.InDelta(t, 3000, updGoal.MonthlyContribution, 1e-4)
	require.InDelta(t, 51060, updGoal.CurrentValue, 1e-4)

	// 列表与汇总
	list, err := svc.ListGoals(ctx, &ListGoalsReq{Page: 1, PageSize: 1}, adminScope)
	require.NoError(t, err)
	require.Equal(t, 2, list.Total)
	require.True(t, list.HasMore)
	require.Len(t, list.Items, 1)
	require.Equal(t, 2, list.Summary.Goals)
	require.InDelta(t, 51060+40000, list.Summary.TotalCurrentValue, 1e-4)

	// 访问范围：非管理员无关联时不可见，加入主体成员后可见
	otherScope := AccessScope{UserID: 99}
	otherList, err := svc.ListGoals(ctx, &ListGoalsReq{}, otherScope)
	require.NoError(t, err)
	require.Equal(t, 1, otherList.Total)
	require.Equal(t, view.ID, otherList.Items[0].ID)
	noAccessScope := AccessScope{UserID: 100}
	noAccessList, err := svc.ListGoals(ctx, &ListGoalsReq{}, noAccessScope)
	require.NoError(t, err)
	require.Equal(t, 0, noAccessList.Total)
	_, err = svc.GetGoal(ctx, view.ID, noAccessScope)
	require.Error(t, err)
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrGoalForbidden, ge.Code)

	// 投影与 CSV
	asOf := time.Now().Format(goalDateLayout)
	proj, err := svc.GetGoalProjection(ctx, view.ID, adminScope, asOf, 60)
	require.NoError(t, err)
	require.Equal(t, 60, proj.HorizonMonths)
	require.Len(t, proj.Scenarios, 3)
	require.Len(t, proj.Milestones, 4)
	require.Len(t, proj.Curve, 61)
	require.Greater(t, proj.RequiredMonthlyContribution, 0.0)
	csvData, err := BuildProjectionCSV(proj)
	require.NoError(t, err)
	require.NotEmpty(t, csvData)

	// 删除后不再可见
	require.NoError(t, svc.DeleteGoal(ctx, second.ID, "tester", adminScope))
	_, err = svc.GetGoal(ctx, second.ID, adminScope)
	require.Error(t, err)
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrGoalNotFound, ge.Code)

	// 校验已绑定份额的账户查询接口
	sharesResp, err := svc.ListGoalShares(ctx, view.ID, adminScope)
	require.NoError(t, err)
	require.Len(t, sharesResp.Items, 2)
	require.InDelta(t, 51060, sharesResp.CurrentValue, 1e-4)
	_ = repo
}

func goalID(v *GoalView) int64 { return v.ID }

func int64Text(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
