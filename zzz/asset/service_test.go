package asset

import "testing"

func TestBuildOverview(t *testing.T) {
	accounts := []Account{
		{ID: 1, AccountType: AccountBankCard, Currency: "CNY", Balance: 1000, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
		{ID: 2, AccountType: AccountCreditCard, Currency: "CNY", Balance: 200, IncludeInAssets: true, LiquidityClass: LiquidityLiability},
		{ID: 3, AccountType: AccountBankCard, Currency: "USD", Balance: 100, IncludeInAssets: true, LiquidityClass: LiquidityShortTerm},
		{ID: 4, AccountType: AccountCash, Currency: "CNY", Balance: 999, IncludeInAssets: false, LiquidityClass: LiquidityLiquid},
	}
	items := []Item{
		{ID: 1, ItemType: ItemStoredValue, Balance: 50, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
		{ID: 2, ItemType: ItemRenewal, Balance: 999, IncludeInAssets: true, LiquidityClass: LiquidityLiquid, AccountID: int64Ptr(1)},
		{ID: 3, ItemType: ItemRenewal, Balance: 888, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
		{ID: 4, ItemType: ItemStoredValue, Currency: "USD", Balance: 10, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
	}
	fx := map[string]float64{"CNY": 1, "USD": 7}
	result := buildOverview(accounts, items, fx)
	if result.TotalAssets != 1820 {
		t.Fatalf("total assets=%v, want 1820", result.TotalAssets)
	}
	if result.TotalLiabilities != 200 {
		t.Fatalf("liabilities=%v, want 200", result.TotalLiabilities)
	}
	if result.NetWorth != 1620 {
		t.Fatalf("net worth=%v, want 1620", result.NetWorth)
	}
	if len(result.MissingFx) != 0 {
		t.Fatalf("unexpected missing fx: %v", result.MissingFx)
	}
	if len(result.ByCurrency) != 2 {
		t.Fatalf("expected 2 currencies, got %+v", result.ByCurrency)
	}
}

func TestBuildOverviewMissingFx(t *testing.T) {
	accounts := []Account{
		{AccountType: AccountBankCard, Currency: "CNY", Balance: 1000, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
		{AccountType: AccountBankCard, Currency: "USD", Balance: 100, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
	}
	result := buildOverview(accounts, nil, map[string]float64{})
	if result.TotalAssets != 1000 {
		t.Fatalf("total assets=%v, want 1000 (missing USD rate ignored)", result.TotalAssets)
	}
	if len(result.MissingFx) != 1 || result.MissingFx[0] != "USD" {
		t.Fatalf("missing fx=%v", result.MissingFx)
	}
}

func TestToCNY(t *testing.T) {
	if v, ok := toCNY(10, "CNY", nil); !ok || v != 10 {
		t.Fatalf("CNY conversion: %v %v", v, ok)
	}
	if v, ok := toCNY(10, "USD", map[string]float64{"USD": 7.2}); !ok || v != 72 {
		t.Fatalf("USD conversion: %v %v", v, ok)
	}
	if _, ok := toCNY(10, "EUR", nil); ok {
		t.Fatal("expected missing EUR rate")
	}
}

func TestRollupBillCategories(t *testing.T) {
	rootID, childID := int64(1), int64(2)
	categories := []Category{
		{ID: rootID, Name: "餐饮"},
		{ID: childID, Name: "外卖", ParentID: &rootID},
		{ID: 3, Name: "午餐", ParentID: &childID},
	}
	direct := []BillCategory{
		{CategoryID: 3, Name: "午餐", EntryType: EntryExpense, Amount: 100},
		{CategoryID: childID, Name: "外卖", EntryType: EntryExpense, Amount: 50},
	}
	rollup := rollupBillCategories(categories, direct)
	byName := map[string]float64{}
	for _, item := range rollup {
		byName[item.Name] = item.Amount
	}
	if byName["午餐"] != 100 || byName["外卖"] != 150 || byName["餐饮"] != 150 {
		t.Fatalf("unexpected rollup: %+v", rollup)
	}
}

func TestRound4(t *testing.T) {
	if round4(1.234567) != 1.2346 {
		t.Fatalf("round4=%v", round4(1.234567))
	}
}

func int64Ptr(v int64) *int64 { return &v }
