package food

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
		"food.merchant.list", "food.offer.list", "food.offer.today",
		"food.calendar.low_price", "food.stored_value.list", "food.stored_value.txn",
		"food.recipe.list",
		"food.merchant_tag.list", "food.merchant_tag.create", "food.merchant_tag.update", "food.merchant_tag.delete",
	} {
		if !names[want] {
			t.Fatalf("missing action %s", want)
		}
	}
}
