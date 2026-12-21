package developmentmanager_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
	dm "github.com/Allinost/go-backend-core/zzz/developmentManager"
)

func TestRestoreProjectRestoresSameBatchChildrenPostgres(t *testing.T) {
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := dm.NewRepository(db)
	svc := dm.NewService(repo)
	ctx := context.Background()

	p1, err := svc.CreateProject(ctx, &dm.CreateProjectReq{
		ProjectKey: "itest-restore-a", Name: "UATPROD-恢复项目A", Type: dm.ProjectTypeBase,
	}, "tester")
	require.NoError(t, err)
	p2, err := svc.CreateProject(ctx, &dm.CreateProjectReq{
		ProjectKey: "itest-restore-b", Name: "UATPROD-恢复项目B", Type: dm.ProjectTypeBase,
	}, "tester")
	require.NoError(t, err)

	rel, err := svc.CreateRelation(ctx, p1.ID, &dm.CreateRelationReq{ToProjectID: p2.ID, RelationType: dm.RelationRelated}, "tester")
	require.NoError(t, err)
	assetKeep, err := svc.CreateAsset(ctx, p1.ID, &dm.CreateAssetReq{Category: dm.AssetCategoryCode, Title: "UATPROD-同批资产", URI: "README.md"})
	require.NoError(t, err)
	assetEarly, err := svc.CreateAsset(ctx, p1.ID, &dm.CreateAssetReq{Category: dm.AssetCategoryCode, Title: "UATPROD-提前删除资产", URI: "OLD.md"})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteAsset(ctx, assetEarly.ID))

	require.NoError(t, svc.DeleteProject(ctx, p1.ID, true))
	deleted, err := repo.GetProject(ctx, p1.ID)
	require.NoError(t, err)
	require.True(t, deleted.Deleted)
	require.NotNil(t, deleted.DeletedAt)

	restored, err := svc.RestoreProject(ctx, p1.ID, "tester")
	require.NoError(t, err)
	require.False(t, restored.Deleted)
	require.Nil(t, restored.DeletedAt)
	require.Equal(t, "tester", restored.UpdatedBy)

	gotRel, err := repo.GetRelation(ctx, rel.ID)
	require.NoError(t, err)
	require.False(t, gotRel.Deleted)
	gotKeep, err := repo.GetAsset(ctx, assetKeep.ID)
	require.NoError(t, err)
	require.False(t, gotKeep.Deleted)
	gotEarly, err := repo.GetAsset(ctx, assetEarly.ID)
	require.NoError(t, err)
	require.True(t, gotEarly.Deleted)

	// 已启用项目幂等返回
	again, err := svc.RestoreProject(ctx, p1.ID, "tester")
	require.NoError(t, err)
	require.False(t, again.Deleted)
}
