package goals

import (
	"github.com/Allinost/go-backend-core/internal/middleware"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 挂载理财目标子路由（由资产模块 /zzz-asset 宿主统一注册）。
func RegisterRoutes(r *gin.RouterGroup, h *Handler, rbac *svcAuth.RBACService) {
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(rbac, resource, action)
	}
	r.GET("", need("goals", "read"), h.ListGoals)
	r.POST("", need("goals", "create"), h.CreateGoal)
	r.GET("/:id", need("goals", "read"), h.GetGoal)
	r.PUT("/:id", need("goals", "update"), h.UpdateGoal)
	r.DELETE("/:id", need("goals", "delete"), h.DeleteGoal)
	r.GET("/:id/shares", need("goals", "read"), h.ListGoalShares)
	r.PUT("/:id/shares", need("goals", "update"), h.ReplaceGoalShares)
	r.GET("/:id/projection", need("goals", "read"), h.GetGoalProjection)
	r.GET("/:id/export.csv", need("goals", "read"), h.ExportGoalProjection)
}
