package asset

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// TestSeedPermissionsReconcilesExistingRole 验证已存在但权限不全的 viewer/editor 角色会被补齐。
func TestSeedPermissionsReconcilesExistingRole(t *testing.T) {
	store := auth.NewInMemoryRBACStore()
	rbac := auth.NewRBACService(store)

	dm, err := rbac.CreatePermission("dm.asset.read", "dm.asset", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{dm.ID}))

	require.NoError(t, SeedPermissions(rbac))

	perms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	names := map[string]bool{}
	for _, p := range perms {
		names[p.Name] = true
	}
	require.True(t, names["dm.asset.read"], "保留其他模块权限")
	require.True(t, names["asset.account.read"], "补齐资产只读权限")
	require.False(t, names["asset.account.create"], "viewer 不应有写权限")

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	require.NotEmpty(t, editorPerms)
}
