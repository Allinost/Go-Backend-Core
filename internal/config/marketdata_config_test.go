package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIAScreenConfigDefaults(t *testing.T) {
	var cfg IAScreenConfig
	got := cfg.WithDefaults()
	require.True(t, got.EastmoneyEnabledValue(), "未配置时默认启用 Eastmoney 快照")
	require.Equal(t, []string{"eastmoney"}, got.Providers)
	require.Equal(t, "data/ia_screen_snapshot.json", got.CacheFile)
	require.Equal(t, 10*time.Minute, got.TTL)
	require.Equal(t, 72*time.Hour, got.StaleTTL)
	require.Equal(t, time.Minute, got.FailureCooldown)
	require.Equal(t, 2, got.WarmPages)

	disabled := false
	got = IAScreenConfig{EastmoneyEnabled: &disabled}.WithDefaults()
	require.False(t, got.EastmoneyEnabledValue())
}
