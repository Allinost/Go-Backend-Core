package backup

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActionsBackup(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil, nil, nil)))
	byName := map[string]action.Definition{}
	for _, def := range registry.List() {
		byName[def.Name] = def
	}
	for _, name := range []string{
		"backup.modules.list", "backup.jobs.list", "backup.job.get",
		"backup.export.create", "backup.restore.dry_run",
	} {
		require.Contains(t, byName, name)
	}
	require.False(t, byName["backup.modules.list"].Mutating)
	require.True(t, byName["backup.restore.dry_run"].Mutating)
	require.Contains(t, byName["backup.export.create"].Scopes, authz.ScopeIntegrationManage)
}
