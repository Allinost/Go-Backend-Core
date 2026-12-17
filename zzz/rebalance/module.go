package rebalance

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

type Module struct {
	repo   *Repository
	svc    *Service
	h      *Handler
	authMW gin.HandlerFunc
	rbac   *svcAuth.RBACService
}

func NewModule() *Module { return &Module{} }

func (m *Module) Name() string { return "zzz-rebalance" }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("rebalance: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("rebalance: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("rebalance: auth 模块类型异常")
	}
	m.authMW = am.AuthMiddleware()
	m.rbac = am.RBAC()
	m.h = NewHandler(m.svc, m.rbac)
	if err := SeedPermissions(m.rbac); err != nil {
		return err
	}
	type actionProvider interface {
		Actions() *action.Registry
	}
	if provider, ok := modules.Get("integration").(actionProvider); ok {
		if registry := provider.Actions(); registry != nil {
			if err := RegisterActions(registry, m.svc); err != nil {
				logger.Error().Err(err).Msg("rebalance: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("rebalance: 资产配置再平衡模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}
	r.GET("/profiles", need("rebalance", "read"), m.h.ListProfiles)
	r.POST("/profiles", need("rebalance", "create"), m.h.CreateProfile)
	r.GET("/profiles/:id", need("rebalance", "read"), m.h.GetProfile)
	r.PUT("/profiles/:id", need("rebalance", "update"), m.h.UpdateProfile)
	r.DELETE("/profiles/:id", need("rebalance", "delete"), m.h.DeleteProfile)
	r.GET("/profiles/:id/targets", need("rebalance", "read"), m.h.ListTargets)
	r.PUT("/profiles/:id/targets", need("rebalance", "update"), m.h.ReplaceTargets)
	r.GET("/profiles/:id/worksheet", need("rebalance", "read"), m.h.Worksheet)
	r.GET("/profiles/:id/worksheet.csv", need("rebalance", "read"), m.h.ExportWorksheetCSV)
	r.GET("/profiles/:id/drafts", need("rebalance", "read"), m.h.ListDrafts)
	r.POST("/profiles/:id/drafts", need("rebalance", "update"), m.h.CreateDraft)
	r.GET("/drafts/:id", need("rebalance", "read"), m.h.GetDraft)
	r.DELETE("/drafts/:id", need("rebalance", "update"), m.h.DeleteDraft)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
