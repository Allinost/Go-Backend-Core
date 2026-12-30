package config

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

const (
	EnvLocal = "local"
	EnvTest  = "test"
	EnvProd  = "prod"

	configFileLocal = "config.local.yaml"
	configFileTest  = "config.test.yaml"
	configFileProd  = "config.prod.yaml"
)

// Config 应用配置根结构
type Config struct {
	Server      ServerConfig      `mapstructure:"server"`
	Log         LogConfig         `mapstructure:"log"`
	Database    DatabaseConfig    `mapstructure:"database"`
	Redis       RedisConfig       `mapstructure:"redis"`
	Cache       CacheConfig       `mapstructure:"cache"`
	Auth        AuthConfig        `mapstructure:"auth"`
	Config      ConfigOpts        `mapstructure:"config"`
	Scheduler   SchedulerConfig   `mapstructure:"scheduler"`
	Crypto      CryptoConfig      `mapstructure:"crypto"`
	Net         NetConfig         `mapstructure:"net"`
	MarketData  MarketDataConfig  `mapstructure:"marketdata"`
	Integration IntegrationConfig `mapstructure:"integration"`
	Ops         OpsConfig         `mapstructure:"ops"`
	Geo         GeoConfig         `mapstructure:"geo"`
	Health      HealthConfig      `mapstructure:"health"`
	// GoodserEnabled 控制 V3 PG 版 Goodser 业务模块是否注册。
	// 对应环境变量 APP_MODULES_GOODSER_ENABLED。
	GoodserEnabled bool `mapstructure:"modules_goodser_enabled"`
	// Goodser 模块级配置（平铺图导出等）。
	Goodser GoodserConfig `mapstructure:"goodser"`
}

// GoodserConfig Goodser 模块配置。
type GoodserConfig struct {
	Export ExportConfig `mapstructure:"export"`
}

// ExportConfig 平铺图导出配置。
type ExportConfig struct {
	MaxItems       int    `mapstructure:"max_items"`
	MaxWidth       int    `mapstructure:"max_width"`
	DefaultColumns int    `mapstructure:"default_columns"`
	FontPath       string `mapstructure:"font_path"`
	TempDir        string `mapstructure:"temp_dir"`
	TimeoutSeconds int    `mapstructure:"timeout_seconds"`
}

type OpsConfig struct {
	SSHKnownHostsEnabled bool   `mapstructure:"ssh_known_hosts_enabled"`
	SSHKnownHostsPath    string `mapstructure:"ssh_known_hosts_path"`
	// 对象存储故障时的 Redis 暂存策略
	StorageStageEnabled   bool   `mapstructure:"storage_stage_enabled"`
	StorageStageTTL       string `mapstructure:"storage_stage_ttl"`
	StorageFlushInterval  string `mapstructure:"storage_flush_interval"`
	StorageStageMaxMB     int    `mapstructure:"storage_stage_max_mb"`
	StoragePrimaryTimeout string `mapstructure:"storage_primary_timeout"`
}

// GeoConfig 地图/导航基础服务配置。
// 目标 provider=osm（自部署 Nominatim/OSRM/Overpass/Tiles）；未部署时 provider=none，
// 服务层降级为行政区划 + 直线距离 + 外部导航链接。amap 仅保留兼容。
type GeoConfig struct {
	Provider          string `mapstructure:"provider"`           // none / osm / amap（amap 仅兼容）
	AMapKey           string `mapstructure:"amap_key"`           // 高德 Web 服务 Key；仅 provider=amap 使用
	AMapBaseURL       string `mapstructure:"amap_base_url"`      // 默认 https://restapi.amap.com
	DefaultCity       string `mapstructure:"default_city"`       // 地理编码默认城市，可空
	TimeoutSeconds    int    `mapstructure:"timeout_seconds"`    // HTTP 超时，默认 10
	CacheTTLSeconds   int    `mapstructure:"cache_ttl_seconds"`  // 内存缓存 TTL，默认 300；0 关闭
	DisableFallback   bool   `mapstructure:"disable_fallback"`   // 关闭无 provider/失败降级（不推荐）
	DefaultCoordinate string `mapstructure:"default_coordinate"` // gcj02 / wgs84，默认 gcj02

	// 自部署 OSM 栈（目标 provider=osm；部署完成后再启用）。
	OSMNominatimURL   string `mapstructure:"osm_nominatim_url"`   // 例：http://nominatim:8080
	OSMOSRMURL        string `mapstructure:"osm_osrm_url"`        // 例：http://osrm:5000
	OSMOverpassURL    string `mapstructure:"osm_overpass_url"`    // 例：http://overpass/api/interpreter
	OSMTileURL        string `mapstructure:"osm_tile_url"`        // 例：http://tiles/{z}/{x}/{y}.png
	OSMUserAgent      string `mapstructure:"osm_user_agent"`      // Nominatim/Overpass 必须带可识别 UA
	OSMTimeoutSeconds int    `mapstructure:"osm_timeout_seconds"` // 自部署 OSM 超时；0 沿用 TimeoutSeconds
}

