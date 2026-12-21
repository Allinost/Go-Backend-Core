package food

import (
	"errors"
	"testing"
)

func TestApplyStoredValueTxn(t *testing.T) {
	cases := []struct {
		name      string
		balance   float64
		principal float64
		bonus     float64
		txnType   string
		amount    float64
		wantBal   float64
		wantPrin  float64
		wantBonus float64
		wantErr   bool
	}{
		{"recharge", 100, 100, 0, StoredTxnRecharge, 50, 150, 150, 0, false},
		{"bonus", 100, 100, 10, StoredTxnBonus, 20, 120, 100, 30, false},
		{"consume", 100, 100, 0, StoredTxnConsume, 30, 70, 100, 0, false},
		{"consume insufficient", 10, 10, 0, StoredTxnConsume, 20, 0, 0, 0, true},
		{"refund", 100, 100, 0, StoredTxnRefund, 20, 120, 100, 0, false},
		{"withdraw", 100, 100, 0, StoredTxnWithdraw, 40, 60, 100, 0, false},
		{"withdraw insufficient", 10, 10, 0, StoredTxnWithdraw, 20, 0, 0, 0, true},
		{"adjust positive", 100, 100, 0, StoredTxnAdjust, 5, 105, 100, 0, false},
		{"adjust negative", 100, 100, 0, StoredTxnAdjust, -5, 95, 100, 0, false},
		{"adjust below zero", 1, 1, 0, StoredTxnAdjust, -2, 0, 0, 0, true},
		{"recharge zero", 100, 100, 0, StoredTxnRecharge, 0, 0, 0, 0, true},
		{"bonus zero", 100, 100, 0, StoredTxnBonus, 0, 0, 0, 0, true},
		{"unknown", 100, 100, 0, "unknown", 10, 0, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bal, prin, bonus, err := applyStoredValueTxn(tc.balance, tc.principal, tc.bonus, tc.txnType, tc.amount)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got balance=%v principal=%v bonus=%v", bal, prin, bonus)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if bal != tc.wantBal || prin != tc.wantPrin || bonus != tc.wantBonus {
				t.Fatalf("got balance=%v principal=%v bonus=%v, want %v/%v/%v", bal, prin, bonus, tc.wantBal, tc.wantPrin, tc.wantBonus)
			}
		})
	}
}

func TestNormalizeStoredValueStatus(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"active", StoredValueStatusActive},
		{" ACTIVE ", StoredValueStatusActive},
		{"inactive", StoredValueStatusInactive},
	} {
		got, err := normalizeStoredValueStatus(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("normalizeStoredValueStatus(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "disabled", "frozen"} {
		if _, err := normalizeStoredValueStatus(bad); err == nil {
			t.Fatalf("expected error for status %q", bad)
		} else {
			var fe *FoodError
			if !errors.As(err, &fe) || fe.Code != ErrParam {
				t.Fatalf("expected ErrParam for status %q, got %v", bad, err)
			}
		}
	}
}
