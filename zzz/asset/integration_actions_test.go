package asset

import (
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestRegisterActions(t *testing.T) {
	registry := action.NewRegistry()
	if err := RegisterActions(registry, NewService(nil)); err != nil {
		t.Fatalf("RegisterActions: %v", err)
	}
	names := map[string]bool{}
	for _, def := range registry.List() {
		names[def.Name] = true
	}
	for _, want := range []string{
		"asset.overview", "asset.account.list", "asset.account.create", "asset.item.create",
		"asset.ledger.list", "asset.ledger.create", "asset.bill.monthly", "asset.bill.yearly",
		"asset.fx.upsert", "asset.snapshot.create", "asset.retirement.simulate",
	} {
		if !names[want] {
			t.Fatalf("missing action %s", want)
		}
	}
}
