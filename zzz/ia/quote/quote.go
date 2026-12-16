// Package quote 行情采集子包，提供证券与基金净值的多源接入能力。
//
// 当前内置数据源：
//   - eastmoney：A股/ETF/港股/美股实时行情（push2 接口）
//   - fund：场外基金/QDII 净值与实时估值（天天基金 fundgz 接口）
//
// 存款/理财无公开行情，由模块内自动计息任务估值，不经此包。
package quote

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/services/marketdata"
	pkgNet "github.com/Allinost/go-backend-core/pkg/net"
)

// AssetInfo 行情获取所需的标的摘要信息
type AssetInfo struct {
	Code            string            `json:"code"`
	Market          string            `json:"market"`                     // CN-SH / CN-SZ / HK / US / OTC
	Currency        string            `json:"currency"`                   // 交易币种
	TrackingIndex   string            `json:"tracking_index"`             // QDII 参考指数（预留）
	AssetType       string            `json:"asset_type"`                 // stock / etf / fund
	CanonicalTicker string            `json:"canonical_ticker,omitempty"` // 规范化标识
	MIC             string            `json:"mic,omitempty"`              // ISO 10383 MIC
	ProviderSymbols map[string]string `json:"provider_symbols,omitempty"` // provider -> symbol override
}

// providerSymbol 返回指定 Provider 的覆盖 symbol；为空表示使用默认市场映射。
func providerSymbol(asset AssetInfo, provider string) string {
	if len(asset.ProviderSymbols) == 0 {
		return ""
	}
	return strings.TrimSpace(asset.ProviderSymbols[strings.ToLower(strings.TrimSpace(provider))])
}

// providerSymbolCandidates 返回 Provider 覆盖 symbol 列表（支持逗号分隔多候选）。
func providerSymbolCandidates(asset AssetInfo, provider string) []string {
	raw := providerSymbol(asset, provider)
	if raw == "" {
		return nil
	}
	out := make([]string, 0, 2)
	seen := make(map[string]bool)
	for _, item := range strings.Split(raw, ",") {
		v := strings.TrimSpace(item)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// Quote 行情快照结果
type Quote struct {
	Code      string  `json:"code"`
	Name      string  `json:"name,omitempty"`
	Price     float64 `json:"price"`                // 最新价（证券）或当前参考净值（基金：估值优先）
	PrevClose float64 `json:"prev_close,omitempty"` // 昨收/昨日净值
	Nav       float64 `json:"nav,omitempty"`        // 官方单位净值（基金类，证券为 0）
	NavDate   string  `json:"nav_date,omitempty"`   // 官方净值日期 YYYY-MM-DD（基金类）
	Estimate  float64 `json:"estimate,omitempty"`   // 实时估算净值（基金类，0=暂无估值）
	Source    string  `json:"source"`               // official / estimated
}

// Provider 行情提供方接口
type Provider interface {
	// Name 数据源名称
	Name() string
	// Support 是否支持该标的
	Support(asset AssetInfo) bool
	// Fetch 拉取行情快照
	Fetch(ctx context.Context, asset AssetInfo) (*Quote, error)
}

// Registry 行情提供方注册表，按注册顺序匹配第一个支持的数据源。
// 内部持有独立的 HTTP 客户端：主客户端用于实时行情/净值，筛选客户端用于全市场快照，
// 两者拥有独立的断路器，避免筛选拉取失败影响持仓行情刷新。
type Registry struct {
	mu             sync.RWMutex
	httpClient     *pkgNet.HTTPClient // 主客户端：实时行情、K线、基金净值、汇率
	screenClient   *pkgNet.HTTPClient // 筛选专用：全市场快照（clist）
	fallbackClient *pkgNet.HTTPClient // 备用源专用：独立断路器，东财熔断时仍可请求腾讯
	providers      []Provider
	byName         map[string]Provider
	health         *marketdata.Registry
}

// NewRegistry 创建注册表并内置默认数据源。
// httpClient 为主客户端（可为 nil，内部创建默认配置）；筛选客户端自动创建独立断路器。
func NewRegistry(httpClient *pkgNet.HTTPClient) *Registry {
	defaultHeaders := map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Referer":    "https://quote.eastmoney.com/",
	}
	if httpClient == nil {
		cfg := pkgNet.DefaultHTTPConfigWithBreaker()
		cfg.Timeout = 15 * time.Second
		cfg.DefaultHeaders = defaultHeaders
		httpClient = pkgNet.NewHTTPClient(cfg)
	}
	// 筛选客户端：独立断路器（阈值更高，熔断不影响主客户端）
	screenCfg := pkgNet.DefaultHTTPConfigWithBreaker()
	screenCfg.Timeout = 30 * time.Second
	screenCfg.Breaker = pkgNet.NewCircuitBreaker(pkgNet.CircuitBreakerConfig{
		FailureThreshold: 10,
		SuccessThreshold: 2,
		Timeout:          60 * time.Second,
	})
	screenCfg.DefaultHeaders = defaultHeaders

	// 备用客户端：独立断路器，东财熔断时腾讯仍可请求。
	fallbackCfg := pkgNet.DefaultHTTPConfig()
	fallbackCfg.Timeout = 15 * time.Second
	fallbackCfg.DefaultHeaders = map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Referer":    "https://gu.qq.com/",
	}
	fallbackClient := pkgNet.NewHTTPClient(fallbackCfg)

	r := &Registry{
		httpClient:     httpClient,
		screenClient:   pkgNet.NewHTTPClient(screenCfg),
		fallbackClient: fallbackClient,
		byName:         make(map[string]Provider),
		health:         marketdata.NewRegistry(),
	}
	r.RegisterProvider(NewEastmoneyProvider(httpClient), 10, true)
	r.RegisterProvider(NewTencentProvider(fallbackClient), 20, true)
	r.RegisterProvider(NewFundProvider(httpClient), 30, true)
	return r
}

