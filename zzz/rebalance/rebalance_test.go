package rebalance

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

func TestValidateProfileDefaultsAndErrors(t *testing.T) {
	p := &Profile{Name: "  稳健配置  ", DriftThresholdPercent: 5}
	require.NoError(t, validateProfile(p))
	require.Equal(t, "稳健配置", p.Name)
	require.Equal(t, "CNY", p.Currency)
	require.Equal(t, ProfileStatusActive, p.Status)

	bad := *p
	bad.Currency = "USD"
	require.Error(t, validateProfile(&bad))

	bad = *p
	bad.DriftThresholdPercent = -1
	require.Error(t, validateProfile(&bad))

	bad = *p
	bad.Status = "unknown"
	require.Error(t, validateProfile(&bad))
}

func TestValidateTargetsSumAndDuplicates(t *testing.T) {
	items, err := validateTargets([]TargetItem{
		{AssetClass: " Equity ", TargetPercent: 60, TolerancePercent: 5},
		{AssetClass: "cash", TargetPercent: 20},
		{AssetClass: "fixed_income", TargetPercent: 20},
	})
	require.NoError(t, err)
	require.Len(t, items, 3)
	require.Equal(t, "equity", items[0].AssetClass)

	_, err = validateTargets([]TargetItem{{AssetClass: "equity", TargetPercent: 90}})
	require.Error(t, err)
	var re *RebalanceError
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrTargetSum, re.Code)

	_, err = validateTargets([]TargetItem{
		{AssetClass: "equity", TargetPercent: 50},
		{AssetClass: "equity", TargetPercent: 50},
	})
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrDuplicateTarget, re.Code)

	_, err = validateTargets(nil)
	require.Error(t, err)
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrTargetSum, re.Code)
}

func TestSeedPermissionsRebalance(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	other, err := rbac.CreatePermission("wealth.read", "wealth", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))

	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	names := map[string]bool{}
	for _, p := range viewerPerms {
		names[p.Name] = true
	}
	require.True(t, names["wealth.read"], "保留其他模块权限")
	require.True(t, names["rebalance.read"])
	require.False(t, names["rebalance.create"])

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["rebalance.read"])
	require.True(t, editorNames["rebalance.create"])
	require.True(t, editorNames["rebalance.update"])
	require.True(t, editorNames["rebalance.delete"])
}
