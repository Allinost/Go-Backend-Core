package middleware

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
)

// NormalizeTrustedProxies 去除空白项与重复项，保持配置顺序。
// 返回 nil 表示不信任任何代理（忽略 X-Forwarded-For / X-Real-IP）。
func NormalizeTrustedProxies(proxies []string) []string {
	if len(proxies) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(proxies))
	out := make([]string, 0, len(proxies))
	for _, raw := range proxies {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ApplyTrustedProxies 将可信代理列表应用到 Gin Engine。
// 列表为空时显式调用 SetTrustedProxies(nil)，确保不信任客户端伪造的转发头；
// 配置非法时回退为不信任任何代理并返回错误，避免半配置状态继续启动。
func ApplyTrustedProxies(engine *gin.Engine, proxies []string) error {
	if engine == nil {
		return errors.New("gin engine 不能为空")
	}
	normalized := NormalizeTrustedProxies(proxies)
	if len(normalized) == 0 {
		return engine.SetTrustedProxies(nil)
	}
	if err := engine.SetTrustedProxies(normalized); err != nil {
		_ = engine.SetTrustedProxies(nil)
		return err
	}
	return nil
}
