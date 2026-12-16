package asset

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFxProviderRegistryDefaultsAndUpdate(t *testing.T) {
	svc := NewService(nil)
	health := svc.FxProviderHealth()
	require.Len(t, health, 3)
	require.Equal(t, "open-er-api", health[0].Name)
	require.Equal(t, 10, health[0].Priority)
	require.Equal(t, "sina", health[1].Name)
	require.Equal(t, "frankfurter", health[2].Name)
	for _, item := range health {
		require.True(t, item.Enabled)
		require.Equal(t, "closed", item.CircuitState)
	}

	disabled := false
	priority := 5
	updated, ok := svc.UpdateFxProvider("sina", &disabled, &priority)
	require.True(t, ok)
	require.Len(t, updated, 3)
	for _, item := range updated {
		if item.Name == "sina" {
			require.False(t, item.Enabled)
			require.Equal(t, 5, item.Priority)
			require.Equal(t, "disabled", item.CircuitState)
		}
	}
	_, ok = svc.UpdateFxProvider("not-exist", &disabled, nil)
	require.False(t, ok)
}

func TestResolveFxRateMapsMissingRate(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.ResolveFxRate(context.Background(), "USD", "CNY", "2026-12-16", 7)
	var ae *AssetError
	require.True(t, errors.As(err, &ae))
	require.Equal(t, ErrMissingFxRate, ae.Code)

	rate, ok, err := svc.latestFxRateResolved(context.Background(), "CNY", time.Time{})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "1", rate)
}
