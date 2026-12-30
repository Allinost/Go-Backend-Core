package ia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/zzz/ia/quote"
)

const (
	screenSnapshotFileVersion = 1

	screenSourceLive          = "live"
	screenSourceFileCache     = "file_cache"
	screenSourceMemoryCache   = "memory_cache"
	screenSourceDegradedEmpty = "degraded_empty"

	screenFallbackUpstreamFailed   = "upstream_failed"
	screenFallbackCooldown         = "cooldown_active"
	screenFallbackProviderDisabled = "provider_disabled"
	screenFallbackNoProvider       = "no_provider"
	screenFallbackStaleExpired     = "stale_expired"
)

// ScreenSnapshotMeta 全市场筛选快照来源与降级标记（随筛选响应返回）。
type ScreenSnapshotMeta struct {
	Provider       string  `json:"provider,omitempty"`
	Source         string  `json:"source,omitempty"`
	Stale          bool    `json:"stale"`
	Degraded       bool    `json:"degraded,omitempty"`
	AgeSeconds     float64 `json:"age_seconds"`
	FetchedAt      string  `json:"fetched_at,omitempty"`
	FallbackReason string  `json:"fallback_reason,omitempty"`
}

// ScreenSnapshotCounters 快照缓存运行计数（供状态接口观测，防日志风暴）。
type ScreenSnapshotCounters struct {
	Requests      uint64 `json:"requests"`
	LiveSuccess   uint64 `json:"live_success"`
	LiveFailures  uint64 `json:"live_failures"`
	CacheHits     uint64 `json:"cache_hits"`
	StaleServed   uint64 `json:"stale_served"`
	DegradedEmpty uint64 `json:"degraded_empty"`
	CooldownSkips uint64 `json:"cooldown_skips"`
}

// ScreenSnapshotStatus 快照缓存当前状态与计数。
type ScreenSnapshotStatus struct {
	Provider         string                 `json:"provider,omitempty"`
	Source           string                 `json:"source"`
	Stale            bool                   `json:"stale"`
	Degraded         bool                   `json:"degraded"`
	FetchedAt        string                 `json:"fetched_at,omitempty"`
	AgeSeconds       float64                `json:"age_seconds"`
	FallbackReason   string                 `json:"fallback_reason,omitempty"`
	Rows             int                    `json:"rows"`
	Pages            int                    `json:"pages"`
	LastError        string                 `json:"last_error,omitempty"`
	LastErrorAt      string                 `json:"last_error_at,omitempty"`
	CooldownUntil    string                 `json:"cooldown_until,omitempty"`
	EastmoneyEnabled bool                   `json:"eastmoney_enabled"`
	Providers        []string               `json:"providers"`
	TTLSeconds       float64                `json:"ttl_seconds"`
	StaleTTLSeconds  float64                `json:"stale_ttl_seconds"`
	Counters         ScreenSnapshotCounters `json:"counters"`
}

type persistedScreenSnapshot struct {
	Version   int               `json:"version"`
	Provider  string            `json:"provider"`
	Pages     int               `json:"pages"`
	FetchedAt time.Time         `json:"fetched_at"`
	Rows      []quote.ScreenRow `json:"rows"`
}

type screenSnapshotResult struct {
	Rows  []quote.ScreenRow
	Pages int
	Meta  ScreenSnapshotMeta
}

// screenSnapshotCache 全市场筛选快照 last-good 缓存：
//   - 新鲜内存/文件缓存命中直接复用（TTL）
//   - 上游成功刷新内存并原子写本地文件（容器 data 卷持久化）
//   - 上游失败优先使用内存/文件 last-good（stale_ttl 内），标记 stale/degraded
//   - 无可用快照时返回清晰 degraded_empty 结果，不阻塞启动
//   - 失败冷却 + refreshMu 串行刷新，避免并发打爆上游或日志风暴
type screenSnapshotCache struct {
	cfg       config.IAScreenConfig
	providers []quote.ScreenProvider
	byName    map[string]quote.ScreenProvider

	mu             sync.RWMutex
	data           []quote.ScreenRow
	pages          int
	fetchedAt      time.Time
	provider       string
	source         string
	lastFailureAt  time.Time
	lastFailureErr string
	lastFailSource string
	counters       ScreenSnapshotCounters

	refreshMu sync.Mutex
	now       func() time.Time
}

