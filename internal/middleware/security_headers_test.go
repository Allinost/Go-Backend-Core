package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func newSecurityHeadersRouter() *gin.Engine {
	r := gin.New()
	r.Use(SecurityHeaders())
	r.GET("/api/v1/demo", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	r.GET("/swagger/index.html", func(c *gin.Context) { c.String(http.StatusOK, "swagger") })
	r.GET("/api/v1/login3rd/remote/session/abc", func(c *gin.Context) { c.String(http.StatusOK, "<html></html>") })
	return r
}

func TestSecurityHeaders_HTTP(t *testing.T) {
	r := newSecurityHeadersRouter()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", w.Header().Get("Referrer-Policy"))
	assert.Equal(t, DefaultCSP, w.Header().Get("Content-Security-Policy"))
	assert.Empty(t, w.Header().Get("Strict-Transport-Security"), "HTTP 直连不应发送 HSTS")
}

func TestSecurityHeaders_HSTSWithTLSOrForwardedProto(t *testing.T) {
	r := newSecurityHeadersRouter()

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	r.ServeHTTP(w, req)
	assert.Equal(t, DefaultHSTS, w.Header().Get("Strict-Transport-Security"))

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	req.TLS = &tls.ConnectionState{}
	r.ServeHTTP(w, req)
	assert.Equal(t, DefaultHSTS, w.Header().Get("Strict-Transport-Security"))

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	req.Header.Set("X-Forwarded-Proto", "http")
	r.ServeHTTP(w, req)
	assert.Empty(t, w.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeaders_SkipsCSPForSwaggerAndRemoteHTML(t *testing.T) {
	r := newSecurityHeadersRouter()

	for _, path := range []string{"/swagger/index.html", "/api/v1/login3rd/remote/session/abc"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		r.ServeHTTP(w, req)

		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"), path)
		assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"), path)
		assert.Equal(t, "no-referrer", w.Header().Get("Referrer-Policy"), path)
		assert.Empty(t, w.Header().Get("Content-Security-Policy"), path)
	}
}

func TestSecurityHeaders_DoesNotDuplicateExistingHeader(t *testing.T) {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Header("X-Frame-Options", "SAMEORIGIN")
		c.Next()
	})
	r.Use(SecurityHeaders())
	r.GET("/api/v1/demo", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil))
	assert.Equal(t, []string{"SAMEORIGIN"}, w.Header().Values("X-Frame-Options"))
}
