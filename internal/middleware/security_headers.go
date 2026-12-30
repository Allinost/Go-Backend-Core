package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// DefaultCSP 适用于纯 API/JSON/CSV/文件下载响应；HTML 页面（Swagger、远程浏览器）跳过。
	DefaultCSP  = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'"
	DefaultHSTS = "max-age=31536000; includeSubDomains"
)

// SecurityHeaders 补充通用安全响应头，作为无反代直连时的兜底。
// 若 Nginx/OpenResty 也统一添加，请使用相同取值或隐藏后端同名头以避免重复。
// HSTS 仅在 TLS 直连或可信代理传入 X-Forwarded-Proto=https 时发送。
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		setHeaderIfEmpty(h, "X-Content-Type-Options", "nosniff")
		setHeaderIfEmpty(h, "X-Frame-Options", "DENY")
		setHeaderIfEmpty(h, "Referrer-Policy", "no-referrer")
		if isHTTPSRequest(c.Request) {
			setHeaderIfEmpty(h, "Strict-Transport-Security", DefaultHSTS)
		}
		if !skipCSPPath(c.Request.URL.Path) {
			setHeaderIfEmpty(h, "Content-Security-Policy", DefaultCSP)
		}
		c.Next()
	}
}

func setHeaderIfEmpty(h http.Header, key, value string) {
	if len(h.Values(key)) == 0 {
		h.Set(key, value)
	}
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if idx := strings.IndexByte(proto, ','); idx >= 0 {
		proto = strings.TrimSpace(proto[:idx])
	}
	return strings.EqualFold(proto, "https")
}

func skipCSPPath(path string) bool {
	if path == "/swagger" || strings.HasPrefix(path, "/swagger/") {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/login3rd/remote/session") {
		return true
	}
	return false
}