func newScreenSnapshotCache(cfg config.IAScreenConfig, providers ...quote.ScreenProvider) *screenSnapshotCache {
	cfg = cfg.WithDefaults()
	c := &screenSnapshotCache{
		cfg:    cfg,
		byName: make(map[string]quote.ScreenProvider),
		now:    time.Now,
		source: screenSourceDegradedEmpty,
	}
	for _, p := range providers {
		if p == nil {
			continue
		}
		name := strings.TrimSpace(p.Name())
		if name == "" {
			continue
		}
		c.providers = append(c.providers, p)
		c.byName[name] = p
	}
	c.loadPersisted()
	return c
}

// loadPersisted 启动时加载本地 last-good 快照；文件缺失/损坏/过期仅忽略，不阻塞启动。
func (c *screenSnapshotCache) loadPersisted() {
	path := strings.TrimSpace(c.cfg.CacheFile)
	if path == "" {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			logger.Warn().Err(err).Str("cache_file", path).Str("fallback_reason", "cache_file_unreadable").
				Msg("zzz-ia: 读取快照缓存文件失败，忽略本地 last-good")
		}
		return
	}
	var snap persistedScreenSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil || snap.Version != screenSnapshotFileVersion || len(snap.Rows) == 0 || snap.FetchedAt.IsZero() {
		logger.Warn().Str("cache_file", path).Str("fallback_reason", "cache_file_invalid").
			Msg("zzz-ia: 快照缓存文件格式无效，忽略本地 last-good")
		return
	}
	age := c.now().Sub(snap.FetchedAt)
	if age < 0 {
		age = 0
	}
	if age > c.cfg.StaleTTL {
		logger.Info().Str("cache_file", path).Str("provider", snap.Provider).Bool("stale", true).
			Dur("age", age).Str("fallback_reason", screenFallbackStaleExpired).
			Msg("zzz-ia: 本地快照缓存已超过 stale_ttl，忽略")
		return
	}
	c.mu.Lock()
	c.data = snap.Rows
	c.pages = snap.Pages
	c.fetchedAt = snap.FetchedAt
	c.provider = snap.Provider
	c.source = screenSourceFileCache
	c.mu.Unlock()
	logger.Info().Str("cache_file", path).Str("provider", snap.Provider).Str("source", screenSourceFileCache).
		Bool("stale", age > c.cfg.TTL).Dur("age", age).Int("rows", len(snap.Rows)).
		Msg("zzz-ia: 已加载本地 last-good 快照缓存")
}

func (c *screenSnapshotCache) orderedProviders() []quote.ScreenProvider {
	out := make([]quote.ScreenProvider, 0, len(c.providers))
	seen := make(map[string]bool)
	for _, raw := range c.cfg.Providers {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || seen[name] {
			continue
		}
		if name == "eastmoney" && !c.cfg.EastmoneyEnabledValue() {
			continue
		}
		p, ok := c.byName[name]
		if !ok {
			continue
		}
		seen[name] = true
		out = append(out, p)
	}
	return out
}

func (c *screenSnapshotCache) providerEnabledList() []string {
	out := make([]string, 0, len(c.cfg.Providers))
	for _, raw := range c.cfg.Providers {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			continue
		}
		if name == "eastmoney" && !c.cfg.EastmoneyEnabledValue() {
			continue
		}
		if _, ok := c.byName[name]; ok {
			out = append(out, name)
		}
	}
	return out
}

func (c *screenSnapshotCache) freshResult(requiredPages int) (screenSnapshotResult, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.data) == 0 || c.fetchedAt.IsZero() {
		return screenSnapshotResult{}, false
	}
	now := c.now()
	age := now.Sub(c.fetchedAt)
	if age < 0 {
		age = 0
	}
	if age > c.cfg.TTL {
		return screenSnapshotResult{}, false
	}
	if requiredPages > 0 && c.pages < requiredPages {
		return screenSnapshotResult{}, false
	}
	meta := ScreenSnapshotMeta{
		Provider:   c.provider,
		Source:     c.source,
		Stale:      false,
		Degraded:   false,
		AgeSeconds: age.Seconds(),
		FetchedAt:  c.fetchedAt.Format(time.RFC3339),
	}
	return screenSnapshotResult{Rows: cloneScreenRows(c.data), Pages: c.pages, Meta: meta}, true
}

