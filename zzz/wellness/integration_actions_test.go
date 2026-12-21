package wellness

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsWellness(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	byName := map[string]action.Definition{}
	for _, def := range registry.List() {
		byName[def.Name] = def
	}
	readOnly := []string{
		"wellness.profiles.list", "wellness.profile.get",
		"wellness.budgets.list", "wellness.scenarios.list",
		"wellness.retirement_suggestions",
	}
	for _, name := range readOnly {
		def, ok := byName[name]
		require.True(t, ok, name)
		require.False(t, def.Mutating, name)
		require.Contains(t, def.Scopes, authz.ScopeOwnerRead)
	}
	mutating := []string{
		"wellness.profile.create", "wellness.profile.update", "wellness.profile.delete",
		"wellness.budget.create", "wellness.budget.update", "wellness.budget.delete",
		"wellness.scenario.create", "wellness.scenario.update", "wellness.scenario.delete",
	}
	for _, name := range mutating {
		def, ok := byName[name]
		require.True(t, ok, name)
		require.True(t, def.Mutating, name)
		require.Contains(t, def.Scopes, authz.ScopeOwnerWrite)
	}
	require.Len(t, registry.List(), len(readOnly)+len(mutating))

	// 参数解析失败返回业务参数错误，不触发 nil repo。
	def := byName["wellness.profile.get"]
	_, err := def.Handler(context.Background(), action.Request{Params: []byte("{")})
	require.Error(t, err)
	var we *WellnessError
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidParams, we.Code)
	require.Equal(t, "openclaw", wellnessActionActor(action.Request{}))
	require.Equal(t, "agent", wellnessActionActor(action.Request{Actor: " agent "}))
}
