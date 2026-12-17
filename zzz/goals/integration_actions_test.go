package goals

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsGoals(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	byName := map[string]action.Definition{}
	for _, def := range registry.List() {
		byName[def.Name] = def
	}
	for _, name := range []string{
		"goals.list", "goals.get", "goals.projection", "goals.create",
		"goals.update", "goals.shares.replace", "goals.delete",
	} {
		require.Contains(t, byName, name)
	}
	require.False(t, byName["goals.projection"].Mutating)
	require.True(t, byName["goals.create"].Mutating)
	require.Contains(t, byName["goals.create"].Scopes, authz.ScopeOwnerWrite)
	require.Contains(t, byName["goals.list"].Scopes, authz.ScopeOwnerRead)
}