func (c *screenSnapshotCache) resolve(ctx context.Context, requiredPages int) (screenSnapshotResult, error) {
	if requiredPages <= 0 {
		requiredPages = 1
	}
	c.mu.Lock()
	c.counters.Requests++
	c.mu.Unlock()

	if res, ok := c.freshResult(requiredPages); ok {
		c.mu.Lock()
		c.counters.CacheHits++
		c.mu.Unlock()
		return res, nil
	}

	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()

	// 双重检查：等待刷新锁期间其它调用可能已刷新。
	if res, ok := c.freshResult(requiredPages); ok {
		c.mu.Lock()
		c.counters.CacheHits++
		c.mu.Unlock()
		return res, nil
	}

	now := c.now()
	c.mu.RLock()
	lastFailureAt := c.lastFailureAt
	lastFailureErr := c.lastFailureErr
	lastFailSource := c.lastFailSource
	c.mu.RUnlock()
	if !lastFailureAt.IsZero() && c.cfg.FailureCooldown > 0 {
		elapsed := now.Sub(lastFailureAt)
		if elapsed >= 0 && elapsed < c.cfg.FailureCooldown {
			c.mu.Lock()
			c.counters.CooldownSkips++
			c.mu.Unlock()
			var cause error
			if lastFailureErr != "" {
				cause = errors.New(lastFailureErr)
			}
			return c.fallbackResult(now, lastFailSource, screenFallbackCooldown, cause)
		}
	}

	providers := c.orderedProviders()
	if len(providers) == 0 {
		reason := screenFallbackNoProvider
		if !c.cfg.EastmoneyEnabledValue() {
			reason = screenFallbackProviderDisabled
		}
		return c.fallbackResult(now, "", reason, errors.New("screen snapshot: 未启用可用数据源"))
	}

	var lastErr error
	var lastProvider string
	for _, p := range providers {
		rows, err := p.FetchSnapshot(ctx, requiredPages)
		if err == nil && len(rows) > 0 {
			c.storeLive(rows, requiredPages, p.Name(), now)
			c.persist(rows, requiredPages, p.Name(), now)
			return screenSnapshotResult{
				Rows:  cloneScreenRows(rows),
				Pages: requiredPages,
				Meta: ScreenSnapshotMeta{
					Provider:   p.Name(),
					Source:     screenSourceLive,
					AgeSeconds: 0,
					FetchedAt:  now.Format(time.RFC3339),
				},
			}, nil
		}
		if err == nil {
			err = fmt.Errorf("screen snapshot: provider %s 返回空快照", p.Name())
		}
		lastErr = err
		lastProvider = p.Name()
		if ctx.Err() != nil {
			break
		}
	}

	c.recordFailure(lastProvider, lastErr, now)
	hasStale, staleAge := c.staleAvailable(now)
	logger.Warn().Err(lastErr).Str("provider", lastProvider).Str("fallback_reason", screenFallbackUpstreamFailed).
		Bool("stale", hasStale).Dur("age", staleAge).Msg("zzz-ia: 快照源拉取失败，尝试降级到 last-good 缓存")
	return c.fallbackResult(now, lastProvider, screenFallbackUpstreamFailed, lastErr)
}

