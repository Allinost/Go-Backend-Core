package goals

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

func (m *Module) Name() string { return "zzz-goals" }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("goals: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("goals: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("goals: auth 模块类型异常")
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
				logger.Error().Err(err).Msg("goals: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("goals: 理财目标模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}
	r.GET("", need("goals", "read"), m.h.ListGoals)
	r.POST("", need("goals", "create"), m.h.CreateGoal)
	r.GET("/:id", need("goals", "read"), m.h.GetGoal)
	r.PUT("/:id", need("goals", "update"), m.h.UpdateGoal)
	r.DELETE("/:id", need("goals", "delete"), m.h.DeleteGoal)
	r.GET("/:id/shares", need("goals", "read"), m.h.ListGoalShares)
	r.PUT("/:id/shares", need("goals", "update"), m.h.ReplaceGoalShares)
	r.GET("/:id/projection", need("goals", "read"), m.h.GetGoalProjection)
	r.GET("/:id/export.csv", need("goals", "read"), m.h.ExportGoalProjection)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
