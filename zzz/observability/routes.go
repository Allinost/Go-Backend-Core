package observability

import (
	"github.com/Allinost/go-backend-core/internal/middleware"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 挂载可观测性子路由（由运维模块 /ops 宿主统一注册）。
func RegisterRoutes(r *gin.RouterGroup, h *Handler, rbac *svcAuth.RBACService) {
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(rbac, resource, action)
	}
	r.GET("/status", need("observability", "read"), h.Status)
	r.GET("/alerts", need("observability", "read"), h.Alerts)
	r.POST("/alerts/scan", need("observability", "update"), h.ScanAlerts)
	r.GET("/metrics", need("observability", "read"), h.Metrics)
}