// NewRegistryWithConfig 创建注册表，筛选客户端断路器从 config 外部化配置读取
func NewRegistryWithConfig(httpClient *pkgNet.HTTPClient, cfg *config.Config) *Registry {
	defaultHeaders := map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Referer":    "https://quote.eastmoney.com/",
	}
	if httpClient == nil {
		cfg0 := pkgNet.DefaultHTTPConfigWithBreaker()
		cfg0.DefaultHeaders = defaultHeaders
		httpClient = pkgNet.NewHTTPClient(cfg0)
	}
	screenCfg := pkgNet.DefaultHTTPConfig()
	screenCfg.Timeout = 30 * time.Second
	screenCfg.DefaultHeaders = defaultHeaders
	sbrk := config.DefaultScreenBreakerConfig()
	if cfg != nil && cfg.Net.HTTP.ScreenBreaker.FailureThreshold > 0 {
		sbrk.FailureThreshold = cfg.Net.HTTP.ScreenBreaker.FailureThreshold
	}
	if cfg != nil && cfg.Net.HTTP.ScreenBreaker.SuccessThreshold > 0 {
		sbrk.SuccessThreshold = cfg.Net.HTTP.ScreenBreaker.SuccessThreshold
	}
	if cfg != nil && cfg.Net.HTTP.ScreenBreaker.Timeout > 0 {
		sbrk.Timeout = cfg.Net.HTTP.ScreenBreaker.Timeout
	}
	screenCfg.Breaker = pkgNet.NewCircuitBreaker(pkgNet.CircuitBreakerConfig{
		FailureThreshold: sbrk.FailureThreshold,
		SuccessThreshold: sbrk.SuccessThreshold,
		Timeout:          sbrk.Timeout,
	})

	// 备用客户端：独立断路器，东财熔断时腾讯仍可请求。
	fallbackCfg := pkgNet.DefaultHTTPConfig()
	fallbackCfg.Timeout = 15 * time.Second
	fallbackCfg.DefaultHeaders = map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
		"Referer":    "https://gu.qq.com/",
	}
	fallbackClient := pkgNet.NewHTTPClient(fallbackCfg)

	r := &Registry{
		httpClient:     httpClient,
		screenClient:   pkgNet.NewHTTPClient(screenCfg),
		fallbackClient: fallbackClient,
		byName:         make(map[string]Provider),
		health:         marketdata.NewRegistry(),
	}
	r.RegisterProvider(NewEastmoneyProvider(httpClient), 10, true)
	r.RegisterProvider(NewTencentProvider(fallbackClient), 20, true)
	r.RegisterProvider(NewFundProvider(httpClient), 30, true)
	return r
}

// Register 注册数据源（默认优先级 100、启用）。
func (r *Registry) Register(p Provider) {
	r.RegisterProvider(p, 100, true)
}

