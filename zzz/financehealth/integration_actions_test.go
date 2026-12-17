package financehealth

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsFinanceHealth(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	byName := map[string]action.Definition{}
	for _, def := range registry.List() {
		byName[def.Name] = def
	}
	for _, name := range []string{
		"finance.health.findings", "finance.health.dismissals",
		"finance.health.dismiss", "finance.health.fix",
	} {
		require.Contains(t, byName, name)
	}
	require.False(t, byName["finance.health.findings"].Mutating)
	require.True(t, byName["finance.health.dismiss"].Mutating)
	require.Contains(t, byName["finance.health.dismiss"].Scopes, authz.ScopeOwnerWrite)
	require.Contains(t, byName["finance.health.findings"].Scopes, authz.ScopeOwnerRead)
}
