// Package integration 集成模块：统一动作网关、外盒事件与连接器注册表。
//
// n8n、OpenClaw、LangBot 等外部系统使用 API Key 调用本模块动作，
// API Key 的作用域决定其可读写的业务范围。
package integration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/pkg/crypto"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	"github.com/Allinost/go-backend-core/internal/services/connector"
	"github.com/Allinost/go-backend-core/internal/services/outbox"
	"github.com/gin-gonic/gin"
)

// Module 集成模块，实现 modules.Module 接口
type Module struct {
	cfg          *config.Config
	outbox       *outbox.Service
	gateway      *action.Gateway
	connectors   *connector.Registry
	connectorMgr *ConnectorManager
	dispatcher   *outbox.Dispatcher
	retention    *outbox.Retention
	h            *Handler
	authMW       gin.HandlerFunc
	rateLimitMW  gin.HandlerFunc
}

// Name 返回模块名称，路由挂载至 /api/v1/integration
func (m *Module) Name() string {
	return "integration"
}

// Init 初始化集成模块
func (m *Module) Init(cfg *config.Config) error {
	m.cfg = cfg

	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("integration: PostgreSQL main 连接不可用")
	}

	m.outbox = outbox.NewService(outbox.NewPostgresStore(pg.SQLDB))
	m.connectors = connector.NewRegistry()

	var secretCipher *crypto.Cipher
	if strings.TrimSpace(cfg.Crypto.MasterKeyHex) != "" {
		c, err := crypto.NewCipher(cfg.Crypto.MasterKeyHex)
		if err != nil {
			return fmt.Errorf("integration: 初始化加密器失败: %w", err)
		}
		secretCipher = c
	} else {
		logger.Warn().Msg("integration: 未配置 crypto.master_key_hex，连接器 secret 将无法加密保存")
	}
	m.connectorMgr = NewConnectorManager(pg.SQLDB, secretCipher, m.connectors)
	if err := m.connectorMgr.Load(context.Background()); err != nil {
		logger.Warn().Err(err).Msg("integration: 加载连接器配置失败")
	}

	registry := action.NewRegistry()
	registry.MustRegister(action.Definition{
		Name:        "integration.ping",
		Description: "集成连通性测试，返回服务时间",
		Scopes:      []string{authz.ScopeIntegrationManage},
		Handler: func(_ context.Context, _ action.Request) (any, error) {
			return map[string]any{
				"ok":          true,
				"server_time": time.Now().UTC(),
			}, nil
		},
	})
	gatewayOpts := make([]action.GatewayOption, 0, 1)
	if cfg.Integration.Idempotency.Enabled {
		ttl := time.Duration(defaultSeconds(cfg.Integration.Idempotency.TTLSeconds, 86400)) * time.Second
		var store action.IdempotencyStore
		if rdb, ok := database.DB.Redis["main"]; ok && rdb != nil {
			store = action.NewRedisIdempotencyStore(rdb)
		} else {
			store = action.NewMemoryIdempotencyStore()
			logger.Warn().Msg("integration: Redis 不可用，幂等缓存降级为进程内存")
		}
		gatewayOpts = append(gatewayOpts, action.WithIdempotency(store, ttl))
	}
	m.gateway = action.NewGateway(registry, gatewayOpts...)

	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("integration: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("integration: auth 模块类型异常")
	}
	m.authMW = am.APIKeyOrJWTMiddleware()

	if cfg.Integration.RateLimit.Enabled {
		maxPerMinute := cfg.Integration.RateLimit.RequestsPerMinute
		if maxPerMinute <= 0 {
			maxPerMinute = 600
		}
		var limiter middleware.Limiter
		if rdb, ok := database.DB.Redis["main"]; ok && rdb != nil {
			rl := middleware.NewRedisRateLimit(rdb, maxPerMinute, time.Minute)
			activeRateLimit = rl
			limiter = rl
		} else {
			rl := middleware.NewRateLimit(maxPerMinute, time.Minute)
			activeRateLimit = rl
			limiter = rl
		}
		m.rateLimitMW = middleware.RateLimiterByKey(limiter, func(c *gin.Context) string {
			if value, exists := c.Get("api_key_id"); exists {
				return fmt.Sprintf("api:%v", value)
			}
			if value, exists := c.Get("user_id"); exists {
				return fmt.Sprintf("user:%v", value)
			}
			return "ip:" + c.ClientIP()
		})
	}

	m.h = NewHandler(m.gateway, m.outbox, m.connectors, NewPostgresActionLogger(pg.SQLDB))
	m.h.SetConnectorManager(m.connectorMgr)
	m.h.SetRBAC(am.RBAC())

	dc := cfg.Integration.Dispatcher
	m.dispatcher = outbox.NewDispatcher(m.outbox, m.connectors, outbox.DispatcherConfig{
		Enabled:     dc.Enabled,
		Interval:    time.Duration(defaultSeconds(dc.IntervalSeconds, 30)) * time.Second,
		BatchSize:   dc.BatchSize,
		MaxAttempts: dc.MaxAttempts,
		BaseBackoff: time.Duration(defaultSeconds(dc.BackoffSeconds, 30)) * time.Second,
		MaxBackoff:  time.Duration(defaultSeconds(dc.MaxBackoffSeconds, 1800)) * time.Second,
		SendTimeout: time.Duration(defaultSeconds(dc.SendTimeoutSeconds, 10)) * time.Second,
	})
	m.h.SetDispatcher(m.dispatcher)
	m.dispatcher.Start(context.Background())

	m.retention = outbox.NewRetention(m.outbox, outbox.RetentionConfig{Days: cfg.Integration.RetentionDays})
	activeRetention = m.retention
	m.retention.Start(context.Background())

	logger.Info().Bool("dispatcher", dc.Enabled).Int("retention_days", cfg.Integration.RetentionDays).Msg("integration: 模块初始化完成")
	return nil
}