type IntegrationConfig struct {
	Dispatcher    IntegrationDispatcherConfig  `mapstructure:"dispatcher"`
	Idempotency   IntegrationIdempotencyConfig `mapstructure:"idempotency"`
	RateLimit     IntegrationRateLimitConfig   `mapstructure:"rate_limit"`
	RetentionDays int                          `mapstructure:"retention_days"`
}

type IntegrationIdempotencyConfig struct {
	Enabled    bool `mapstructure:"enabled"`
	TTLSeconds int  `mapstructure:"ttl_seconds"`
}

type IntegrationRateLimitConfig struct {
	Enabled           bool `mapstructure:"enabled"`
	RequestsPerMinute int  `mapstructure:"requests_per_minute"`
}

type IntegrationDispatcherConfig struct {
	Enabled            bool `mapstructure:"enabled"`
	IntervalSeconds    int  `mapstructure:"interval_seconds"`
	BatchSize          int  `mapstructure:"batch_size"`
	MaxAttempts        int  `mapstructure:"max_attempts"`
	BackoffSeconds     int  `mapstructure:"backoff_seconds"`
	MaxBackoffSeconds  int  `mapstructure:"max_backoff_seconds"`
	SendTimeoutSeconds int  `mapstructure:"send_timeout_seconds"`
}

type CryptoConfig struct {
	MasterKeyHex string         `mapstructure:"master_key_hex"`
	Enabled      bool           `mapstructure:"enabled"`
	OldKeys      map[int]string `mapstructure:"old_keys"`
}

type NetConfig struct {
	HTTP            NetHTTPConfig `mapstructure:"http"`
	TCP             NetTCPConfig  `mapstructure:"tcp"`
	ChromeRemoteURL string        `mapstructure:"chrome_remote_url"` // browserless/chrome 连接地址，如 ws://chrome:29091
}