func (c *screenSnapshotCache) fallbackResult(now time.Time, failedProvider, reason string, cause error) (screenSnapshotResult, error) {
	c.mu.RLock()
	data := c.data
	pages := c.pages
	fetchedAt := c.fetchedAt
	provider := c.provider
	source := c.source
	c.mu.RUnlock()

	if len(data) > 0 && !fetchedAt.IsZero() {
		age := now.Sub(fetchedAt)
		if age < 0 {
			age = 0
		}
		if age <= c.cfg.StaleTTL {
			c.mu.Lock()
			c.counters.StaleServed++
			c.mu.Unlock()
			staleSource := screenSourceMemoryCache
			if source == screenSourceFileCache {
				staleSource = screenSourceFileCache
			}
			if provider == "" {
				provider = failedProvider
			}
			meta := ScreenSnapshotMeta{
				Provider:       provider,
				Source:         staleSource,
				Stale:          true,
				Degraded:       true,
				AgeSeconds:     age.Seconds(),
				FetchedAt:      fetchedAt.Format(time.RFC3339),
				FallbackReason: reason,
			}
			return screenSnapshotResult{Rows: cloneScreenRows(data), Pages: pages, Meta: meta}, nil
		}
		reason = screenFallbackStaleExpired
	}

	c.mu.Lock()
	c.counters.DegradedEmpty++
	c.mu.Unlock()
	meta := ScreenSnapshotMeta{
		Provider:       failedProvider,
		Source:         screenSourceDegradedEmpty,
		Stale:          false,
		Degraded:       true,
		FallbackReason: reason,
	}
	if cause == nil {
		cause = errors.New("screen snapshot unavailable: " + reason)
	}
	return screenSnapshotResult{Meta: meta}, fmt.Errorf("screen snapshot 降级为空（%s）: %w", reason, cause)
}

func (c *screenSnapshotCache) storeLive(rows []quote.ScreenRow, pages int, provider string, at time.Time) {
	c.mu.Lock()
	c.data = cloneScreenRows(rows)
	c.pages = pages
	c.fetchedAt = at
	c.provider = provider
	c.source = screenSourceLive
	c.lastFailureAt = time.Time{}
	c.lastFailureErr = ""
	c.lastFailSource = ""
	c.counters.LiveSuccess++
	c.mu.Unlock()
	logger.Info().Str("provider", provider).Str("source", screenSourceLive).
		Bool("stale", false).Dur("age", 0).Int("rows", len(rows)).Int("pages", pages).
		Msg("zzz-ia: 全市场快照已刷新并写入缓存")
}

func (c *screenSnapshotCache) persist(rows []quote.ScreenRow, pages int, provider string, fetchedAt time.Time) {
	path := strings.TrimSpace(c.cfg.CacheFile)
	if path == "" {
		return
	}
	payload, err := json.Marshal(persistedScreenSnapshot{
		Version:   screenSnapshotFileVersion,
		Provider:  provider,
		Pages:     pages,
		FetchedAt: fetchedAt,
		Rows:      rows,
	})
	if err != nil {
		logger.Warn().Err(err).Str("provider", provider).Msg("zzz-ia: 序列化快照缓存失败")
		return
	}
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			logger.Warn().Err(err).Str("cache_file", path).Msg("zzz-ia: 创建快照缓存目录失败")
			return
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		logger.Warn().Err(err).Str("cache_file", path).Msg("zzz-ia: 写入快照缓存临时文件失败")
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		logger.Warn().Err(err).Str("cache_file", path).Msg("zzz-ia: 原子替换快照缓存文件失败")
	}
}

func (c *screenSnapshotCache) recordFailure(provider string, err error, at time.Time) {
	c.mu.Lock()
	c.lastFailureAt = at
	c.lastFailSource = provider
	if err != nil {
		c.lastFailureErr = err.Error()
	} else {
		c.lastFailureErr = "unknown error"
	}
	c.counters.LiveFailures++
	c.mu.Unlock()
}

func (c *screenSnapshotCache) staleAvailable(now time.Time) (bool, time.Duration) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.data) == 0 || c.fetchedAt.IsZero() {
		return false, 0
	}
	age := now.Sub(c.fetchedAt)
	if age < 0 {
		age = 0
	}
	return age <= c.cfg.StaleTTL, age
}

