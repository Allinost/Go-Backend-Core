package quote

import (
	"context"
	"errors"
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/marketdata"
	"github.com/stretchr/testify/require"
)

type stubProvider struct {
	name   string
	fail   bool
	called int
	price  float64
}

func (s *stubProvider) Name() string                 { return s.name }
func (s *stubProvider) Support(asset AssetInfo) bool { return true }
func (s *stubProvider) Fetch(ctx context.Context, asset AssetInfo) (*Quote, error) {
	s.called++
	if s.fail {
		return nil, errors.New("boom")
	}
	return &Quote{Code: asset.Code, Price: s.price, Source: "official"}, nil
}

func TestRegistryProviderPriorityFallbackAndHealth(t *testing.T) {
	r := NewRegistry(nil)
	health := r.ProviderHealth()
	require.Len(t, health, 3)
	require.Equal(t, "eastmoney", health[0].Name)
	require.Equal(t, 10, health[0].Priority)

	// 禁用东财后，自定义备用 provider 优先级最高可被优先调用
	require.True(t, r.SetProviderEnabled("eastmoney", false))
	primary := &stubProvider{name: "custom-primary", fail: true, price: 1}
	backup := &stubProvider{name: "custom-backup", price: 12}
	r.RegisterProvider(primary, 1, true)
	r.RegisterProvider(backup, 2, true)
	q, err := r.Fetch(context.Background(), AssetInfo{Code: "600519", Market: "CN-SH", AssetType: "stock"})
	require.NoError(t, err)
	require.Equal(t, 12.0, q.Price)
	require.Equal(t, 1, primary.called)
	require.Equal(t, 1, backup.called)

	// 健康状态包含失败统计
	byName := map[string]marketdata.ProviderHealth{}
	for _, item := range r.ProviderHealth() {
		byName[item.Name] = item
	}
	require.False(t, byName["eastmoney"].Enabled)
	require.Equal(t, int64(1), byName["custom-primary"].Failures)
	require.Equal(t, "closed", byName["custom-primary"].CircuitState)
	require.Equal(t, int64(1), byName["custom-backup"].Successes)
}

func TestRegistryTencentFallbackUnaffectedWhenEastmoneyFails(t *testing.T) {
	r := NewRegistry(nil)
	eastmoney := &stubProvider{name: "eastmoney", fail: true}
	tencent := &stubProvider{name: "tencent", price: 18.8}
	r.RegisterProvider(eastmoney, 10, true)
	r.RegisterProvider(tencent, 20, true)

	q, err := r.Fetch(context.Background(), AssetInfo{Code: "000001", Market: "CN-SZ", AssetType: "stock"})
	require.NoError(t, err)
	require.Equal(t, 18.8, q.Price)
	require.Equal(t, 1, eastmoney.called)
	require.Equal(t, 1, tencent.called)

	byName := map[string]marketdata.ProviderHealth{}
	for _, item := range r.ProviderHealth() {
		byName[item.Name] = item
	}
	require.Equal(t, int64(1), byName["eastmoney"].Failures)
	require.Equal(t, int64(1), byName["tencent"].Successes)
	require.Equal(t, int64(0), byName["tencent"].Failures)
}
