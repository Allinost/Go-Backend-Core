package ia

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActions(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	names := map[string]bool{}
	for _, def := range registry.List() {
		names[def.Name] = true
	}
	for _, name := range []string{
		"ia.account.list", "ia.overview", "ia.position.list", "ia.transaction.list",
		"ia.import.transactions_json", "ia.import.transactions_csv",
	} {
		require.True(t, names[name], "missing action %s", name)
	}
}
