package wealth

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsWealth(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	def, ok := registry.Get("wealth.overview")
	require.True(t, ok)
	require.False(t, def.Mutating)
	require.Contains(t, def.Scopes, authz.ScopeOwnerRead)
}
