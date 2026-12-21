package wellness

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

func (m *Module) Name() string { return "zzz-wellness" }

// Service 返回模块服务，供资产/退休适配器复用。
func (m *Module) Service() *Service { return m.svc }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("wellness: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("wellness: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("wellness: auth 模块类型异常")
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
				logger.Error().Err(err).Msg("wellness: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("wellness: 个人健康管理模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}
	r.GET("/profiles", need("wellness", "read"), m.h.ListProfiles)
	r.POST("/profiles", need("wellness", "create"), m.h.CreateProfile)
	r.GET("/profiles/:id", need("wellness", "read"), m.h.GetProfile)
	r.GET("/profiles/:id/retirement-suggestions", need("wellness", "read"), m.h.RetirementSuggestions)
	r.PUT("/profiles/:id", need("wellness", "update"), m.h.UpdateProfile)
	r.DELETE("/profiles/:id", need("wellness", "delete"), m.h.DeleteProfile)

	r.GET("/budgets", need("wellness", "read"), m.h.ListBudgets)
	r.POST("/budgets", need("wellness", "create"), m.h.CreateBudget)
	r.GET("/budgets/:id", need("wellness", "read"), m.h.GetBudget)
	r.PUT("/budgets/:id", need("wellness", "update"), m.h.UpdateBudget)
	r.DELETE("/budgets/:id", need("wellness", "delete"), m.h.DeleteBudget)

	r.GET("/scenarios", need("wellness", "read"), m.h.ListScenarios)
	r.POST("/scenarios", need("wellness", "create"), m.h.CreateScenario)
	r.GET("/scenarios/:id", need("wellness", "read"), m.h.GetScenario)
	r.PUT("/scenarios/:id", need("wellness", "update"), m.h.UpdateScenario)
	r.DELETE("/scenarios/:id", need("wellness", "delete"), m.h.DeleteScenario)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