type NetHTTPConfig struct {
	DefaultTimeout  time.Duration `mapstructure:"default_timeout"`
	MaxRetries      int           `mapstructure:"max_retries"`
	RetryWaitMin    time.Duration `mapstructure:"retry_wait_min"`
	RetryWaitMax    time.Duration `mapstructure:"retry_wait_max"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	IdleConnTimeout time.Duration `mapstructure:"idle_conn_timeout"`
	Breaker         BreakerConfig `mapstructure:"breaker"`
	ScreenBreaker   BreakerConfig `mapstructure:"screen_breaker"`
}

// BreakerConfig 断路器配置（对应 pkg/net.CircuitBreakerConfig）
type BreakerConfig struct {
	FailureThreshold int           `mapstructure:"failure_threshold"`
	SuccessThreshold int           `mapstructure:"success_threshold"`
	Timeout          time.Duration `mapstructure:"timeout"`
}

// DefaultBreakerConfig 返回断路器默认值
func DefaultBreakerConfig() BreakerConfig {
	return BreakerConfig{
		FailureThreshold: 5,
		SuccessThreshold: 2,
		Timeout:          30 * time.Second,
	}
}

// DefaultScreenBreakerConfig 返回筛选断路器默认值（阈值更高，避免影响主客户端）
func DefaultScreenBreakerConfig() BreakerConfig {
	return BreakerConfig{
		FailureThreshold: 10,
		SuccessThreshold: 2,
		Timeout:          60 * time.Second,
	}
}

// MarketDataConfig 行情数据源相关配置。
type MarketDataConfig struct {
	IAScreen IAScreenConfig `mapstructure:"ia_screen"`
}

// IAScreenConfig IA 全市场筛选快照缓存与降级配置。
// 全部字段均有内置默认值；生产未配置 marketdata.ia_screen 时保持兼容默认行为。
type IAScreenConfig struct {
	EastmoneyEnabled *bool         `mapstructure:"eastmoney_enabled"` // 是否启用 Eastmoney 全市场快照源，默认 true
	Providers        []string      `mapstructure:"providers"`         // 快照数据源优先级，默认 ["eastmoney"]
	CacheFile        string        `mapstructure:"cache_file"`        // 本地 last-good 快照文件，默认 data/ia_screen_snapshot.json
	TTL              time.Duration `mapstructure:"ttl"`               // 新鲜缓存 TTL，默认 10m
	StaleTTL         time.Duration `mapstructure:"stale_ttl"`         // 允许降级使用的最大缓存年龄，默认 72h
	FailureCooldown  time.Duration `mapstructure:"failure_cooldown"`  // 上游失败后的重试冷却，默认 1m
	WarmPages        int           `mapstructure:"warm_pages"`        // 启动预热拉取页数，默认 2
}

// DefaultIAScreenConfig 返回 IA 快照缓存默认配置。
func DefaultIAScreenConfig() IAScreenConfig {
	return IAScreenConfig{
		Providers:       []string{"eastmoney"},
		CacheFile:       "data/ia_screen_snapshot.json",
		TTL:             10 * time.Minute,
		StaleTTL:        72 * time.Hour,
		FailureCooldown: time.Minute,
		WarmPages:       2,
	}
}

// WithDefaults 用内置默认值补齐零值字段。
func (c IAScreenConfig) WithDefaults() IAScreenConfig {
	def := DefaultIAScreenConfig()
	if len(c.Providers) == 0 {
		c.Providers = def.Providers
	}
	if c.CacheFile == "" {
		c.CacheFile = def.CacheFile
	}
	if c.TTL <= 0 {
		c.TTL = def.TTL
	}
	if c.StaleTTL <= 0 {
		c.StaleTTL = def.StaleTTL
	}
	if c.FailureCooldown <= 0 {
		c.FailureCooldown = def.FailureCooldown
	}
	if c.WarmPages <= 0 {
		c.WarmPages = def.WarmPages
	}
	return c
}

// EastmoneyEnabledValue 返回是否启用 Eastmoney 快照源（未配置默认 true）。
func (c IAScreenConfig) EastmoneyEnabledValue() bool {
	if c.EastmoneyEnabled == nil {
		return true
	}
	return *c.EastmoneyEnabled
}

type NetTCPConfig struct {
	ConnectTimeout time.Duration `mapstructure:"connect_timeout"`
	ReadTimeout    time.Duration `mapstructure:"read_timeout"`
}

type ServerConfig struct {
	Name          string `mapstructure:"name"`            // 服务名称
	Version       string `mapstructure:"version"`         // 版本号
	Port          int    `mapstructure:"port"`            // 业务 API 监听端口（Nginx 对外暴露）
	DebugPort     int    `mapstructure:"debug_port"`      // 调试/监控/运维端口（仅内网）
	Mode          string `mapstructure:"mode"`            // Gin 运行模式
	PublicBaseURL string `mapstructure:"public_base_url"` // 对外访问地址，用于第三方登录回调等

	// TrustedProxies 可信反向代理 IP/CIDR 列表；为空时不信任任何转发头。
	// 环境变量 APP_SERVER_TRUSTED_PROXIES 使用逗号分隔（如 "172.18.0.1/32,127.0.0.1/32"）。
	TrustedProxies []string      `mapstructure:"trusted_proxies"`
	CORS           CORSConfig    `mapstructure:"cors"`
	Swagger        SwaggerConfig `mapstructure:"swagger"` // Swagger UI 配置
}

// CORSConfig CORS 响应配置。AllowedOrigins 为空或包含 "*" 时兼容旧行为（任意来源）。
type CORSConfig struct {
	AllowedOrigins []string `mapstructure:"allowed_origins"` // 允许的来源；环境变量 APP_SERVER_CORS_ALLOWED_ORIGINS 逗号分隔
	AllowedHeaders string   `mapstructure:"allowed_headers"` // Access-Control-Allow-Headers，默认 "*"
	MaxAgeSeconds  int      `mapstructure:"max_age_seconds"` // 预检缓存秒数，默认 86400
}

// HealthConfig 健康检查模块配置。
type HealthConfig struct {
	// ExposeDebug 是否允许非本机请求访问 /api/v1/health/info 与 /api/v1/health/metrics。
	// 默认 false：仅允许无转发头的本机直连；生产如需监控请使用内网或显式开启。
	ExposeDebug bool `mapstructure:"expose_debug"`
}

type SwaggerConfig struct {
	BackendAddr string            `mapstructure:"backend_addr"` // Swagger 调用的后端 API 地址，默认 localhost:29090
	Presets     map[string]string `mapstructure:"presets"`      // 环境预设，如 本地环境 -> localhost:29090
}

type LogConfig struct {
	Level      string `mapstructure:"level"`        // 日志级别
	Format     string `mapstructure:"format"`       // 日志格式(json/text)
	Output     string `mapstructure:"output"`       // 日志输出目标
	LogDir     string `mapstructure:"log_dir"`      // 日志目录（rotate 模式）
	MaxSizeMB  int    `mapstructure:"max_size_mb"`  // 单文件最大 MB
	MaxAgeDays int    `mapstructure:"max_age_days"` // 日志保留天数
}

type DatabaseConfig struct {
	AutoMigrate  bool                   `mapstructure:"auto_migrate"`  // 仅本地调试可用；生产必须关闭
	FailoverMode string                 `mapstructure:"failover_mode"` // manual（默认）/auto；manual 只按维护目标切 L1/L2
	MySQL        map[string]MySQLConfig `mapstructure:"mysql"`         // MySQL 实例集（V2 兼容）
	Postgres     map[string]PGConfig    `mapstructure:"postgres"`      // PostgreSQL 实例集（V3 主库）
	S3           map[string]S3Config    `mapstructure:"s3"`            // S3 兼容对象存储
}

type MySQLConfig struct {
	Enabled         bool   `mapstructure:"enabled"`
	Host            string `mapstructure:"host"`
	Port            int    `mapstructure:"port"`
	User            string `mapstructure:"user"`
	Password        string `mapstructure:"password"`
	DBName          string `mapstructure:"dbname"`
	MaxOpen         int    `mapstructure:"max_open"`          // 最大打开连接数
	MaxIdle         int    `mapstructure:"max_idle"`          // 最大空闲连接数
	ConnMaxLifetime string `mapstructure:"conn_max_lifetime"` // 连接最大存活时间
}

type PGConfig struct {
	Enabled         bool   `mapstructure:"enabled"`
	Host            string `mapstructure:"host"`
	Port            int    `mapstructure:"port"`
	User            string `mapstructure:"user"`
	Password        string `mapstructure:"password"`
	DBName          string `mapstructure:"dbname"`
	SSLMode         string `mapstructure:"sslmode"`     // disable/require/verify-ca/verify-full
	SearchPath      string `mapstructure:"search_path"` // 默认 public
	TimeZone        string `mapstructure:"timezone"`    // 默认 UTC
	MaxOpen         int    `mapstructure:"max_open"`
	MaxIdle         int    `mapstructure:"max_idle"`
	ConnMaxLifetime string `mapstructure:"conn_max_lifetime"`

	// FallbackHost/FallbackPort 为 L1 不可用时的 L2 备库地址；空表示不启用 fallback。
	FallbackHost string `mapstructure:"fallback_host"`
	FallbackPort int    `mapstructure:"fallback_port"`
}

type S3Config struct {
	Enabled          bool   `mapstructure:"enabled"`
	Endpoint         string `mapstructure:"endpoint"`
	AccessKey        string `mapstructure:"access_key"`
	SecretKey        string `mapstructure:"secret_key"`
	UseSSL           bool   `mapstructure:"use_ssl"`
	Bucket           string `mapstructure:"bucket"`
	Region           string `mapstructure:"region"`
	FallbackEndpoint string `mapstructure:"fallback_endpoint"` // L2 地址；空表示不启用
}

type RedisConfig struct {
	Main  RedisInstance            `mapstructure:"main"`
	Extra map[string]RedisInstance `mapstructure:"extra"` // 额外 Redis 实例
}

type RedisInstance struct {
	Enabled      bool   `mapstructure:"enabled"`
	Addr         string `mapstructure:"addr"`
	Username     string `mapstructure:"username"`
	Password     string `mapstructure:"password"`
	DB           int    `mapstructure:"db"`
	PoolSize     int    `mapstructure:"pool_size"`     // 连接池大小
	FallbackAddr string `mapstructure:"fallback_addr"` // L2 地址；空表示不启用
}

type CacheConfig struct {
	DefaultTTL    string `mapstructure:"default_ttl"`     // 默认 TTL（如 5m/1h）
	DefaultNilTTL string `mapstructure:"default_nil_ttl"` // 空值缓存 TTL（如 30s）
	Jitter        string `mapstructure:"jitter"`          // TTL 随机抖动范围（如 10s/1m）
	L1MaxSize     int    `mapstructure:"l1_max_size"`     // L1 内存缓存最大条目数
	RedisKey      string `mapstructure:"redis_key"`       // 使用的 Redis 实例名称（如 main）
}

type AuthConfig struct {
	JWTSecret string       `mapstructure:"jwt_secret"` // JWT 签名密钥
	JWTExpire string       `mapstructure:"jwt_expire"` // JWT 过期时长
	OAuth2    OAuth2Config `mapstructure:"oauth2"`
}

type OAuth2Config struct {
	Wechat *OAuth2ClientConfig `mapstructure:"wechat"`
	Feishu *OAuth2ClientConfig `mapstructure:"feishu"`
	QQ     *OAuth2ClientConfig `mapstructure:"qq"`
	Apple  *AppleOAuth2Config  `mapstructure:"apple"`
	Huawei *OAuth2ClientConfig `mapstructure:"huawei"`
	Honor  *OAuth2ClientConfig `mapstructure:"honor"`
}

type OAuth2ClientConfig struct {
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`
	RedirectURL  string `mapstructure:"redirect_url"`
}