// RegisterProvider 注册数据源及其优先级/启用状态，由共享 marketdata 注册表管理独立断路器与健康状态。
func (r *Registry) RegisterProvider(p Provider, priority int, enabled bool) {
	if p == nil {
		return
	}
	r.mu.Lock()
	if r.byName == nil {
		r.byName = make(map[string]Provider)
	}
	if _, exists := r.byName[p.Name()]; !exists {
		r.providers = append(r.providers, p)
	} else {
		for i := range r.providers {
			if r.providers[i].Name() == p.Name() {
				r.providers[i] = p
				break
			}
		}
	}
	r.byName[p.Name()] = p
	if r.health == nil {
		r.health = marketdata.NewRegistry()
	}
	health := r.health
	r.mu.Unlock()
	health.Register(marketdata.ProviderSpec{
		Name: p.Name(), Kind: marketdata.KindQuote, Priority: priority, Enabled: enabled,
		FailureThreshold: 3, Cooldown: 30 * time.Second,
	})
}

// ProviderHealth 返回行情 Provider 优先级/启用状态/熔断与健康快照。
func (r *Registry) ProviderHealth() []marketdata.ProviderHealth {
	r.mu.RLock()
	health := r.health
	r.mu.RUnlock()
	if health == nil {
		return []marketdata.ProviderHealth{}
	}
	return health.List(marketdata.KindQuote)
}

// SetProviderEnabled 启用/禁用行情 Provider。
func (r *Registry) SetProviderEnabled(name string, enabled bool) bool {
	r.mu.RLock()
	health := r.health
	r.mu.RUnlock()
	if health == nil {
		return false
	}
	return health.SetEnabled(marketdata.KindQuote, name, enabled)
}

// SetProviderPriority 调整行情 Provider 优先级。
func (r *Registry) SetProviderPriority(name string, priority int) bool {
	r.mu.RLock()
	health := r.health
	r.mu.RUnlock()
	if health == nil {
		return false
	}
	return health.SetPriority(marketdata.KindQuote, name, priority)
}

// HTTP 暴露主 HTTP 客户端（实时行情、K线、基金净值、汇率复用）
func (r *Registry) HTTP() *pkgNet.HTTPClient {
	return r.httpClient
}

// ScreenHTTP 暴露筛选专用 HTTP 客户端（独立断路器，熔断不影响主客户端）
func (r *Registry) ScreenHTTP() *pkgNet.HTTPClient {
	return r.screenClient
}

// Fetch 按共享 marketdata 优先级/启用状态与独立断路器匹配数据源并拉取行情，失败自动 fallback。
func (r *Registry) Fetch(ctx context.Context, asset AssetInfo) (*Quote, error) {
	r.mu.RLock()
	health := r.health
	providers := make([]Provider, len(r.providers))
	copy(providers, r.providers)
	byName := make(map[string]Provider, len(r.byName))
	for name, p := range r.byName {
		byName[name] = p
	}
	r.mu.RUnlock()

	ordered := providers
	if health != nil {
		names := health.Ordered(marketdata.KindQuote)
		ordered = make([]Provider, 0, len(names))
		for _, name := range names {
			if p, ok := byName[name]; ok {
				ordered = append(ordered, p)
			}
		}
	}

	var lastErr error
	for _, p := range ordered {
		if !p.Support(asset) {
			continue
		}
		var quote *Quote
		var err error
		if health != nil {
			err = health.Execute(ctx, marketdata.KindQuote, p.Name(), func(c context.Context) error {
				got, ferr := p.Fetch(c, asset)
				if ferr != nil {
					return ferr
				}
				if got == nil || got.Price <= 0 {
					return fmt.Errorf("quote: %s 返回空行情", p.Name())
				}
				quote = got
				return nil
			})
		} else {
			quote, err = p.Fetch(ctx, asset)
			if err == nil && (quote == nil || quote.Price <= 0) {
				err = fmt.Errorf("quote: %s 返回空行情", p.Name())
			}
		}
		if err == nil && quote != nil && quote.Price > 0 {
			return quote, nil
		}
		if err != nil {
			lastErr = fmt.Errorf("quote: %s 拉取 %s.%s 失败: %w", p.Name(), asset.Market, asset.Code, err)
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("quote: 无可用数据源支持 %s.%s", asset.Market, asset.Code)
}
