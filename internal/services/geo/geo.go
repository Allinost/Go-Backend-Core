// Package geo 地图/导航基础服务。
//
// 设计目标：
//   - provider 可替换（默认高德），业务模块不直接依赖具体地图厂商；
//   - 无 Key / provider 失败时，距离与路线降级为 haversine 直线估算，不阻塞业务；
//   - 地理编码、POI、逆地理编码在没有 provider 时返回明确错误；
//   - 结果带 provider/source 字段，前端可区分真实路线与直线距离。
package geo

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 路线模式。
const (
	ModeDriving   = "driving"
	ModeWalking   = "walking"
	ModeBicycling = "bicycling"
)

// SourceFallback 无地图 provider 时的直线估算来源。
const SourceFallback = "fallback"

// ErrProviderUnavailable 未配置地图 provider。
var ErrProviderUnavailable = errors.New("geo: 地图 provider 未配置")

// Point 经纬度坐标（WGS84/GCJ02 由 provider 约定，默认高德 GCJ02）。
type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Valid 判断坐标范围是否合法。
func (p Point) Valid() bool {
	return p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180
}

// GeocodeResult 地理编码/逆地理编码结果。
type GeocodeResult struct {
	Address          string `json:"address"`
	FormattedAddress string `json:"formatted_address"`
	Province         string `json:"province,omitempty"`
	City             string `json:"city,omitempty"`
	District         string `json:"district,omitempty"`
	Street           string `json:"street,omitempty"`
	Level            string `json:"level,omitempty"`
	Location         Point  `json:"location"`
	Provider         string `json:"provider"`
}

// Place POI 搜索结果。
type Place struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	City     string `json:"city,omitempty"`
	District string `json:"district,omitempty"`
	Type     string `json:"type,omitempty"`
	Location Point  `json:"location"`
	Provider string `json:"provider"`
}

// Distance 单条距离结果。
type Distance struct {
	OriginIndex     int    `json:"origin_index"`
	DestIndex       int    `json:"dest_index"`
	DistanceMeters  int    `json:"distance_meters"`
	DurationSeconds int    `json:"duration_seconds"`
	Source          string `json:"source"`
}

// RouteStep 路线步骤。
type RouteStep struct {
	Instruction     string `json:"instruction"`
	DistanceMeters  int    `json:"distance_meters"`
	DurationSeconds int    `json:"duration_seconds"`
}

// Route 路线结果。
type Route struct {
	DistanceMeters  int         `json:"distance_meters"`
	DurationSeconds int         `json:"duration_seconds"`
	Mode            string      `json:"mode"`
	Source          string      `json:"source"`
	Steps           []RouteStep `json:"steps,omitempty"`
}

// Navigation 导航链接。
// Links 同时返回高德/百度/Apple/Google，前端可按平台或用户偏好选择。
type Navigation struct {
	Provider string            `json:"provider"`
	Platform string            `json:"platform"`
	URL      string            `json:"url"`
	Links    map[string]string `json:"links,omitempty"`
}

// Provider 地图服务商抽象。
type Provider interface {
	Name() string
	Geocode(ctx context.Context, address, city string) ([]GeocodeResult, error)
	ReverseGeocode(ctx context.Context, point Point) (*GeocodeResult, error)
	SearchPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error)
	Distance(ctx context.Context, origins []Point, destination Point, mode string) ([]Distance, error)
	Route(ctx context.Context, origin, destination Point, mode string) (*Route, error)
}

// Config 服务层配置。
type Config struct {
	Provider          string        // 仅用于展示
	DefaultCity       string        // 地理编码默认城市
	CacheTTL          time.Duration // 内存缓存 TTL，<=0 关闭
	DisableFallback   bool          // 关闭无 provider/失败降级
	DefaultCoordinate string        // gcj02/wgs84，仅展示与透传
	TileURL           string        // 自部署瓦片地址，前端底图可选
	Audit             func(AuditEvent)
}

