package financehealth

import (
	"context"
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

func (m *Module) Name() string { return "financehealth" }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("financehealth: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	if assetMod := modules.Get("zzz-asset"); assetMod != nil {
		if refresher, ok := assetMod.(interface {
			RefreshFxRates(ctx context.Context, currencies []string) error
		}); ok {
			m.svc.SetFxRefresher(refresher)
		}
	}
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("financehealth: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("financehealth: auth 模块类型异常")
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
				logger.Error().Err(err).Msg("financehealth: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("financehealth: 财务健康中心模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

// GetService 暴露财务健康 Service，供可观测性模块汇总状态与告警。
func (m *Module) GetService() *Service { return m.svc }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}
	r.GET("/findings", need("finance.health", "read"), m.h.ListFindings)
	r.POST("/run", need("finance.health", "update"), m.h.RunChecks)
	r.GET("/dismissals", need("finance.health", "read"), m.h.ListDismissals)
	r.POST("/findings/dismiss", need("finance.health", "update"), m.h.DismissFinding)
	r.POST("/findings/fix", need("finance.health", "update"), m.h.FixFinding)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
