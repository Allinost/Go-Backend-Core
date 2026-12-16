package financehealth

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

func TestSeedPermissionsReconcilesExistingRole(t *testing.T) {
	store := auth.NewInMemoryRBACStore()
	rbac := auth.NewRBACService(store)

	other, err := rbac.CreatePermission("dm.asset.read", "dm.asset", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))

	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	viewerNames := map[string]bool{}
	for _, p := range viewerPerms {
		viewerNames[p.Name] = true
	}
	require.True(t, viewerNames["dm.asset.read"], "保留其他模块权限")
	require.True(t, viewerNames["finance.health.read"], "viewer 补齐只读权限")
	require.False(t, viewerNames["finance.health.update"], "viewer 不应有更新权限")

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["finance.health.read"])
	require.True(t, editorNames["finance.health.update"])
}
