package asset

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/configcenter"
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
	updated, ok, err := svc.UpdateFxProvider(context.Background(), "sina", &disabled, &priority, "tester")
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, updated, 3)
	for _, item := range updated {
		if item.Name == "sina" {
			require.False(t, item.Enabled)
			require.Equal(t, 5, item.Priority)
			require.Equal(t, "disabled", item.CircuitState)
		}
	}
	_, ok, err = svc.UpdateFxProvider(context.Background(), "not-exist", &disabled, nil, "tester")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestFxProviderConfigPersistsViaConfigCenter(t *testing.T) {
	store := configcenter.NewMemoryStore()
	svc := NewService(nil)
	svc.SetFxProviderStore(store)

	disabled := false
	priority := 5
	updated, ok, err := svc.UpdateFxProvider(context.Background(), "sina", &disabled, &priority, "admin")
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, updated, 3)

	// 模拟进程重启：新 Service 从配置中心加载后保留启用状态与优先级
	restarted := NewService(nil)
	restarted.SetFxProviderStore(store)
	require.NoError(t, restarted.LoadFxProviderConfig(context.Background()))
	health := restarted.FxProviderHealth()
	require.Len(t, health, 3)
	for _, item := range health {
		switch item.Name {
		case "sina":
			require.False(t, item.Enabled)
			require.Equal(t, 5, item.Priority)
		case "open-er-api":
			require.True(t, item.Enabled)
			require.Equal(t, 10, item.Priority)
		}
	}
	history, err := store.History(context.Background(), fxProviderConfigKey, 5)
	require.NoError(t, err)
	require.NotEmpty(t, history)
	require.Equal(t, "admin", history[0].Operator)
}

type failingSaveStore struct {
	*configcenter.MemoryStore
}

func (f *failingSaveStore) Save(context.Context, map[string]json.RawMessage, string, string) error {
	return errors.New("save failed")
}

func TestFxProviderConfigSaveFailureRollsBack(t *testing.T) {
	svc := NewService(nil)
	svc.SetFxProviderStore(&failingSaveStore{MemoryStore: configcenter.NewMemoryStore()})

	disabled := false
	priority := 1
	updated, ok, err := svc.UpdateFxProvider(context.Background(), "sina", &disabled, &priority, "admin")
	require.Error(t, err)
	require.True(t, ok)
	for _, item := range updated {
		if item.Name == "sina" {
			require.True(t, item.Enabled)
			require.Equal(t, 20, item.Priority)
		}
	}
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
