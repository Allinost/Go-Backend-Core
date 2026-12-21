package financehealth

import "testing"

func TestDeriveIAPositionSharesCoversOpeningAndCorporateActions(t *testing.T) {
	// 期初 100；买入 50；送转 20；1拆2；卖出 40；转入 10；转出 5 => (100+50+20)*2 - 40 + 10 - 5 = 305
	flows := []iaShareFlow{
		{tradeType: "buy", shares: 50},
		{tradeType: "bonus_shares", shares: 20},
		{tradeType: "stock_split", shares: 2},
		{tradeType: "sell", shares: 40},
		{tradeType: "transfer_in", shares: 10},
		{tradeType: "transfer_out", shares: 5},
		{tradeType: "dividend_cash", shares: 999}, // 现金分红不影响份额
	}
	if got := deriveIAPositionShares(100, flows); got != 305 {
		t.Fatalf("got %v want 305", got)
	}
	if got := deriveIAPositionShares(100, []iaShareFlow{{tradeType: "sell", shares: 100}}); got != 0 {
		t.Fatalf("closed position should be 0, got %v", got)
	}
	if got := deriveIAPositionShares(0, []iaShareFlow{{tradeType: "rights_issue", shares: 10}, {tradeType: "dividend_reinvest", shares: 5}}); got != 15 {
		t.Fatalf("got %v want 15", got)
	}
}
