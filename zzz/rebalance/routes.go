package rebalance

import (
	"github.com/Allinost/go-backend-core/internal/middleware"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// RegisterRoutes 挂载资产再平衡子路由（由资产模块 /zzz-asset 宿主统一注册）。
func RegisterRoutes(r *gin.RouterGroup, h *Handler, rbac *svcAuth.RBACService) {
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(rbac, resource, action)
	}
	r.GET("/profiles", need("rebalance", "read"), h.ListProfiles)
	r.POST("/profiles", need("rebalance", "create"), h.CreateProfile)
	r.GET("/profiles/:id", need("rebalance", "read"), h.GetProfile)
	r.PUT("/profiles/:id", need("rebalance", "update"), h.UpdateProfile)
	r.DELETE("/profiles/:id", need("rebalance", "delete"), h.DeleteProfile)
	r.GET("/profiles/:id/targets", need("rebalance", "read"), h.ListTargets)
	r.PUT("/profiles/:id/targets", need("rebalance", "update"), h.ReplaceTargets)
	r.GET("/profiles/:id/worksheet", need("rebalance", "read"), h.Worksheet)
	r.GET("/profiles/:id/worksheet.csv", need("rebalance", "read"), h.ExportWorksheetCSV)
	r.GET("/profiles/:id/drafts", need("rebalance", "read"), h.ListDrafts)
	r.POST("/profiles/:id/drafts", need("rebalance", "update"), h.CreateDraft)
	r.GET("/drafts/:id", need("rebalance", "read"), h.GetDraft)
	r.DELETE("/drafts/:id", need("rebalance", "update"), h.DeleteDraft)
}
