package rebalance

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsRebalance(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	byName := map[string]action.Definition{}
	for _, def := range registry.List() {
		byName[def.Name] = def
	}
	for _, name := range []string{
		"rebalance.profiles.list", "rebalance.profile.get", "rebalance.profile.create",
		"rebalance.profile.update", "rebalance.targets.replace", "rebalance.worksheet",
		"rebalance.draft.create", "rebalance.drafts.list",
	} {
		require.Contains(t, byName, name)
	}
	require.False(t, byName["rebalance.worksheet"].Mutating)
	require.True(t, byName["rebalance.draft.create"].Mutating)
	require.Contains(t, byName["rebalance.profile.create"].Scopes, authz.ScopeOwnerWrite)
}
