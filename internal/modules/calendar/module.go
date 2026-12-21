// Package calendar 提供基础日历 HTTP 模块（/api/v1/calendar）。
// 复用 internal/services/calendar 的中国法定节假日/调休数据，无状态、无数据库依赖。
package calendar

import (
	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	cal "github.com/Allinost/go-backend-core/internal/services/calendar"
	"github.com/gin-gonic/gin"
)

// Module 基础日历模块。
type Module struct {
	svc    *cal.Service
	h      *Handler
	authMW gin.HandlerFunc
}

// NewModule 创建日历模块。
func NewModule() *Module { return &Module{} }

// Name 返回模块名，路由前缀 /api/v1/calendar。
func (m *Module) Name() string { return "calendar" }

// Init 初始化日历服务、鉴权中间件与 MCP 动作。
func (m *Module) Init(_ *config.Config) error {
	m.svc = cal.NewChinaService()
	m.h = NewHandler(m.svc)
	if authMod := modules.Get("auth"); authMod != nil {
		if am, ok := authMod.(*coreAuth.Module); ok {
			m.authMW = am.AuthMiddleware()
		}
	}
	type actionProvider interface {
		Actions() *action.Registry
	}
	if provider, ok := modules.Get("integration").(actionProvider); ok {
		if registry := provider.Actions(); registry != nil {
			if err := RegisterActions(registry, m.svc); err != nil {
				return err
			}
		}
	}
	logger.Info().Ints("supported_years", m.svc.SupportedYears()).Msg("calendar: 基础日历模块初始化完成")
	return nil
}

// Close 关闭模块资源。
func (m *Module) Close() error { return nil }

// RegisterRoutes 注册基础日历 API。
func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	if m.authMW != nil {
		r.Use(m.authMW)
	}
	r.GET("/day", m.h.Day)
	r.GET("/month", m.h.Month)
	r.GET("/range", m.h.Range)
	r.GET("/holidays", m.h.Holidays)
	r.GET("/meta", m.h.Meta)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
