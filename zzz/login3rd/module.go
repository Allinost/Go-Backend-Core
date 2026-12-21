// Package login3rd 第三方应用登录管理模块
// 管理京东、淘宝、拼多多、1688、TJUPT 等平台登录信息与会话
// 提供自动登录、远程浏览器登录、session 验证/刷新、webhook 通知等功能
package login3rd

import (
	"context"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/modules/webhook"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/scheduler"
	"github.com/Allinost/go-backend-core/zzz/login3rd/provider"
	"github.com/gin-gonic/gin"
)

// Module Login3rd 模块
type Module struct {
	cfg    *config.Config
	h      *Handler
	svc    *Service
	repo   *Repository
	whSvc  *webhook.Service
	sch    *SessionChecker
	authMW gin.HandlerFunc
}

// Name 返回模块名称，路由挂载至 /api/v1/login3rd
func (m *Module) Name() string {
	return "login3rd"
}

// Init 初始化模块
func (m *Module) Init(cfg *config.Config) error {
	m.cfg = cfg
	SetPublicBaseURL(cfg.Server.PublicBaseURL)

	pool := database.Main()
	if pool == nil {
		return fmt.Errorf("login3rd: PostgreSQL main 连接不可用")
	}

	m.repo = NewRepository(pool)

	whMod := modules.Get("webhook")
	if whMod == nil {
		return fmt.Errorf("login3rd: webhook 模块未注册")
	}
	m.whSvc = whMod.(*webhook.Module).GetService()

	svc, err := NewService(m.repo, m.whSvc)
	if err != nil {
		return err
	}
	m.svc = svc

	// 依赖 auth 模块，账号与平台管理 API 要求登录；远程浏览器 token 页面单独公开。
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("login3rd: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("login3rd: auth 模块类型异常")
	}
	m.authMW = am.AuthMiddleware()

	// 注册 Provider（京东/七鲜/京东移动版共用京东登录；淘宝/天猫共用淘宝登录；拼多多独立）
	jdProv := provider.NewJDCollector()
	m.svc.RegisterProvider(jdProv)
	m.svc.RegisterProviderAs("qixian", jdProv)
	m.svc.RegisterProviderAs("jdm", jdProv)

	tbProv := provider.NewTaobaoProvider()
	m.svc.RegisterProvider(tbProv)
	m.svc.RegisterProviderAs("tmall", tbProv)

	m.svc.RegisterProvider(provider.NewPDDProvider())

	mtProv := provider.NewMeituanProvider()
	m.svc.RegisterProvider(mtProv)
	m.svc.RegisterProviderAs("meituan_hotel", mtProv)
	m.svc.RegisterProviderAs("meituan_groupbuy", mtProv)

	// 平台 seed（表由 migrations 管理，未应用迁移时仅告警，不阻断启动）
	if err := m.repo.SeedPlatforms(context.Background()); err != nil {
		logger.Warn().Err(err).Msg("login3rd: 平台 seed 未就绪（请先应用 migrations）")
	}

	m.h = NewHandler(m.svc)

	// 设置全局服务引用（供 centralized scheduler handler 使用）
	sessionCheckSvc = m.svc

	// 在 centralized scheduler 中注册 session 检查任务
	m.registerSessionCheckTask()

	return nil
}

// Close 关闭模块
func (m *Module) Close() error {
	if m.sch != nil {
		m.sch.Stop()
	}
	return nil
}

// GetService 暴露 Service 实例
func (m *Module) GetService() *Service {
	return m.svc
}

// registerSessionCheckTask 在 centralized scheduler 中注册 24h 间隔的 session 检查任务
func (m *Module) registerSessionCheckTask() {
	schedMod := modules.Get("scheduler")
	if schedMod == nil {
		logger.Warn().Msg("login3rd: scheduler 模块未注册，session 检查任务未添加（非致命，可通过 API 手动触发）")
		return
	}
	s := schedMod.(*scheduler.Module).GetScheduler()
	if s == nil {
		return
	}

	tasks, err := s.ListTasks()
	if err != nil {
		logger.Warn().Err(err).Msg("login3rd: 获取 scheduler 任务列表失败")
		return
	}
	for _, t := range tasks {
		if t.Name == "login3rd_session_check" {
			if t.Expression != "24h" {
				t.Expression = "24h"
				if err := s.UpdateTask(&t); err == nil {
					logger.Info().Msg("login3rd: session 检查任务间隔已更新为 24h")
				}
			}
			return
		}
	}

	if err := s.AddTask(&scheduler.Task{
		Name:       "login3rd_session_check",
		Type:       scheduler.TaskTypeInterval,
		Expression: "24h",
		Handler:    "login3rd_session_check",
		Status:     scheduler.TaskStatusActive,
		Timeout:    600,
	}); err != nil {
		logger.Warn().Err(err).Msg("login3rd: 添加 session 检查任务到 scheduler 失败")
		return
	}
	logger.Info().Msg("login3rd: session 检查任务已注册到 centralized scheduler（间隔 24h）")
}

// RegisterRoutes 注册路由到 /api/v1/login3rd/*
func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	// 远程浏览器页面使用一次性 token 鉴权，不能要求 JWT。
	r.GET("/remote/session/:token", m.h.RemoteSessionPage)
	r.GET("/remote/session/:token/status", m.h.RemoteSessionStatus)
	r.GET("/remote/session/:token/ws", m.h.RemoteSessionWS)

	// 平台与账号管理要求登录。
	api := r.Group("")
	api.Use(m.authMW)

	// 平台
	api.GET("/platforms", m.h.ListPlatforms)

	// 账号 CRUD
	api.POST("/accounts", m.h.CreateAccount)
	api.GET("/accounts", m.h.ListAccounts)
	api.GET("/accounts/:id", m.h.GetAccount)
	api.PUT("/accounts/:id", m.h.UpdateAccount)
	api.DELETE("/accounts/:id", m.h.DeleteAccount)

	// 登录操作
	api.POST("/accounts/:id/login", m.h.AutoLogin)
	api.POST("/accounts/:id/remote-login", m.h.CreateRemoteSession)
	api.GET("/accounts/:id/status", m.h.GetAccountStatus)
	api.POST("/accounts/:id/refresh", m.h.RefreshSession)
	api.POST("/accounts/:id/verify", m.h.VerifySession)
	api.POST("/accounts/:id/logout", m.h.Logout)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