func defaultSeconds(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

// Close 关闭模块资源
func (m *Module) Close() error {
	if m.dispatcher != nil {
		m.dispatcher.Stop()
	}
	if m.retention != nil {
		m.retention.Stop()
	}
	return nil
}

// RegisterRoutes 注册集成路由
func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	read := middleware.RequireScope(authz.ScopeOwnerRead)
	manage := middleware.RequireScope(authz.ScopeIntegrationManage)

	r.GET("/ping", read, m.h.Ping)
	r.GET("/actions", read, m.h.ListActions)
	r.POST("/actions/:name", m.withRateLimit(m.h.InvokeAction)...)
	r.POST("/mcp", m.withRateLimit(m.h.MCP)...)
	r.GET("/mcp", m.withRateLimit(m.h.MCP)...)
	r.DELETE("/mcp", m.withRateLimit(m.h.MCP)...)
	r.GET("/events", read, m.h.ListEvents)
	r.POST("/events", manage, m.h.EmitEvent)
	r.POST("/events/dispatch", manage, m.h.DispatchEvents)
	r.GET("/connectors", manage, m.h.ListConnectors)
	r.POST("/connectors", manage, m.h.CreateConnector)
	r.PUT("/connectors/:id", manage, m.h.UpdateConnector)
	r.DELETE("/connectors/:id", manage, m.h.DeleteConnector)
	r.POST("/connectors/:id/test", manage, m.h.TestConnector)
}

func (m *Module) withRateLimit(handler gin.HandlerFunc) []gin.HandlerFunc {
	if m.rateLimitMW == nil {
		return []gin.HandlerFunc{handler}
	}
	return []gin.HandlerFunc{m.rateLimitMW, handler}
}

// Outbox 暴露外盒服务，供业务模块写入事件
func (m *Module) Outbox() *outbox.Service {
	return m.outbox
}

// Actions 暴露动作注册表，供业务模块注册动作
func (m *Module) Actions() *action.Registry {
	if m.gateway == nil {
		return nil
	}
	return m.gateway.Registry()
}

// Connectors 暴露连接器注册表
func (m *Module) Connectors() *connector.Registry {
	return m.connectors
}
