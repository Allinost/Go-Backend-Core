package middleware

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

const defaultCORSMethods = "GET, POST, PUT, DELETE, OPTIONS, PATCH"

// CORSOptions 控制跨域响应。零值等价于兼容旧行为：允许任意来源与任意请求头。
type CORSOptions struct {
	AllowedOrigins []string // 空或包含 "*" 表示允许任意来源
	AllowedHeaders string   // 默认 "*"
	MaxAgeSeconds  int      // 默认 86400
}

// CORS 兼容旧调用：默认允许所有来源。
func CORS() gin.HandlerFunc {
	return CORSWithOptions(CORSOptions{})
}

// CORSWithOptions 按配置输出 CORS 头。
// 配置明确来源时回显匹配的 Origin 并追加 Vary: Origin；未匹配时不输出
// Access-Control-Allow-Origin，由浏览器按同源策略拦截。
func CORSWithOptions(opts CORSOptions) gin.HandlerFunc {
	origins := make([]string, 0, len(opts.AllowedOrigins))
	allowAll := len(opts.AllowedOrigins) == 0
	allowed := make(map[string]struct{}, len(opts.AllowedOrigins))
	for _, raw := range opts.AllowedOrigins {
		origin := strings.TrimSpace(raw)
		if origin == "" {
			continue
		}
		if origin == "*" {
			allowAll = true
			continue
		}
		origin = strings.TrimRight(origin, "/")
		key := strings.ToLower(origin)
		if _, exists := allowed[key]; !exists {
			allowed[key] = struct{}{}
			origins = append(origins, origin)
		}
	}
	if len(origins) == 0 {
		allowAll = true
	}

	allowedHeaders := strings.TrimSpace(opts.AllowedHeaders)
	if allowedHeaders == "" {
		allowedHeaders = "*"
	}
	maxAge := opts.MaxAgeSeconds
	if maxAge <= 0 {
		maxAge = 86400
	}
	maxAgeValue := strconv.Itoa(maxAge)

	return func(c *gin.Context) {
		h := c.Writer.Header()
		origin := strings.TrimSpace(c.GetHeader("Origin"))

		if allowAll {
			h.Set("Access-Control-Allow-Origin", "*")
		} else if origin != "" {
			if _, ok := allowed[strings.ToLower(strings.TrimRight(origin, "/"))]; ok {
				h.Set("Access-Control-Allow-Origin", origin)
			}
			addVaryOrigin(h)
		}

		h.Set("Access-Control-Allow-Methods", defaultCORSMethods)
		h.Set("Access-Control-Allow-Headers", allowedHeaders)
		h.Set("Access-Control-Max-Age", maxAgeValue)

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func addVaryOrigin(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, item := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(item), "Origin") {
				return
			}
		}
	}
	h.Add("Vary", "Origin")
}
