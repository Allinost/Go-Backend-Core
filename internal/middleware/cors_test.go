package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestCORS_SetsHeaders(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/test", nil)

	CORS()(c)

	assert.Equal(t, "*", c.Writer.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "GET, POST, PUT, DELETE, OPTIONS, PATCH", c.Writer.Header().Get("Access-Control-Allow-Methods"))
	assert.NotEmpty(t, c.Writer.Header().Get("Access-Control-Allow-Headers"))
}

func TestCORS_OptionsRequest(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("OPTIONS", "/test", nil)

	CORS()(c)

	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.True(t, c.IsAborted())
}

func TestCORS_DefaultWildcardCompatibility(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/test", nil)
	c.Request.Header.Set("Origin", "https://app.example.com")

	CORSWithOptions(CORSOptions{})(c)

	assert.Equal(t, "*", c.Writer.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "86400", c.Writer.Header().Get("Access-Control-Max-Age"))
}

func TestCORS_ExplicitAllowedOrigins(t *testing.T) {
	opts := CORSOptions{
		AllowedOrigins: []string{"https://app.example.com/", "https://admin.example.com"},
		AllowedHeaders: "Authorization, Content-Type",
		MaxAgeSeconds:  600,
	}

	// 匹配来源：回显 Origin 并带 Vary
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/test", nil)
	c.Request.Header.Set("Origin", "https://app.example.com")
	CORSWithOptions(opts)(c)
	assert.Equal(t, "https://app.example.com", c.Writer.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, c.Writer.Header().Values("Vary"), "Origin")
	assert.Equal(t, "Authorization, Content-Type", c.Writer.Header().Get("Access-Control-Allow-Headers"))
	assert.Equal(t, "600", c.Writer.Header().Get("Access-Control-Max-Age"))

	// 未匹配来源：不输出 Allow-Origin
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/test", nil)
	c.Request.Header.Set("Origin", "https://evil.example.com")
	CORSWithOptions(opts)(c)
	assert.Empty(t, c.Writer.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, c.Writer.Header().Values("Vary"), "Origin")
}

func TestCORS_ExplicitOriginsNoOriginHeader(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request, _ = http.NewRequest("GET", "/test", nil)
	CORSWithOptions(CORSOptions{AllowedOrigins: []string{"https://app.example.com"}})(c)
	assert.Empty(t, c.Writer.Header().Get("Access-Control-Allow-Origin"))
}
