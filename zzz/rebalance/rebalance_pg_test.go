package rebalance

import (
	"context"
	"database/sql"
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
	_, err := db.ExecContext(ctx, `INSERT INTO zzz_fin_subject_member (subject_id, user_id, role) VALUES (?, 99, 'viewer')`, subjectID)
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
