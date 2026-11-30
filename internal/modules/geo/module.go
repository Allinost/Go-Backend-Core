// Package geo 地图/导航基础服务 HTTP 模块。
// 路由前缀 /api/v1/geo，业务模块（美食等）通过该 API 使用地图能力。
package geo

import (
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	geosvc "github.com/Allinost/go-backend-core/internal/services/geo"
	pkgnet "github.com/Allinost/go-backend-core/pkg/net"
	"github.com/gin-gonic/gin"
)

// Module 地图/导航基础服务模块。
type Module struct {
	svc    *geosvc.Service
	h      *Handler
	authMW gin.HandlerFunc
	audit  *auditStore
}

// NewModule 创建地图/导航模块。
func NewModule() *Module { return &Module{} }

// Name 返回模块名称，路由前缀 /api/v1/geo。
func (m *Module) Name() string { return "geo" }

// Init 初始化 provider、HTTP 客户端与路由处理器。
func (m *Module) Init(cfg *config.Config) error {
	timeout := time.Duration(cfg.Geo.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = time.Duration(cfg.Net.HTTP.DefaultTimeout)
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client := pkgnet.NewHTTPClient(pkgnet.HTTPConfig{
		Timeout:         timeout,
		RetryMax:        cfg.Net.HTTP.MaxRetries,
		RetryWaitMin:    cfg.Net.HTTP.RetryWaitMin,
		RetryWaitMax:    cfg.Net.HTTP.RetryWaitMax,
		MaxIdleConns:    cfg.Net.HTTP.MaxIdleConns,
		IdleConnTimeout: cfg.Net.HTTP.IdleConnTimeout,
		Breaker:         pkgnet.NewCircuitBreaker(pkgnet.DefaultCircuitBreakerConfig()),
	})

	providerName := strings.ToLower(strings.TrimSpace(cfg.Geo.Provider))
	if providerName == "" {
		providerName = "none"
	}
	var provider geosvc.Provider
	switch providerName {
	case "amap":
		if strings.TrimSpace(cfg.Geo.AMapKey) == "" {
			logger.Warn().Msg("geo: 未配置 AMAP key，距离/路线将降级为直线估算，地理编码不可用")
		} else {
			provider = geosvc.NewAMapProvider(client, cfg.Geo.AMapKey, cfg.Geo.AMapBaseURL)
		}
	case "none":
		provider = nil
	case "osm":
		osmCfg := geosvc.OSMConfig{
			NominatimURL: cfg.Geo.OSMNominatimURL,
			OSRMURL:      cfg.Geo.OSMOSRMURL,
			OverpassURL:  cfg.Geo.OSMOverpassURL,
			TileURL:      cfg.Geo.OSMTileURL,
			UserAgent:    cfg.Geo.OSMUserAgent,
		}
		if strings.TrimSpace(osmCfg.NominatimURL) == "" && strings.TrimSpace(osmCfg.OSRMURL) == "" && strings.TrimSpace(osmCfg.OverpassURL) == "" {
			logger.Warn().Msg("geo: provider=osm 但未配置 OSM 服务地址，降级为行政区划/直线距离")
			provider = nil
			break
		}
		osmTimeout := time.Duration(cfg.Geo.OSMTimeoutSeconds) * time.Second
		if osmTimeout <= 0 {
			osmTimeout = timeout
		}
		ua := strings.TrimSpace(osmCfg.UserAgent)
		if ua == "" {
			ua = "go-backend-core-geo/1.0"
		}
		osmClient := pkgnet.NewHTTPClient(pkgnet.HTTPConfig{
			Timeout:         osmTimeout,
			RetryMax:        cfg.Net.HTTP.MaxRetries,
			RetryWaitMin:    cfg.Net.HTTP.RetryWaitMin,
			RetryWaitMax:    cfg.Net.HTTP.RetryWaitMax,
			MaxIdleConns:    cfg.Net.HTTP.MaxIdleConns,
			IdleConnTimeout: cfg.Net.HTTP.IdleConnTimeout,
			Breaker:         pkgnet.NewCircuitBreaker(pkgnet.DefaultCircuitBreakerConfig()),
			DefaultHeaders:  map[string]string{"User-Agent": ua},
		})
		provider = geosvc.NewOSMProvider(osmClient, osmCfg)
		logger.Info().Str("nominatim", osmCfg.NominatimURL).Str("osrm", osmCfg.OSRMURL).Str("overpass", osmCfg.OverpassURL).Msg("geo: OSM provider 已启用")
	default:
		return fmt.Errorf("geo: 不支持的地图 provider: %s", cfg.Geo.Provider)
	}

	cacheTTL := time.Duration(cfg.Geo.CacheTTLSeconds) * time.Second
	if pg := database.DB.Postgres["main"]; pg != nil && pg.SQLDB != nil {
		m.audit = newAuditStore(pg.SQLDB)
	}
	svcCfg := geosvc.Config{
		Provider:          providerName,
		DefaultCity:       cfg.Geo.DefaultCity,
		CacheTTL:          cacheTTL,
		DisableFallback:   cfg.Geo.DisableFallback,
		DefaultCoordinate: cfg.Geo.DefaultCoordinate,
		TileURL:           strings.TrimSpace(cfg.Geo.OSMTileURL),
	}
	if m.audit != nil {
		svcCfg.Audit = m.audit.Record
	}
	m.svc = geosvc.NewService(provider, svcCfg)
	m.h = NewHandler(m.svc)
	m.h.SetAudit(m.audit)

	// 认证模块先于 geo 注册；有 auth 时强制登录，地图接口不裸奔。
	if authMod := modules.Get("auth"); authMod != nil {
		if am, ok := authMod.(*coreAuth.Module); ok {
			m.authMW = am.AuthMiddleware()
		}
	}
	logger.Info().
		Str("provider", m.svc.ProviderName()).
		Int("cache_ttl_seconds", cfg.Geo.CacheTTLSeconds).
		Msg("geo: 地图/导航基础服务初始化完成")
	return nil
}

// Close 关闭模块资源。
func (m *Module) Close() error { return nil }

// RegisterRoutes 注册地图/导航 API。
func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	// 瓦片由浏览器 <img>/地图组件直接加载，无法携带 JWT，放在鉴权中间件之前。
	r.GET("/tiles/:z/:x/:y", m.h.Tile)
	if m.authMW != nil {
		r.Use(m.authMW)
	}
	r.GET("/regions", m.h.Regions)
	r.GET("/geocode", m.h.Geocode)
	r.GET("/reverse", m.h.ReverseGeocode)
	r.GET("/poi/search", m.h.SearchPOI)
	r.POST("/distance", m.h.Distance)
	r.POST("/route", m.h.Route)
	r.GET("/navigation-url", m.h.NavigationURL)
	r.GET("/provider", m.h.Provider)
	r.GET("/metrics", m.h.Metrics)
	r.GET("/audit", m.h.Audit)
	r.GET("/tile-status", m.h.TileStatus)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