type AppleOAuth2Config struct {
	ClientID    string `mapstructure:"client_id"`
	TeamID      string `mapstructure:"team_id"`
	KeyID       string `mapstructure:"key_id"`
	PrivateKey  string `mapstructure:"private_key"`
	RedirectURL string `mapstructure:"redirect_url"`
}

type ConfigOpts struct {
	Watch         bool   `mapstructure:"watch"`          // 启用配置热加载
	WatchInterval string `mapstructure:"watch_interval"` // 文件监听间隔
}

type SchedulerConfig struct {
	Enabled           bool `mapstructure:"enabled"`
	WorkerConcurrency int  `mapstructure:"worker_concurrency"`
	DefaultTimeout    int  `mapstructure:"default_timeout"`
	DefaultMaxRetries int  `mapstructure:"default_max_retries"`
	LogRetentionDays  int  `mapstructure:"log_retention_days"`
}

// Reloader 热加载接口，各模块实现此接口以支持配置热更新
type Reloader interface {
	Reload(cfg *Config) error
}

// Validator 配置校验接口，各模块实现此接口以注册自己的校验逻辑
type Validator interface {
	Validate(cfg *Config) error
}

var (
	mu          sync.RWMutex        // 保护 globalCfg 并发访问
	v           *viper.Viper        // Viper 实例
	globalCfg   *Config             // 全局配置缓存
	prevCfg     *Config             // 上一个有效配置（用于回滚）
	rls         []Reloader          // 已注册的热加载器列表
	validators  []Validator         // 已注册的校验器列表
	changeHooks []func(cfg *Config) // 配置变更回调（用于 EventBus 等）
)

