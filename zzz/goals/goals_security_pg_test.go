package goals

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGoalsShareAccessLeakAndConcurrencyPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _, db := newPGGoalsService(t)
	adminScope := AccessScope{UserID: 1, All: true}
	user7 := AccessScope{UserID: 7}
	user8 := AccessScope{UserID: 8}

	var subjectA, subjectB int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('目标主体A', 'person', 7, 'active') RETURNING id`).Scan(&subjectA))
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('目标主体B', 'person', 8, 'active') RETURNING id`).Scan(&subjectB))
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role)
		VALUES ($1, 8, 'viewer')`, subjectA)
	require.NoError(t, err)

	var accountA, accountB int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('主体A资产账户', 'bank_card', 'CNY', 10000, 'active', false, $1) RETURNING id`, subjectA).Scan(&accountA))
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted, subject_id)
		VALUES ('主体B资产账户', 'bank_card', 'CNY', 10000, 'active', false, $1) RETURNING id`, subjectB).Scan(&accountB))
	iaAccountB := "ia-goal-subject-b"
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_accounts
		(id, name, type, broker, currency, cost_method, status, subject_id) VALUES ($1, '主体B投资账户', 'broker', '', 'CNY', 'fifo', 'active', $2)`, iaAccountB, subjectB)
	require.NoError(t, err)

	targetDate := time.Now().AddDate(5, 0, 0).Format(goalDateLayout)
	goal7, err := svc.CreateGoal(ctx, &CreateGoalReq{
		Name: "用户7目标", TargetAmount: 100000, TargetDate: targetDate,
	}, "user7", user7)
	require.NoError(t, err)
	goal8, err := svc.CreateGoal(ctx, &CreateGoalReq{
		Name: "用户8目标", TargetAmount: 100000, TargetDate: targetDate,
	}, "user8", user8)
	require.NoError(t, err)

	// 绑定其他主体账户必须被拒绝（资产账户与 IA 账户）。
	_, err = svc.ReplaceGoalShares(ctx, goal7.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindAsset, AccountID: int64Text(accountB), SharePercent: 10},
	}}, user7)
	require.Error(t, err)
	var ge *GoalError
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrGoalForbidden, ge.Code)
	_, err = svc.ReplaceGoalShares(ctx, goal7.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindIA, AccountID: iaAccountB, SharePercent: 10},
	}}, user7)
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrGoalForbidden, ge.Code)

	// 绑定可访问主体账户成功。
	_, err = svc.ReplaceGoalShares(ctx, goal7.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindAsset, AccountID: int64Text(accountA), SharePercent: 60},
	}}, user7)
	require.NoError(t, err)

	// 跨目标超配错误不得泄露其他目标已分配合计。
	_, err = svc.ReplaceGoalShares(ctx, goal8.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindAsset, AccountID: int64Text(accountA), SharePercent: 50},
	}}, user8)
	require.Error(t, err)
	require.ErrorAs(t, err, &ge)
	require.Equal(t, ErrShareExceeded, ge.Code)
	require.NotContains(t, ge.Message, "60.00")
	require.NotContains(t, ge.Message, "60%")

	// 并发替换同一账户份额：事务内锁与复核保证合计不超过 100%。
	for round := 0; round < 5; round++ {
		var accountID int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
			(name, account_type, currency, balance, status, deleted, subject_id)
			VALUES ('并发测试账户', 'bank_card', 'CNY', 10000, 'active', false, $1) RETURNING id`, subjectA).Scan(&accountID))
		g1, err := svc.CreateGoal(ctx, &CreateGoalReq{Name: "并发目标1", TargetAmount: 10000, TargetDate: targetDate}, "admin", adminScope)
		require.NoError(t, err)
		g2, err := svc.CreateGoal(ctx, &CreateGoalReq{Name: "并发目标2", TargetAmount: 10000, TargetDate: targetDate}, "admin", adminScope)
		require.NoError(t, err)
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, goalID := range []int64{g1.ID, g2.ID} {
			wg.Add(1)
			go func(id int64) {
				defer wg.Done()
				<-start
				_, rerr := svc.ReplaceGoalShares(ctx, id, &ReplaceSharesReq{Items: []GoalShareItem{
					{AccountKind: AccountKindAsset, AccountID: int64Text(accountID), SharePercent: 60},
				}}, adminScope)
				errs <- rerr
			}(goalID)
		}
		close(start)
		wg.Wait()
		close(errs)
		success, exceeded := 0, 0
		for rerr := range errs {
			if rerr == nil {
				success++
				continue
			}
			var rge *GoalError
			require.ErrorAs(t, rerr, &rge)
			require.Equal(t, ErrShareExceeded, rge.Code)
			exceeded++
		}
		require.Equal(t, 1, success, "共享账户并发写入只能有一个成功")
		require.Equal(t, 1, exceeded)
		var total float64
		require.NoError(t, db.QueryRowContext(ctx, `SELECT COALESCE(SUM(s.share_percent), 0)
			FROM zzz_goal_account_share s JOIN zzz_goal g ON g.id = s.goal_id AND g.deleted = false
			WHERE s.account_kind = 'asset' AND s.account_id = $1`, int64Text(accountID)).Scan(&total))
		require.LessOrEqual(t, total, 100.0001)
	}
}

func TestGoalsListBatchViewMatchesDetailPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _, db := newPGGoalsService(t)
	adminScope := AccessScope{UserID: 1, All: true}
	targetDate := time.Now().AddDate(5, 0, 0).Format(goalDateLayout)

	var accountID, deletedAccountID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted)
		VALUES ('批量估值账户', 'bank_card', 'USD', 100, 'active', false) RETURNING id`).Scan(&accountID))
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, status, deleted)
		VALUES ('批量已删除账户', 'bank_card', 'CNY', 50, 'active', false) RETURNING id`).Scan(&deletedAccountID))
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_asset_fx_rate (currency, rate_to_cny, rate_date) VALUES ('USD', 7.2, CURRENT_DATE)`)
	require.NoError(t, err)

	g1, err := svc.CreateGoal(ctx, &CreateGoalReq{Name: "批量目标1", TargetAmount: 10000, TargetDate: targetDate}, "admin", adminScope)
	require.NoError(t, err)
	g2, err := svc.CreateGoal(ctx, &CreateGoalReq{Name: "批量目标2", TargetAmount: 10000, TargetDate: targetDate}, "admin", adminScope)
	require.NoError(t, err)
	_, err = svc.ReplaceGoalShares(ctx, g1.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindAsset, AccountID: int64Text(accountID), SharePercent: 50},
		{AccountKind: AccountKindAsset, AccountID: int64Text(deletedAccountID), SharePercent: 10},
	}}, adminScope)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE zzz_asset_account SET deleted = true, deleted_at = now() WHERE id = $1`, deletedAccountID)
	require.NoError(t, err)
	require.NoError(t, err)
	_, err = svc.ReplaceGoalShares(ctx, g2.ID, &ReplaceSharesReq{Items: []GoalShareItem{
		{AccountKind: AccountKindAsset, AccountID: int64Text(accountID), SharePercent: 50},
	}}, adminScope)
	require.NoError(t, err)

	list, err := svc.ListGoals(ctx, &ListGoalsReq{Page: 1, PageSize: 10}, adminScope)
	require.NoError(t, err)
	require.Equal(t, 2, list.Total)
	require.Len(t, list.Items, 2)
	for _, item := range list.Items {
		detail, err := svc.GetGoal(ctx, item.ID, adminScope)
		require.NoError(t, err)
		require.InDelta(t, detail.CurrentValue, item.CurrentValue, 1e-6)
		require.Equal(t, detail.Warnings, item.Warnings)
		require.Len(t, item.ShareBreakdown, len(detail.ShareBreakdown))
	}
	// 两个目标合计当前价值 = 100*7.2*(50%+50%) = 720，汇总保持全量口径。
	require.InDelta(t, 720, list.Summary.TotalCurrentValue, 1e-4)
}