// Status 返回当前快照缓存状态与计数（不触发外部请求）。
func (c *screenSnapshotCache) Status() ScreenSnapshotStatus {
	now := c.now()
	c.mu.RLock()
	defer c.mu.RUnlock()
	status := ScreenSnapshotStatus{
		Provider:         c.provider,
		Source:           c.source,
		Rows:             len(c.data),
		Pages:            c.pages,
		LastError:        c.lastFailureErr,
		EastmoneyEnabled: c.cfg.EastmoneyEnabledValue(),
		Providers:        c.providerEnabledList(),
		TTLSeconds:       c.cfg.TTL.Seconds(),
		StaleTTLSeconds:  c.cfg.StaleTTL.Seconds(),
		Counters:         c.counters,
	}
	if len(c.data) == 0 {
		status.Source = screenSourceDegradedEmpty
		status.Degraded = true
		if status.LastError != "" {
			status.FallbackReason = screenFallbackUpstreamFailed
		}
	} else if !c.fetchedAt.IsZero() {
		age := now.Sub(c.fetchedAt)
		if age < 0 {
			age = 0
		}
		status.AgeSeconds = age.Seconds()
		status.FetchedAt = c.fetchedAt.Format(time.RFC3339)
		if age > c.cfg.TTL {
			status.Stale = true
			status.Degraded = true
		}
		if age > c.cfg.StaleTTL {
			status.Stale = true
			status.Degraded = true
			status.Source = screenSourceDegradedEmpty
			status.FallbackReason = screenFallbackStaleExpired
		}
	}
	if !c.lastFailureAt.IsZero() {
		status.LastErrorAt = c.lastFailureAt.Format(time.RFC3339)
		if c.cfg.FailureCooldown > 0 {
			until := c.lastFailureAt.Add(c.cfg.FailureCooldown)
			if now.Before(until) {
				status.CooldownUntil = until.Format(time.RFC3339)
			}
		}
	}
	return status
}

// warmScreenCache 预热快照缓存，模块启动时异步调用，避免首次请求冷启动失败。
// 无可用缓存且上游失败时返回降级结果（不阻塞启动、不输出 error 风暴）。
func warmScreenCache(ctx context.Context, cache *screenSnapshotCache) screenSnapshotResult {
	if cache == nil {
		return screenSnapshotResult{Meta: ScreenSnapshotMeta{Source: screenSourceDegradedEmpty, Degraded: true, FallbackReason: "cache_not_configured"}}
	}
	snapCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := cache.resolve(snapCtx, cache.cfg.WarmPages)
	logEvent := logger.Info()
	msg := "zzz-ia: 快照缓存预热完成"
	if err != nil || res.Meta.Degraded || res.Meta.Stale {
		logEvent = logger.Warn()
		msg = "zzz-ia: 快照缓存预热降级"
	}
	event := logEvent.
		Str("provider", res.Meta.Provider).
		Str("source", res.Meta.Source).
		Bool("stale", res.Meta.Stale).
		Float64("age_seconds", res.Meta.AgeSeconds).
		Str("fallback_reason", res.Meta.FallbackReason).
		Int("rows", len(res.Rows))
	if err != nil {
		event = event.Err(err)
	}
	event.Msg(msg)
	return res
}

// AttachScreenSnapshotCache 注入全市场筛选快照缓存（模块初始化时调用）。
func (s *Service) AttachScreenSnapshotCache(c *screenSnapshotCache) {
	s.screenCacheMu.Lock()
	s.screenCache = c
	s.screenCacheMu.Unlock()
}

func (s *Service) getScreenSnapshotCache() *screenSnapshotCache {
	s.screenCacheMu.RLock()
	c := s.screenCache
	s.screenCacheMu.RUnlock()
	if c != nil {
		return c
	}
	if s.quotes == nil {
		return nil
	}
	s.screenCacheMu.Lock()
	defer s.screenCacheMu.Unlock()
	if s.screenCache == nil {
		s.screenCache = newScreenSnapshotCache(config.IAScreenConfig{}, quote.NewEastmoneyScreenProvider(s.quotes.ScreenHTTP()))
	}
	return s.screenCache
}

func cloneScreenRows(rows []quote.ScreenRow) []quote.ScreenRow {
	if rows == nil {
		return nil
	}
	out := make([]quote.ScreenRow, len(rows))
	copy(out, rows)
	return out
}
