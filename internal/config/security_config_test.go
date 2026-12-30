package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	old, had := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func writeSecurityConfig(t *testing.T, extra string) string {
	t.Helper()
	content := fmt.Sprintf(`
server:
  name: test
  port: 29090
  mode: test
%s
log:
  level: info
  format: json
  output: stdout
config:
  watch: false
`, extra)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoad_TrustedProxiesAndCORSFromFile(t *testing.T) {
	resetForTest()
	unsetEnvForTest(t, "APP_SERVER_TRUSTED_PROXIES")
	unsetEnvForTest(t, "APP_SERVER_CORS_ALLOWED_ORIGINS")
	unsetEnvForTest(t, "APP_HEALTH_EXPOSE_DEBUG")

	path := writeSecurityConfig(t, `  trusted_proxies:
    - 127.0.0.1/32
    - 172.18.0.1/32
  cors:
    allowed_origins:
      - https://app.example.com
    allowed_headers: Authorization, Content-Type
    max_age_seconds: 600
health:
  expose_debug: true
`)
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"127.0.0.1/32", "172.18.0.1/32"}, cfg.Server.TrustedProxies)
	assert.Equal(t, []string{"https://app.example.com"}, cfg.Server.CORS.AllowedOrigins)
	assert.Equal(t, "Authorization, Content-Type", cfg.Server.CORS.AllowedHeaders)
	assert.Equal(t, 600, cfg.Server.CORS.MaxAgeSeconds)
	assert.True(t, cfg.Health.ExposeDebug)
}

func TestLoad_SecurityEnvOverrides(t *testing.T) {
	resetForTest()
	path := writeSecurityConfig(t, `  trusted_proxies:
    - 127.0.0.1/32
`)
	t.Setenv("APP_SERVER_TRUSTED_PROXIES", " 10.0.0.1/32, ,172.18.0.1/32 ")
	t.Setenv("APP_SERVER_CORS_ALLOWED_ORIGINS", "https://a.example.com, https://b.example.com")
	t.Setenv("APP_HEALTH_EXPOSE_DEBUG", "true")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"10.0.0.1/32", "172.18.0.1/32"}, cfg.Server.TrustedProxies)
	assert.Equal(t, []string{"https://a.example.com", "https://b.example.com"}, cfg.Server.CORS.AllowedOrigins)
	assert.True(t, cfg.Health.ExposeDebug)
}

func TestLoad_EmptyTrustedProxiesEnvDisables(t *testing.T) {
	resetForTest()
	path := writeSecurityConfig(t, `  trusted_proxies:
    - 127.0.0.1/32
`)
	t.Setenv("APP_SERVER_TRUSTED_PROXIES", "")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Empty(t, cfg.Server.TrustedProxies)
}

func TestSplitCommaList(t *testing.T) {
	assert.Nil(t, SplitCommaList(""))
	assert.Equal(t, []string{"a", "b"}, SplitCommaList(" a , , b "))
}
