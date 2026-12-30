package backup

import (
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	svcMigrate "github.com/Allinost/go-backend-core/internal/services/migrate"
	"github.com/Allinost/go-backend-core/internal/services/storage"
	"github.com/gin-gonic/gin"
)

type Module struct {
	svc    *Service
	h      *Handler
	store  storage.Storage
	authMW gin.HandlerFunc
	rbac   *svcAuth.RBACService
}

func NewModule() *Module { return &Module{} }

func (m *Module) Name() string { return "backup" }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil || pg.Pool == nil {
		return fmt.Errorf("backup: PostgreSQL 连接不可用")
	}
	var store storage.Storage
	if c, ok := database.DB.RustFS["rustfs"]; ok && c != nil && c.Client != nil {
		store = storage.NewS3StoreFromClient(c.Client, c.Bucket)
		logger.Info().Str("bucket", c.Bucket).Msg("backup: 使用 RustFS 存储导出产物")
	} else if c, ok := database.DB.S3["minio"]; ok && c != nil && c.Client != nil {
		store = storage.NewS3StoreFromClient(c.Client, c.Bucket)
		logger.Warn().Str("bucket", c.Bucket).Msg("backup: RustFS 不可用，使用 MinIO 存储导出产物")
	} else if cfg != nil && cfg.Server.Mode == "release" {
		logger.Error().Msg("backup: 生产环境对象存储未初始化，备份导出/恢复演练 API 已禁用")
	} else {
		store = storage.NewMemoryStore()
		logger.Warn().Msg("backup: 对象存储未初始化，开发环境导出产物使用内存存储（重启后丢失）")
	}
	m.store = store
	adapter := svcMigrate.NewPostgresAdapter(pg.Pool)
	m.svc = NewService(adapter, store, NewPostgresJobStore(pg.SQLDB))
	masterKeyHex := ""
	var oldMasterKeys map[int]string
	if cfg != nil {
		masterKeyHex = cfg.Crypto.MasterKeyHex
		oldMasterKeys = cfg.Crypto.OldKeys
	}
	if err := m.svc.SetManifestSigningKeys(masterKeyHex, oldMasterKeys); err != nil {
		return fmt.Errorf("backup: 初始化 manifest 签名密钥失败: %w", err)
	}
	if strings.TrimSpace(masterKeyHex) == "" {
		logger.Warn().Msg("backup: 未配置 crypto.master_key_hex，manifest 将不签名且无法校验已签名备份")
	} else if len(oldMasterKeys) > 0 {
		logger.Info().Int("old_key_count", len(oldMasterKeys)).
			Msg("backup: 已启用 manifest HMAC-SHA256 完整性签名（当前密钥签名，支持旧密钥验签）")
	} else {
		logger.Info().Msg("backup: 已启用 manifest HMAC-SHA256 完整性签名")
	}
	m.h = NewHandler(m.svc)

	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("backup: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("backup: auth 模块类型异常")
	}
	m.authMW = am.AuthMiddleware()
	m.rbac = am.RBAC()
	if err := SeedPermissions(m.rbac); err != nil {
		return err
	}
	type actionProvider interface {
		Actions() *action.Registry
	}
	if provider, ok := modules.Get("integration").(actionProvider); ok {
		if registry := provider.Actions(); registry != nil {
			if err := RegisterActions(registry, m.svc); err != nil {
				logger.Error().Err(err).Msg("backup: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("backup: 备份导出与恢复演练模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}
	r.GET("/modules", need("ops.backup", "read"), m.h.ListModules)
	r.GET("/jobs", need("ops.backup", "read"), m.h.ListJobs)
	r.GET("/jobs/:id", need("ops.backup", "read"), m.h.GetJob)
	r.GET("/jobs/:id/artifact", need("ops.backup", "read"), m.h.Artifact)
	r.POST("/exports", need("ops.backup", "execute"), m.h.CreateExport)
	r.POST("/restore/dry-run", need("ops.backup", "execute"), m.h.DryRunRestore)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
