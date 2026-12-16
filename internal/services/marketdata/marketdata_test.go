package marketdata

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRegistryPriorityEnabledAndHealth(t *testing.T) {
	reg := NewRegistry()
	reg.Register(ProviderSpec{Name: "slow", Kind: KindFX, Priority: 20, Enabled: true, FailureThreshold: 2, Cooldown: time.Second})
	reg.Register(ProviderSpec{Name: "primary", Kind: KindFX, Priority: 10, Enabled: true, FailureThreshold: 2, Cooldown: time.Second})
	reg.Register(ProviderSpec{Name: "disabled", Kind: KindFX, Priority: 1, Enabled: false})
	require.Equal(t, []string{"primary", "slow"}, reg.Ordered(KindFX))

	require.True(t, reg.SetEnabled(KindFX, "disabled", true))
	require.Equal(t, []string{"disabled", "primary", "slow"}, reg.Ordered(KindFX))
	require.True(t, reg.SetPriority(KindFX, "slow", 5))
	require.Equal(t, []string{"disabled", "slow", "primary"}, reg.Ordered(KindFX))

	health := reg.List(KindFX)
	require.Len(t, health, 3)
	foundSlow := false
	for _, item := range health {
		if item.Name == "slow" {
			foundSlow = true
			require.Equal(t, 5, item.Priority)
			require.Equal(t, "closed", item.CircuitState)
		}
	}
	require.True(t, foundSlow)
	require.True(t, reg.SetEnabled(KindFX, "unknown", true) == false)
}

func TestRegistryCircuitBreakerAndRecovery(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.Local)
	reg := NewRegistry()
	reg.now = func() time.Time { return now }
	reg.Register(ProviderSpec{Name: "p1", Kind: KindFX, Priority: 10, Enabled: true, FailureThreshold: 2, Cooldown: 30 * time.Second})

	boom := errors.New("boom")
	require.ErrorIs(t, reg.Execute(context.Background(), KindFX, "p1", func(context.Context) error { return boom }), boom)
	require.ErrorIs(t, reg.Execute(context.Background(), KindFX, "p1", func(context.Context) error { return boom }), boom)
	// 达到阈值进入 open，冷却期内直接拒绝调用
	called := false
	err := reg.Execute(context.Background(), KindFX, "p1", func(context.Context) error { called = true; return nil })
	require.True(t, errors.Is(err, ErrCircuitOpen))
	require.False(t, called)
	health := reg.List(KindFX)
	require.Equal(t, "open", health[0].CircuitState)
	require.Equal(t, 2, health[0].ConsecutiveFailures)
	require.Equal(t, int64(2), health[0].Failures)
	require.NotNil(t, health[0].OpenUntil)

	// 冷却结束后进入 half_open，探测成功恢复 closed
	now = now.Add(31 * time.Second)
	require.Equal(t, "half_open", reg.List(KindFX)[0].CircuitState)
	require.NoError(t, reg.Execute(context.Background(), KindFX, "p1", func(context.Context) error { called = true; return nil }))
	require.True(t, called)
	health = reg.List(KindFX)
	require.Equal(t, "closed", health[0].CircuitState)
	require.Equal(t, 0, health[0].ConsecutiveFailures)
	require.Equal(t, int64(1), health[0].Successes)
	require.Nil(t, health[0].OpenUntil)
}

func TestRegistryDisabledProviderExecute(t *testing.T) {
	reg := NewRegistry()
	reg.Register(ProviderSpec{Name: "off", Kind: KindQuote, Enabled: false})
	require.Empty(t, reg.Ordered(KindQuote))
	err := reg.Execute(context.Background(), KindQuote, "off", func(context.Context) error { t.Fatal("should not execute"); return nil })
	require.True(t, errors.Is(err, ErrProviderDisabled))
	require.Equal(t, "disabled", reg.List(KindQuote)[0].CircuitState)
}

func TestNormalizeCurrencyMinorUnits(t *testing.T) {
	unit, err := NormalizeCurrency("GBp")
	require.NoError(t, err)
	require.Equal(t, "GBP", unit.Code)
	require.Equal(t, 0.01, unit.Factor)

	unit, err = NormalizeCurrency("GBX")
	require.NoError(t, err)
	require.Equal(t, "GBP", unit.Code)
	require.Equal(t, 0.01, unit.Factor)

	unit, err = NormalizeCurrency("gbp")
	require.NoError(t, err)
	require.Equal(t, "GBP", unit.Code)
	require.Equal(t, 1.0, unit.Factor)

	_, err = NormalizeCurrency("")
	require.ErrorIs(t, err, ErrInvalidCurrency)
	_, err = NormalizeCurrency("U$D")
	require.ErrorIs(t, err, ErrInvalidCurrency)
}

