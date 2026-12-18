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
		"asset.overview", "asset.account.list", "asset.account.create",
		"asset.account.update", "asset.account.delete",
		"asset.category.update", "asset.category.delete",
		"asset.item.create",
		"asset.ledger.list", "asset.ledger.create", "asset.ledger.batch_create",
		"asset.ledger.update", "asset.ledger.delete",
		"asset.bill.monthly", "asset.bill.yearly",
		"asset.fx.upsert", "asset.snapshot.create",
		"asset.retirement.plan.get", "asset.retirement.plan.create",
		"asset.retirement.baseline.derive", "asset.retirement.simulate", "asset.retirement.compare",
	} {
		if !names[want] {
			t.Fatalf("missing action %s", want)
		}
	}
	if names["asset.retirement.plan.create"] {
		for _, def := range registry.List() {
			if def.Name == "asset.retirement.plan.create" {
				if !def.Mutating {
					t.Fatal("retirement.plan.create 必须是 mutating 写操作")
				}
				if len(def.Scopes) == 0 || def.Scopes[0] != "owner:write" {
					t.Fatalf("retirement.plan.create scope=%v, want owner:write", def.Scopes)
				}
			}
		}
	}
}