// AuditEvent 一次地图操作的审计事件。
type AuditEvent struct {
	Provider  string    `json:"provider"`
	Operation string    `json:"operation"`
	Status    string    `json:"status"` // success/cache/fallback/error
	LatencyMS int       `json:"latency_ms"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// MetricsSnapshot 地图服务运行指标。
type MetricsSnapshot struct {
	Provider          string    `json:"provider"`
	StartedAt         time.Time `json:"started_at"`
	UptimeSeconds     int64     `json:"uptime_seconds"`
	GeocodeTotal      int64     `json:"geocode_total"`
	GeocodeCacheHits  int64     `json:"geocode_cache_hits"`
	ReverseTotal      int64     `json:"reverse_total"`
	ReverseCacheHits  int64     `json:"reverse_cache_hits"`
	POITotal          int64     `json:"poi_total"`
	POICacheHits      int64     `json:"poi_cache_hits"`
	DistanceTotal     int64     `json:"distance_total"`
	DistanceCacheHits int64     `json:"distance_cache_hits"`
	DistanceFallback  int64     `json:"distance_fallback"`
	RouteTotal        int64     `json:"route_total"`
	RouteCacheHits    int64     `json:"route_cache_hits"`
	RouteFallback     int64     `json:"route_fallback"`
	ProviderCalls     int64     `json:"provider_calls"`
	ProviderErrors    int64     `json:"provider_errors"`
}

type geoMetrics struct {
	started           time.Time
	geocodeTotal      atomic.Int64
	geocodeCacheHits  atomic.Int64
	reverseTotal      atomic.Int64
	reverseCacheHits  atomic.Int64
	poiTotal          atomic.Int64
	poiCacheHits      atomic.Int64
	distanceTotal     atomic.Int64
	distanceCacheHits atomic.Int64
	distanceFallback  atomic.Int64
	routeTotal        atomic.Int64
	routeCacheHits    atomic.Int64
	routeFallback     atomic.Int64
	providerCalls     atomic.Int64
	providerErrors    atomic.Int64
}

// Service 地图服务。
type Service struct {
	provider Provider
	cfg      Config
	cache    *ttlCache
	regions  *RegionStore
	metrics  *geoMetrics
	audit    func(AuditEvent)
}

// NewService 创建地图服务；provider 可为 nil（仅直线距离/导航链接可用）。
func NewService(provider Provider, cfg Config) *Service {
	cacheTTL := cfg.CacheTTL
	if cacheTTL < 0 {
		cacheTTL = 0
	}
	regions, _ := DefaultRegions()
	return &Service{
		provider: provider,
		cfg:      cfg,
		cache:    newTTLCache(cacheTTL),
		regions:  regions,
		metrics:  &geoMetrics{started: time.Now()},
		audit:    cfg.Audit,
	}
}

func (s *Service) emitAudit(operation, status string, start time.Time, err error) {
	if s.audit == nil {
		return
	}
	ev := AuditEvent{
		Provider:  s.ProviderName(),
		Operation: operation,
		Status:    status,
		LatencyMS: int(time.Since(start).Milliseconds()),
		CreatedAt: time.Now(),
	}
	if err != nil {
		ev.Error = err.Error()
	}
	s.audit(ev)
}

// Metrics 返回运行指标快照。
func (s *Service) Metrics() MetricsSnapshot {
	m := s.metrics
	if m == nil {
		return MetricsSnapshot{Provider: s.ProviderName()}
	}
	return MetricsSnapshot{
		Provider:          s.ProviderName(),
		StartedAt:         m.started,
		UptimeSeconds:     int64(time.Since(m.started).Seconds()),
		GeocodeTotal:      m.geocodeTotal.Load(),
		GeocodeCacheHits:  m.geocodeCacheHits.Load(),
		ReverseTotal:      m.reverseTotal.Load(),
		ReverseCacheHits:  m.reverseCacheHits.Load(),
		POITotal:          m.poiTotal.Load(),
		POICacheHits:      m.poiCacheHits.Load(),
		DistanceTotal:     m.distanceTotal.Load(),
		DistanceCacheHits: m.distanceCacheHits.Load(),
		DistanceFallback:  m.distanceFallback.Load(),
		RouteTotal:        m.routeTotal.Load(),
		RouteCacheHits:    m.routeCacheHits.Load(),
		RouteFallback:     m.routeFallback.Load(),
		ProviderCalls:     m.providerCalls.Load(),
		ProviderErrors:    m.providerErrors.Load(),
	}
}

// Regions 返回指定父级下的行政区划；离线数据，不调用地图 API。
func (s *Service) Regions(parent string) []Region {
	if s.regions == nil {
		return nil
	}
	return s.regions.Regions(parent)
}

// RegionName 返回行政区划名称。
func (s *Service) RegionName(code string) string {
	if s.regions == nil {
		return ""
	}
	return s.regions.Name(code)
}

// ProviderName 返回当前 provider 名称；未配置返回 fallback。
func (s *Service) ProviderName() string {
	if s.provider == nil {
		return SourceFallback
	}
	return s.provider.Name()
}

// Config 返回服务配置副本。
func (s *Service) Config() Config { return s.cfg }

// Geocode 地址转坐标。
func (s *Service) Geocode(ctx context.Context, address, city string) ([]GeocodeResult, error) {
	start := time.Now()
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, errors.New("geo: 地址不能为空")
	}
	if city == "" {
		city = s.cfg.DefaultCity
	}
	s.metrics.geocodeTotal.Add(1)
	key := cacheKey("geocode", address, city)
	if v, ok := s.cache.get(key); ok {
		s.metrics.geocodeCacheHits.Add(1)
		s.emitAudit("geocode", "cache", start, nil)
		return v.([]GeocodeResult), nil
	}
	if s.provider == nil {
		s.emitAudit("geocode", "error", start, ErrProviderUnavailable)
		return nil, ErrProviderUnavailable
	}
	s.metrics.providerCalls.Add(1)
	items, err := s.provider.Geocode(ctx, address, city)
	if err != nil {
		s.metrics.providerErrors.Add(1)
		s.emitAudit("geocode", "error", start, err)
		return nil, err
	}
	s.cache.set(key, items)
	s.emitAudit("geocode", "success", start, nil)
	return items, nil
}

// ReverseGeocode 坐标转地址。
func (s *Service) ReverseGeocode(ctx context.Context, point Point) (*GeocodeResult, error) {
	start := time.Now()
	if !point.Valid() {
		return nil, errors.New("geo: 坐标不合法")
	}
	s.metrics.reverseTotal.Add(1)
	key := cacheKey("reverse", formatPoint(point))
	if v, ok := s.cache.get(key); ok {
		s.metrics.reverseCacheHits.Add(1)
		s.emitAudit("reverse", "cache", start, nil)
		return v.(*GeocodeResult), nil
	}
	if s.provider == nil {
		s.emitAudit("reverse", "error", start, ErrProviderUnavailable)
		return nil, ErrProviderUnavailable
	}
	s.metrics.providerCalls.Add(1)
	item, err := s.provider.ReverseGeocode(ctx, point)
	if err != nil {
		s.metrics.providerErrors.Add(1)
		s.emitAudit("reverse", "error", start, err)
		return nil, err
	}
	s.cache.set(key, item)
	s.emitAudit("reverse", "success", start, nil)
	return item, nil
}

// SearchPOI 搜索地点。
func (s *Service) SearchPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error) {
	start := time.Now()
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("geo: 搜索关键词不能为空")
	}
	if city == "" {
		city = s.cfg.DefaultCity
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	s.metrics.poiTotal.Add(1)
	key := cacheKey("poi", keyword, city, strconv.Itoa(limit))
	if v, ok := s.cache.get(key); ok {
		s.metrics.poiCacheHits.Add(1)
		s.emitAudit("poi", "cache", start, nil)
		return v.([]Place), nil
	}
	if s.provider == nil {
		s.emitAudit("poi", "error", start, ErrProviderUnavailable)
		return nil, ErrProviderUnavailable
	}
	s.metrics.providerCalls.Add(1)
	items, err := s.provider.SearchPOI(ctx, keyword, city, limit)
	if err != nil {
		s.metrics.providerErrors.Add(1)
		s.emitAudit("poi", "error", start, err)
		return nil, err
	}
	s.cache.set(key, items)
	s.emitAudit("poi", "success", start, nil)
	return items, nil
}

// Distance 计算多个起点到一个终点的距离；provider 失败且允许降级时使用 haversine。
func (s *Service) Distance(ctx context.Context, origins []Point, destination Point, mode string) ([]Distance, error) {
	start := time.Now()
	if len(origins) == 0 {
		return nil, errors.New("geo: 起点不能为空")
	}
	if !destination.Valid() {
		return nil, errors.New("geo: 终点坐标不合法")
	}
	for _, origin := range origins {
		if !origin.Valid() {
			return nil, errors.New("geo: 起点坐标不合法")
		}
	}
	mode = normalizeMode(mode)
	s.metrics.distanceTotal.Add(1)
	key := cacheKey("distance", formatPoints(origins), formatPoint(destination), mode)
	if v, ok := s.cache.get(key); ok {
		s.metrics.distanceCacheHits.Add(1)
		s.emitAudit("distance", "cache", start, nil)
		return v.([]Distance), nil
	}
	if s.provider != nil {
		s.metrics.providerCalls.Add(1)
		items, err := s.provider.Distance(ctx, origins, destination, mode)
		if err == nil && len(items) > 0 {
			s.cache.set(key, items)
			s.emitAudit("distance", "success", start, nil)
			return items, nil
		}
		if err != nil {
			s.metrics.providerErrors.Add(1)
		}
		if s.cfg.DisableFallback {
			if err != nil {
				s.emitAudit("distance", "error", start, err)
				return nil, err
			}
			err = errors.New("geo: 距离服务返回空结果")
			s.emitAudit("distance", "error", start, err)
			return nil, err
		}
	}
	if s.cfg.DisableFallback {
		s.emitAudit("distance", "error", start, ErrProviderUnavailable)
		return nil, ErrProviderUnavailable
	}
	s.metrics.distanceFallback.Add(1)
	s.emitAudit("distance", "fallback", start, nil)
	items := make([]Distance, 0, len(origins))
	for i, origin := range origins {
		meters := int(math.Round(HaversineMeters(origin, destination)))
		items = append(items, Distance{
			OriginIndex:     i,
			DestIndex:       0,
			DistanceMeters:  meters,
			DurationSeconds: estimateDurationSeconds(meters, mode),
			Source:          SourceFallback,
		})
	}
	s.cache.set(key, items)
	return items, nil
}

// Route 路线规划；provider 失败且允许降级时返回直线估算。
func (s *Service) Route(ctx context.Context, origin, destination Point, mode string) (*Route, error) {
	start := time.Now()
	if !origin.Valid() || !destination.Valid() {
		return nil, errors.New("geo: 坐标不合法")
	}
	mode = normalizeMode(mode)
	s.metrics.routeTotal.Add(1)
	key := cacheKey("route", formatPoint(origin), formatPoint(destination), mode)
	if v, ok := s.cache.get(key); ok {
		s.metrics.routeCacheHits.Add(1)
		s.emitAudit("route", "cache", start, nil)
		return v.(*Route), nil
	}
	if s.provider != nil {
		s.metrics.providerCalls.Add(1)
		item, err := s.provider.Route(ctx, origin, destination, mode)
		if err == nil && item != nil {
			s.cache.set(key, item)
			s.emitAudit("route", "success", start, nil)
			return item, nil
		}
		if err != nil {
			s.metrics.providerErrors.Add(1)
		}
		if s.cfg.DisableFallback {
			if err != nil {
				s.emitAudit("route", "error", start, err)
				return nil, err
			}
			err = errors.New("geo: 路线服务返回空结果")
			s.emitAudit("route", "error", start, err)
			return nil, err
		}
	}
	if s.cfg.DisableFallback {
		s.emitAudit("route", "error", start, ErrProviderUnavailable)
		return nil, ErrProviderUnavailable
	}
	s.metrics.routeFallback.Add(1)
	s.emitAudit("route", "fallback", start, nil)
	meters := int(math.Round(HaversineMeters(origin, destination)))
	item := &Route{
		DistanceMeters:  meters,
		DurationSeconds: estimateDurationSeconds(meters, mode),
		Mode:            mode,
		Source:          SourceFallback,
		Steps: []RouteStep{{
			Instruction:     "直线估算（未配置地图 provider 或路线服务不可用）",
			DistanceMeters:  meters,
			DurationSeconds: estimateDurationSeconds(meters, mode),
		}},
	}
	s.cache.set(key, item)
	return item, nil
}

// NavigationURL 生成坐标导航链接，不依赖 provider Key。
// 同时返回高德/百度/Apple/Google 链接，platform 为空时默认高德。
func (s *Service) NavigationURL(origin *Point, destination Point, name, mode, platform string) (*Navigation, error) {
	if !destination.Valid() {
		return nil, errors.New("geo: 终点坐标不合法")
	}
	label := strings.TrimSpace(name)
	if label == "" {
		label = "目的地"
	}
	mode = normalizeMode(mode)
	const source = "go-backend-core"
	to := formatPoint(destination)
	toBaidu := formatPointBaidu(destination)
	links := map[string]string{
		"amap":   fmt.Sprintf("https://uri.amap.com/marker?position=%s&name=%s&src=%s&coordinate=gaode&callnative=0", to, url.QueryEscape(label), source),
		"baidu":  fmt.Sprintf("https://api.map.baidu.com/marker?location=%s&title=%s&content=%s&output=html&src=%s", toBaidu, url.QueryEscape(label), url.QueryEscape(label), source),
		"apple":  fmt.Sprintf("https://maps.apple.com/?q=%s", url.QueryEscape(label)),
		"google": fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%s", url.QueryEscape(label)),
	}
	if origin != nil && origin.Valid() {
		from := formatPoint(*origin)
		fromBaidu := formatPointBaidu(*origin)
		links["amap"] = fmt.Sprintf(
			"https://uri.amap.com/navigation?from=%s&to=%s&mode=%s&policy=1&src=%s&coordinate=gaode&callnative=0",
			from, to, amapNavigationMode(mode), source,
		)
		links["baidu"] = fmt.Sprintf(
			"https://api.map.baidu.com/direction?origin=%s&destination=%s&mode=driving&output=html&src=%s",
			fromBaidu, toBaidu, source,
		)
		links["apple"] = fmt.Sprintf("https://maps.apple.com/?saddr=%s&daddr=%s", from, to)
		links["google"] = fmt.Sprintf("https://www.google.com/maps/dir/?api=1&origin=%s&destination=%s", from, to)
	}
	return selectNavigation(links, platform), nil
}

// NavigationByAddress 只有行政区划/地址、没有坐标时的导航链接。
// 适用于默认不调用地图 API 的降级模式：按区域筛选 + 点击跳转手机/电脑导航软件。
func (s *Service) NavigationByAddress(address, city, name, platform string) (*Navigation, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, errors.New("geo: 地址不能为空")
	}
	label := strings.TrimSpace(name)
	if label == "" {
		label = address
	}
	const source = "go-backend-core"
	query := address
	if city != "" && !strings.Contains(address, city) {
		query = city + address
	}
	links := map[string]string{
		"amap":   fmt.Sprintf("https://uri.amap.com/search?keyword=%s&src=%s", url.QueryEscape(query), source),
		"baidu":  fmt.Sprintf("https://api.map.baidu.com/geocoder?address=%s&output=html&src=%s", url.QueryEscape(query), source),
		"apple":  fmt.Sprintf("https://maps.apple.com/?q=%s", url.QueryEscape(query)),
		"google": fmt.Sprintf("https://www.google.com/maps/search/?api=1&query=%s", url.QueryEscape(query)),
	}
	return selectNavigation(links, platform), nil
}

func selectNavigation(links map[string]string, platform string) *Navigation {
	platform = strings.ToLower(strings.TrimSpace(platform))
	if platform == "" || platform == "auto" {
		platform = "amap"
	}
	urlStr, ok := links[platform]
	if !ok {
		platform = "amap"
		urlStr = links[platform]
	}
	return &Navigation{Provider: "amap", Platform: platform, URL: urlStr, Links: links}
}

// HaversineMeters 计算两点球面距离（米）。
func HaversineMeters(a, b Point) float64 {
	const earthRadius = 6371000.0
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadius * math.Asin(math.Sqrt(h))
}

func normalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeWalking, "walk", "foot":
		return ModeWalking
	case ModeBicycling, "bike", "cycling", "ride":
		return ModeBicycling
	default:
		return ModeDriving
	}
}

func estimateDurationSeconds(meters int, mode string) int {
	if meters <= 0 {
		return 0
	}
	speed := 11.1 // driving ~40km/h
	switch mode {
	case ModeWalking:
		speed = 1.4
	case ModeBicycling:
		speed = 4.2
	}
	seconds := int(math.Round(float64(meters) / speed))
	if seconds < 1 {
		seconds = 1
	}
	return seconds
}

func amapNavigationMode(mode string) string {
	switch mode {
	case ModeWalking:
		return "walk"
	case ModeBicycling:
		return "ride"
	default:
		return "car"
	}
}

func formatPoint(p Point) string {
	return strconv.FormatFloat(p.Lng, 'f', 6, 64) + "," + strconv.FormatFloat(p.Lat, 'f', 6, 64)
}

// formatPointBaidu 百度地图链接使用 lat,lng。
func formatPointBaidu(p Point) string {
	return strconv.FormatFloat(p.Lat, 'f', 6, 64) + "," + strconv.FormatFloat(p.Lng, 'f', 6, 64)
}

func formatPoints(points []Point) string {
	parts := make([]string, 0, len(points))
	for _, p := range points {
		parts = append(parts, formatPoint(p))
	}
	return strings.Join(parts, "|")
}

func cacheKey(parts ...string) string {
	return strings.Join(parts, "\x00")
}

type cacheEntry struct {
	value  any
	expire time.Time
}

type ttlCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]cacheEntry
}

func newTTLCache(ttl time.Duration) *ttlCache {
	return &ttlCache{ttl: ttl, entries: make(map[string]cacheEntry)}
}

func (c *ttlCache) get(key string) (any, bool) {
	if c.ttl <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expire) {
		delete(c.entries, key)
		return nil, false
	}
	return entry.value, true
}

func (c *ttlCache) set(key string, value any) {
	if c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) > 2048 {
		now := time.Now()
		for k, entry := range c.entries {
			if now.After(entry.expire) {
				delete(c.entries, k)
			}
		}
	}
	c.entries[key] = cacheEntry{value: value, expire: time.Now().Add(c.ttl)}
}