func resolveConfigPath() string {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = EnvLocal
	}
	switch env {
	case EnvLocal:
		return configFileLocal
	case EnvTest:
		return configFileTest
	case EnvProd:
		return configFileProd
	default:
		return configFileLocal
	}
}

// Load 加载配置文件，根据 APP_ENV 自动选择环境配置
func Load(path string) (*Config, error) {
	// .env 作为基础配置；APP_PROFILE 选择 .env.<profile> 覆盖（dev/host/backup/cloud）。
	if err := loadEnvFiles("."); err != nil {
		return nil, err
	}

	if path == "" {
		path = resolveConfigPath()
	}

	v = viper.New()
	v.SetConfigFile(path)

	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置文件失败 [%s]: %w", path, err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}

	applyEnvFallbacks(&cfg)

	if err := Validate(&cfg); err != nil {
		return nil, fmt.Errorf("配置校验失败: %w", err)
	}

	mu.Lock()
	globalCfg = &cfg
	mu.Unlock()

	if cfg.Config.Watch {
		v.WatchConfig()
		v.OnConfigChange(func(e fsnotify.Event) {
			if err := reloadConfig(); err != nil {
				log.Printf("[config] 热加载失败: %v", err)
			}
		})
	}

	return &cfg, nil
}

// loadEnvFiles 加载 .env，并按 APP_PROFILE 覆盖 .env.<profile>。
// profile 只允许字母、数字、下划线和短横线，避免路径穿越。
func loadEnvFiles(dir string) error {
	base := filepath.Join(dir, ".env")
	if _, err := os.Stat(base); err == nil {
		if err := godotenv.Load(base); err != nil {
			return fmt.Errorf("加载 .env 失败: %w", err)
		}
	}

	profile := strings.TrimSpace(os.Getenv("APP_PROFILE"))
	if profile == "" {
		return nil
	}
	for _, r := range profile {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return fmt.Errorf("APP_PROFILE 非法: %q", profile)
		}
	}

	path := filepath.Join(dir, ".env."+profile)
	if _, err := os.Stat(path); err == nil { // #nosec G703 -- APP_PROFILE is restricted to [A-Za-z0-9_-] above
		if err := godotenv.Overload(path); err != nil {
			return fmt.Errorf("加载 %s 失败: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查 %s 失败: %w", path, err)
	}

	// 单文件模式：APP_<PROFILE>_X 覆盖 APP_X。
	applyProfilePrefix(profile)
	return nil
}

