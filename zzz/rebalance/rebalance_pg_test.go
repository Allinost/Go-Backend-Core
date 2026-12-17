package rebalance

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func newPGRebalanceService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	return NewService(NewRepository(db)), db
}

func TestRebalanceProfilesAndTargetsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, db := newPGRebalanceService(t)
	admin := AccessScope{UserID: 1, All: true}

	var subjectID int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type, owner_user_id, status)
		VALUES ('再平衡主体', 'person', 1, 'active') RETURNING id`).Scan(&subjectID))
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role) VALUES ($1, 99, 'viewer')`, subjectID)
	require.NoError(t, err)

	threshold := 5.0
	view, err := svc.CreateProfile(ctx, &CreateProfileReq{
		SubjectID: &subjectID, Name: "稳健配置", DriftThresholdPercent: &threshold,
	}, "tester", admin)
	require.NoError(t, err)
	require.NotZero(t, view.ID)
	require.InDelta(t, 5, view.DriftThresholdPercent, 1e-4)
	require.Empty(t, view.Targets)

	view, err = svc.ReplaceTargets(ctx, view.ID, &ReplaceTargetsReq{Items: []TargetItem{
		{AssetClass: "equity", TargetPercent: 60, TolerancePercent: 5},
		{AssetClass: "fixed_income", TargetPercent: 30},
		{AssetClass: "cash", TargetPercent: 10},
	}}, admin)
	require.NoError(t, err)
	require.Len(t, view.Targets, 3)
	require.InDelta(t, 60, view.Targets[0].TargetPercent, 1e-4)

	_, err = svc.ReplaceTargets(ctx, view.ID, &ReplaceTargetsReq{Items: []TargetItem{
		{AssetClass: "equity", TargetPercent: 90},
	}}, admin)
	require.Error(t, err)
	var re *RebalanceError
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrTargetSum, re.Code)

	// 主体成员只读范围可见，其他用户不可见。
	memberList, err := svc.ListProfiles(ctx, &ListProfilesReq{}, AccessScope{UserID: 99})
	require.NoError(t, err)
	require.Equal(t, 1, memberList.Total)
	otherList, err := svc.ListProfiles(ctx, &ListProfilesReq{}, AccessScope{UserID: 100})
	require.NoError(t, err)
	require.Equal(t, 0, otherList.Total)
	_, err = svc.GetProfile(ctx, view.ID, AccessScope{UserID: 100})
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrProfileForbidden, re.Code)

	targets, err := svc.ListTargets(ctx, view.ID, admin)
	require.NoError(t, err)
	require.Len(t, targets.Items, 3)

	newName := "平衡配置"
	updated, err := svc.UpdateProfile(ctx, view.ID, &UpdateProfileReq{Name: &newName}, "editor", admin)
	require.NoError(t, err)
	require.Equal(t, newName, updated.Name)

	require.NoError(t, svc.DeleteProfile(ctx, view.ID, "tester", admin))
	_, err = svc.GetProfile(ctx, view.ID, admin)
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrProfileNotFound, re.Code)

	// 迁移 041 已为资产账户与条目增加 asset_class 字段。
	var accountClass int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'zzz_asset_account' AND column_name = 'asset_class'`).
		Scan(&accountClass))
	require.Equal(t, 1, accountClass)
}

func TestRebalanceWorksheetDraftPostgres(t *testing.T) {
	ctx := context.Background()
	svc, db := newPGRebalanceService(t)
	admin := AccessScope{UserID: 1, All: true}

	profile, err := svc.CreateProfile(ctx, &CreateProfileReq{Name: "工作表配置"}, "tester", admin)
	require.NoError(t, err)
	_, err = svc.ReplaceTargets(ctx, profile.ID, &ReplaceTargetsReq{Items: []TargetItem{
		{AssetClass: "equity", TargetPercent: 60},
		{AssetClass: "cash", TargetPercent: 40},
	}}, admin)
	require.NoError(t, err)

	_, err = db.ExecContext(ctx, `INSERT INTO zzz_asset_account
		(name, account_type, currency, balance, include_in_assets, liquidity_class, asset_class, status, deleted)
		VALUES ('工作表现金', 'cash', 'CNY', 4000, true, 'liquid', 'cash', 'active', false),
		       ('工作表股票', 'other', 'CNY', 2000, true, 'long_term', 'equity', 'active', false)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_accounts
		(id, name, type, broker, currency, cost_method, status)
		VALUES ('ia-ws-test', '工作表投资账户', 'broker', '', 'CNY', 'fifo', 'active')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_assets
		(id, code, name, asset_type, market, currency, asset_class)
		VALUES ('ia-ws-asset', 'WS-001', '工作表股票标的', 'stock', 'CN-SH', 'CNY', 'equity')`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO zzz_ia_positions
		(account_id, asset_id, shares, available_shares, locked_shares, avg_cost, cost_amount, last_price, currency, status)
		VALUES ('ia-ws-test', 'ia-ws-asset', 80, 80, 0, 40, 3200, 50, 'CNY', 'holding')`)
	require.NoError(t, err)

	ws, err := svc.Worksheet(ctx, profile.ID, admin, "2026-12-17")
	require.NoError(t, err)
	require.Equal(t, "2026-12-17", ws.AsOf)
	require.InDelta(t, 10000, ws.TotalValueCNY, 1e-4) // 现金 4000 + 股票账户 2000 + IA 持仓 4000
	require.Len(t, ws.Rows, 2)
	require.Equal(t, "equity", ws.Rows[0].AssetClass)
	require.InDelta(t, 6000, ws.Rows[0].CurrentValueCNY, 1e-4)
	require.False(t, ws.Rows[0].Breach)
	require.Equal(t, "hold", ws.Rows[0].Action)

	csvData, err := svc.ExportWorksheetCSV(ctx, profile.ID, admin, "2026-12-17")
	require.NoError(t, err)
	require.Contains(t, string(csvData), "asset_class,current_value_cny")

	draft, err := svc.CreateDraft(ctx, profile.ID, &CreateDraftReq{Name: "2026-12 再平衡草案", AsOf: "2026-12-17"}, "tester", admin)
	require.NoError(t, err)
	require.NotZero(t, draft.ID)
	var payload WorksheetResp
	require.NoError(t, json.Unmarshal(draft.Payload, &payload))
	require.InDelta(t, 10000, payload.TotalValueCNY, 1e-4)
	require.Equal(t, ws.Rows[0].AssetClass, payload.Rows[0].AssetClass)

	list, err := svc.ListDrafts(ctx, profile.ID, admin)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	got, err := svc.GetDraft(ctx, draft.ID, admin)
	require.NoError(t, err)
	require.Equal(t, draft.ID, got.ID)
	require.NoError(t, svc.DeleteDraft(ctx, draft.ID, admin))
	_, err = svc.GetDraft(ctx, draft.ID, admin)
	require.Error(t, err)
	var re *RebalanceError
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrDraftNotFound, re.Code)
}