func TestFXResolverDirectReverseAndCross(t *testing.T) {
	loader := func(ctx context.Context, asOf string) ([]RateRecord, error) {
		return []RateRecord{
			{Base: "USD", Quote: "CNY", Rate: 7.1, RateDate: "2026-12-15", Source: "auto:test"},
			{Base: "EUR", Quote: "CNY", Rate: 7.8, RateDate: "2026-12-15", Source: "auto:test"},
		}, nil
	}
	resolver := NewFXResolver(loader)
	resolver.now = func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local) }

	// direct USD->CNY
	got, err := resolver.Resolve(context.Background(), "USD", "CNY", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 7.1, got.Rate, 1e-9)
	require.Equal(t, "direct", got.Derivation)
	require.Equal(t, []string{"USD", "CNY"}, got.Path)
	require.False(t, got.Stale)
	require.Equal(t, 1, got.AgeDays)

	// reverse CNY->USD
	got, err = resolver.Resolve(context.Background(), "CNY", "USD", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 1.0/7.1, got.Rate, 1e-9)
	require.Equal(t, "reverse", got.Derivation)

	// transitive USD->EUR via CNY
	got, err = resolver.Resolve(context.Background(), "USD", "EUR", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 7.1/7.8, got.Rate, 1e-9)
	require.Equal(t, "transitive", got.Derivation)
	require.Equal(t, []string{"USD", "CNY", "EUR"}, got.Path)
	require.False(t, got.Stale)
}

func TestFXResolverStaleAndMissing(t *testing.T) {
	resolver := NewFXResolver(func(ctx context.Context, asOf string) ([]RateRecord, error) {
		return []RateRecord{{Base: "USD", Quote: "CNY", Rate: 7.1, RateDate: "2026-12-01", Source: "manual"}}, nil
	})
	resolver.now = func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local) }
	got, err := resolver.Resolve(context.Background(), "USD", "CNY", "2026-12-16", 7)
	require.NoError(t, err)
	require.True(t, got.Stale)
	require.Equal(t, 15, got.AgeDays)
	require.NotEmpty(t, got.Warnings)

	_, err = resolver.Resolve(context.Background(), "USD", "JPY", "2026-12-16", 7)
	require.ErrorIs(t, err, ErrRateNotFound)
	_, err = resolver.Resolve(context.Background(), "USD", "CNY", "bad-date", 7)
	require.ErrorIs(t, err, ErrInvalidDate)
}

func TestFXResolverMinorUnitConversion(t *testing.T) {
	loader := func(ctx context.Context, asOf string) ([]RateRecord, error) {
		// 历史数据以 GBX 便士存储：1 GBX = 0.071 CNY
		return []RateRecord{
			{Base: "GBX", Quote: "CNY", Rate: 0.071, RateDate: "2026-12-15", Source: "auto:test"},
			{Base: "USD", Quote: "CNY", Rate: 7.1, RateDate: "2026-12-15", Source: "auto:test"},
		}, nil
	}
	resolver := NewFXResolver(loader)
	resolver.now = func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local) }
	got, err := resolver.Resolve(context.Background(), "GBX", "CNY", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 0.071, got.Rate, 1e-9)
	require.NotEmpty(t, got.Warnings)

	// 1 GBP = 100 GBX
	got, err = resolver.Resolve(context.Background(), "GBX", "GBP", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 0.01, got.Rate, 1e-9)
	require.Equal(t, "identity", got.Derivation)

	// 1 GBP = 100 GBX = 7.1 CNY；1 USD = 7.1 CNY => 1 GBP = 1 USD
	got, err = resolver.Resolve(context.Background(), "GBP", "USD", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 1.0, got.Rate, 1e-9)

	// GBX -> USD: 0.01 GBP -> USD => 0.071/7.1 = 0.01 USD
	got, err = resolver.Resolve(context.Background(), "GBX", "USD", "2026-12-16", 7)
	require.NoError(t, err)
	require.InDelta(t, 0.01, got.Rate, 1e-9)
}
