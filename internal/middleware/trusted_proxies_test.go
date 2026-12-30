package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newClientIPRouter(t *testing.T, proxies []string) *gin.Engine {
	t.Helper()
	r := gin.New()
	require.NoError(t, ApplyTrustedProxies(r, proxies))
	r.GET("/ip", func(c *gin.Context) {
		c.String(http.StatusOK, c.ClientIP())
	})
	return r
}

func requestClientIP(r *gin.Engine, remoteAddr string, headers map[string]string) string {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = remoteAddr
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(w, req)
	return w.Body.String()
}

func TestNormalizeTrustedProxies(t *testing.T) {
	assert.Nil(t, NormalizeTrustedProxies(nil))
	assert.Nil(t, NormalizeTrustedProxies([]string{"", "  "}))
	assert.Equal(t,
		[]string{"127.0.0.1/32", "172.18.0.1/32"},
		NormalizeTrustedProxies([]string{" 127.0.0.1/32 ", "", "172.18.0.1/32", "127.0.0.1/32"}),
	)
}

func TestApplyTrustedProxies_EmptyIgnoresForwardedHeaders(t *testing.T) {
	r := newClientIPRouter(t, nil)

	got := requestClientIP(r, "203.0.113.10:12345", map[string]string{
		"X-Forwarded-For": "1.2.3.4",
		"X-Real-IP":       "5.6.7.8",
	})
	assert.Equal(t, "203.0.113.10", got, "未配置可信代理时伪造 XFF/X-Real-IP 不应生效")
}

func TestApplyTrustedProxies_TrustedProxyUsesForwardedFor(t *testing.T) {
	r := newClientIPRouter(t, []string{"172.18.0.1/32", "172.18.0.1/32"})

	got := requestClientIP(r, "172.18.0.1:54321", map[string]string{
		"X-Forwarded-For": "203.0.113.10",
	})
	assert.Equal(t, "203.0.113.10", got)

	// 非可信来源即使带 XFF 也不生效
	got = requestClientIP(r, "198.51.100.7:54321", map[string]string{
		"X-Forwarded-For": "203.0.113.10",
	})
	assert.Equal(t, "198.51.100.7", got)
}

func TestApplyTrustedProxies_InvalidFailsClosed(t *testing.T) {
	r := gin.New()
	r.GET("/ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	err := ApplyTrustedProxies(r, []string{"not-an-ip"})
	require.Error(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "203.0.113.10:12345"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	r.ServeHTTP(w, req)
	assert.Equal(t, "203.0.113.10", w.Body.String(), "非法配置回退后不应信任转发头")
}

func TestApplyTrustedProxies_NilEngine(t *testing.T) {
	assert.Error(t, ApplyTrustedProxies(nil, nil))
}
