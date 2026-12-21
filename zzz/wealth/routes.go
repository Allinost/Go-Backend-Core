package wealth

import (
	"github.com/Allinost/go-backend-core/internal/middleware"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 挂载统一财富子路由（由资产模块 /zzz-asset 宿主统一注册）。
func RegisterRoutes(r *gin.RouterGroup, h *Handler, rbac *svcAuth.RBACService) {
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(rbac, resource, action)
	}
	r.GET("/overview", need("wealth", "read"), h.Overview)
}