// applyProfilePrefix 把 APP_DEV_DATABASE_... 映射为 APP_DATABASE_...，
// 支持在同一个 .env 中用前缀维护多套环境。
func applyProfilePrefix(profile string) {
	prefix := "APP_" + strings.ToUpper(profile) + "_"
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if !ok || !strings.HasPrefix(key, prefix) {
			continue
		}
		target := "APP_" + strings.TrimPrefix(key, prefix)
		if target == key {
			continue
		}
		_ = os.Setenv(target, value)
	}
}

func applyEnvFallbacks(cfg *Config) {
	// CHROME_REMOTE_URL 是采集器/Compose 使用的兼容变量，不在 config.yaml 中；
	// 回填到 Net 配置，便于设置页展示与运行时应用。
	if cfg.Net.ChromeRemoteURL == "" {
		cfg.Net.ChromeRemoteURL = strings.TrimSpace(os.Getenv("CHROME_REMOTE_URL"))
	}
	applyEnvListOverride(&cfg.Server.TrustedProxies, "APP_SERVER_TRUSTED_PROXIES")
	applyEnvListOverride(&cfg.Server.CORS.AllowedOrigins, "APP_SERVER_CORS_ALLOWED_ORIGINS")
	if raw, ok := os.LookupEnv("APP_HEALTH_EXPOSE_DEBUG"); ok {
		if v, err := strconv.ParseBool(strings.TrimSpace(raw)); err == nil {
			cfg.Health.ExposeDebug = v
		}
	}
}

// applyEnvListOverride 用逗号分隔的环境变量覆盖字符串列表配置。
// 环境变量存在但为空时显式清空列表；未设置时保留配置文件值。
func applyEnvListOverride(dst *[]string, key string) {
	raw, ok := os.LookupEnv(key)
	if !ok {
		return
	}
	*dst = SplitCommaList(raw)
}

// SplitCommaList 解析逗号分隔列表，去除空白项并保持顺序。
func SplitCommaList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if item := strings.TrimSpace(part); item != "" {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func reloadConfig() error {
	var newCfg Config
	if err := v.Unmarshal(&newCfg); err != nil {
		return fmt.Errorf("解析新配置失败: %w", err)
	}
	applyEnvFallbacks(&newCfg)
	if err := Validate(&newCfg); err != nil {
		return fmt.Errorf("新配置校验失败: %w", err)
	}

	mu.Lock()
	prevCfg = globalCfg
	globalCfg = &newCfg
	mu.Unlock()

	var errs []string
	for _, r := range rls {
		if err := r.Reload(&newCfg); err != nil {
			errs = append(errs, err.Error())
		}
	}

	if len(errs) > 0 {
		mu.Lock()
		globalCfg = prevCfg
		prevCfg = nil
		mu.Unlock()

		return fmt.Errorf("模块重载失败，已回滚: %s", strings.Join(errs, "; "))
	}

	for _, hook := range changeHooks {
		hook(&newCfg)
	}

	return nil
}

// Get 返回当前全局配置（并发安全）
func Get() *Config {
	mu.RLock()
	defer mu.RUnlock()
	return globalCfg
}

// RegisterReloader 注册配置热加载回调
func RegisterReloader(r Reloader) {
	rls = append(rls, r)
}

// RegisterValidator 注册配置校验器
func RegisterValidator(v Validator) {
	validators = append(validators, v)
}

// OnChange 注册配置变更回调（热加载成功后触发）
func OnChange(fn func(cfg *Config)) {
	changeHooks = append(changeHooks, fn)
}

// Validate 执行所有已注册的配置校验，返回聚合错误
func Validate(cfg *Config) error {
	var errs []string
	for _, v := range validators {
		if err := v.Validate(cfg); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("配置校验失败:\n%s", strings.Join(errs, "\n"))
	}
	return nil
}
