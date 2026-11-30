package food

import "testing"

func TestApplyStoredValueTxn(t *testing.T) {
	cases := []struct {
		name      string
		balance   float64
		principal float64
		txnType   string
		amount    float64
		wantBal   float64
		wantPrin  float64
		wantErr   bool
	}{
		{"recharge", 100, 100, StoredTxnRecharge, 50, 150, 150, false},
		{"consume", 100, 100, StoredTxnConsume, 30, 70, 100, false},
		{"consume insufficient", 10, 10, StoredTxnConsume, 20, 0, 0, true},
		{"refund", 100, 100, StoredTxnRefund, 20, 120, 100, false},
		{"withdraw", 100, 100, StoredTxnWithdraw, 40, 60, 100, false},
		{"withdraw insufficient", 10, 10, StoredTxnWithdraw, 20, 0, 0, true},
		{"adjust positive", 100, 100, StoredTxnAdjust, 5, 105, 100, false},
		{"adjust negative", 100, 100, StoredTxnAdjust, -5, 95, 100, false},
		{"adjust below zero", 1, 1, StoredTxnAdjust, -2, 0, 0, true},
		{"recharge zero", 100, 100, StoredTxnRecharge, 0, 0, 0, true},
		{"unknown", 100, 100, "unknown", 10, 0, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bal, prin, err := applyStoredValueTxn(tc.balance, tc.principal, tc.txnType, tc.amount)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got balance=%v principal=%v", bal, prin)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if bal != tc.wantBal || prin != tc.wantPrin {
				t.Fatalf("got balance=%v principal=%v, want %v/%v", bal, prin, tc.wantBal, tc.wantPrin)
			}
		})
	}
}
