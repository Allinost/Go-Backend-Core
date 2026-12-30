package health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	appErrors "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/Allinost/go-backend-core/internal/services/monitor"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func newTestModuleWithConfig(t *testing.T, cfg *config.Config) (*Module, *gin.Engine) {
	m := &Module{}
	err := m.Init(cfg)
	assert.NoError(t, err)

	r := gin.New()
	m.RegisterRoutes(r.Group("/api/v1/health"))
	return m, r
}

func newTestModule(t *testing.T) (*Module, *gin.Engine) {
	return newTestModuleWithConfig(t, &config.Config{
		Server: config.ServerConfig{
			Name:    "test",
			Version: "v0.0.0",
			Port:    29090,
			Mode:    "test",
		},
	})
}

func newTestModuleDebug(t *testing.T) (*Module, *gin.Engine) {
	return newTestModuleWithConfig(t, &config.Config{
		Server: config.ServerConfig{
			Name:    "test",
			Version: "v0.0.0",
			Port:    29090,
			Mode:    "test",
		},
		Health: config.HealthConfig{ExposeDebug: true},
	})
}

func TestModule_Ping(t *testing.T) {
	_, r := newTestModule(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/ping", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)
}

func TestModule_Health(t *testing.T) {
	err := database.InitAll(&config.Config{})
	assert.NoError(t, err)
	t.Cleanup(database.CloseAll)

	_, r := newTestModule(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/health", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "ok", data["status"])
	assert.Equal(t, "v0.0.0", data["version"])
}

func TestModule_HealthDegradedReturns503(t *testing.T) {
	m, r := newTestModule(t)
	m.checker.Register("test:down", func(ctx context.Context) monitor.CheckResult {
		return monitor.CheckResult{Status: monitor.StatusDown, Error: "down"}
	})

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/health", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	var resp response.Response
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, appErrors.CodeSystemErr, resp.Code)
	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "degraded", data["status"])
	assert.Contains(t, data["checks"].(map[string]interface{}), "test:down")

	w = httptest.NewRecorder()
	req, _ = http.NewRequest("GET", "/api/v1/health/ping", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestModule_Metrics(t *testing.T) {
	_, r := newTestModuleDebug(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/metrics", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), "go_backend_core_health_goroutines")
}

func TestModule_Echo(t *testing.T) {
	_, r := newTestModule(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/echo?foo=bar", nil)
	req.Header.Set("X-Custom", "test-value")
	req.Header.Set("Authorization", "Bearer top-secret-token")
	req.Header.Set("Cookie", "session=secret-cookie")
	req.Header.Set("X-API-Key", "secret-api-key")
	req.Header.Set("X-Refresh-Token", "secret-refresh-token")
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "GET", data["method"])
	assert.Equal(t, "/api/v1/health/echo", data["path"])
	assert.Equal(t, "foo=bar", data["query"])
	headers := data["headers"].(map[string]interface{})
	assert.Equal(t, []interface{}{"test-value"}, headers["X-Custom"])
	for _, key := range []string{"Authorization", "Cookie", "X-Api-Key", "X-API-Key", "X-Refresh-Token"} {
		_, exists := headers[key]
		assert.False(t, exists, "敏感请求头不应回显: %s", key)
	}
	assert.NotContains(t, w.Body.String(), "top-secret-token")
	assert.NotContains(t, w.Body.String(), "secret-cookie")
	assert.NotContains(t, w.Body.String(), "secret-api-key")
	assert.NotContains(t, w.Body.String(), "secret-refresh-token")
}

func TestModule_Name(t *testing.T) {
	m := &Module{}
	assert.Equal(t, "health", m.Name())
}

func TestModule_Info(t *testing.T) {
	_, r := newTestModuleDebug(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/info", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data := resp.Data.(map[string]interface{})
	assert.Equal(t, "test", data["name"])
	assert.Equal(t, "v0.0.0", data["version"])
	assert.Equal(t, "test", data["mode"])
	assert.Contains(t, data, "uptime")
	assert.Contains(t, data, "start_time")
	assert.Contains(t, data, "go_version")
	assert.Contains(t, data, "goroutines")
	assert.Contains(t, data, "modules")
}

func TestModule_Modules(t *testing.T) {
	_, r := newTestModule(t)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "/api/v1/health/modules", nil)
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp response.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	assert.NoError(t, err)
	assert.Equal(t, 0, resp.Code)

	data := resp.Data.(map[string]interface{})
	assert.Contains(t, data, "count")
	assert.Contains(t, data, "modules")
}

func TestModule_DebugEndpointsDeniedByDefault(t *testing.T) {
	_, r := newTestModule(t)

	for _, path := range []string{"/api/v1/health/info", "/api/v1/health/metrics"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "203.0.113.10:12345"
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, path)
		assert.NotContains(t, w.Body.String(), "go_version")
		assert.NotContains(t, w.Body.String(), "go_backend_core_health_goroutines")
	}

	// 公开探活与模块列表保持兼容
	for _, path := range []string{"/api/v1/health/ping", "/api/v1/health/modules"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "203.0.113.10:12345"
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, path)
	}
}

func TestModule_DebugEndpointsAllowedLocalDirect(t *testing.T) {
	_, r := newTestModule(t)

	for _, path := range []string{"/api/v1/health/info", "/api/v1/health/metrics"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "127.0.0.1:12345"
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, path)
	}
}

func TestModule_DebugEndpointsDeniedWhenProxied(t *testing.T) {
	_, r := newTestModule(t)

	for _, header := range []string{"X-Forwarded-For", "X-Real-IP", "X-Forwarded-Proto", "Forwarded"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/health/info", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		req.Header.Set(header, "203.0.113.10")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, header)
	}
}

func TestModule_DebugEndpointsExposeDebugAllowsRemote(t *testing.T) {
	_, r := newTestModuleDebug(t)

	for _, path := range []string{"/api/v1/health/info", "/api/v1/health/metrics"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = "203.0.113.10:12345"
		req.Header.Set("X-Forwarded-For", "203.0.113.10")
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, path)
	}
}

func TestModule_Close(t *testing.T) {
	m := &Module{}
	assert.NoError(t, m.Close())
}
