package asset

import "testing"

func TestNormalizeMoney(t *testing.T) {
	cases := map[string]string{
		"0":          "0.0000",
		"1":          "1.0000",
		"-1.5":       "-1.5000",
		"0.00005":    "0.0001",
		"-0.00005":   "-0.0001",
		"123.45678":  "123.4568",
		"1000000.99": "1000000.9900",
	}
	for in, want := range cases {
		r, err := parseMoney(in)
		if err != nil {
			t.Fatalf("parseMoney(%q): %v", in, err)
		}
		if got := normalizeMoney(r); got != want {
			t.Fatalf("normalizeMoney(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseMoneyRejectsInvalid(t *testing.T) {
	if _, err := parseMoney(""); err == nil {
		t.Fatal("empty amount should fail")
	}
	if _, err := parseMoney("abc"); err == nil {
		t.Fatal("abc should fail")
	}
}

func TestValidatePostingsSameCurrency(t *testing.T) {
	ok := []Posting{
		{Amount: "-100.0000", Currency: "CNY", AmountCNY: "-100.0000"},
		{Amount: "100.0000", Currency: "CNY", AmountCNY: "100.0000"},
	}
	if err := validatePostings(ok); err != nil {
		t.Fatalf("balanced postings rejected: %v", err)
	}
	bad := []Posting{
		{Amount: "-100.0000", Currency: "CNY", AmountCNY: "-100.0000"},
		{Amount: "99.0000", Currency: "CNY", AmountCNY: "99.0000"},
	}
	if err := validatePostings(bad); err == nil {
		t.Fatal("unbalanced same-currency postings accepted")
	}
}

func TestValidatePostingsCrossCurrency(t *testing.T) {
	ok := []Posting{
		{Amount: "-100.0000", Currency: "USD", AmountCNY: "-720.0000"},
		{Amount: "720.0000", Currency: "CNY", AmountCNY: "720.0000"},
	}
	if err := validatePostings(ok); err != nil {
		t.Fatalf("balanced cross-currency postings rejected: %v", err)
	}
	bad := []Posting{
		{Amount: "-100.0000", Currency: "USD", AmountCNY: "-700.0000"},
		{Amount: "720.0000", Currency: "CNY", AmountCNY: "720.0000"},
	}
	if err := validatePostings(bad); err == nil {
		t.Fatal("unbalanced cross-currency postings accepted")
	}
}

func TestBuildOverviewSkipsSystemAccounts(t *testing.T) {
	result := buildOverview([]Account{
		{AccountType: AccountBankCard, Currency: "CNY", Balance: 1000, IncludeInAssets: true, LiquidityClass: LiquidityLiquid},
		{AccountType: AccountExpense, Currency: "CNY", Balance: 500, IncludeInAssets: true, LiquidityClass: LiquidityFixed},
		{AccountType: AccountRevenue, Currency: "CNY", Balance: -500, IncludeInAssets: true, LiquidityClass: LiquidityFixed},
	}, nil, map[string]float64{"CNY": 1})
	if result.TotalAssets != 1000 || result.NetWorth != 1000 {
		t.Fatalf("system accounts leaked into overview: %+v", result)
	}
}

func TestMoneyNeg(t *testing.T) {
	if got := moneyNeg("12.3"); got != "-12.3000" {
		t.Fatalf("moneyNeg = %q", got)
	}
	if got := moneyNeg("-12.3"); got != "12.3000" {
		t.Fatalf("moneyNeg = %q", got)
	}
}
