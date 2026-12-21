package financehealth

import "testing"

func TestStoredValueExpiryMessage(t *testing.T) {
	cases := []struct {
		days int
		want string
	}{
		{-3, "已过期 3 天"},
		{0, "今天到期"},
		{5, "5 天后到期"},
	}
	for _, tc := range cases {
		if got := storedValueExpiryMessage(tc.days); got != tc.want {
			t.Fatalf("days=%d: got %q want %q", tc.days, got, tc.want)
		}
	}
}
