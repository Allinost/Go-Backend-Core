package backup

import (
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/stretchr/testify/require"
)

func TestSeedPermissionsIdempotent(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))
	perms, err := rbac.ListPermissions()
	require.NoError(t, err)
	names := map[string]bool{}
	for _, p := range perms {
		names[p.Name] = true
	}
	require.True(t, names["ops.backup.read"])
	require.True(t, names["ops.backup.execute"])
}
