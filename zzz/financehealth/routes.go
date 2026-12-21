package financehealth

import (
	"github.com/Allinost/go-backend-core/internal/middleware"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 挂载财务健康子路由（由资产模块 /zzz-asset 宿主统一注册）。
func RegisterRoutes(r *gin.RouterGroup, h *Handler, rbac *svcAuth.RBACService) {
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(rbac, resource, action)
	}
	r.GET("/findings", need("finance.health", "read"), h.ListFindings)
	r.POST("/run", need("finance.health", "update"), h.RunChecks)
	r.GET("/dismissals", need("finance.health", "read"), h.ListDismissals)
	r.POST("/findings/dismiss", need("finance.health", "update"), h.DismissFinding)
	r.POST("/findings/fix", need("finance.health", "update"), h.FixFinding)
}
