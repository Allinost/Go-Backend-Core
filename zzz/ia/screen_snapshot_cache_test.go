package ia

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/zzz/ia/quote"
	"github.com/stretchr/testify/require"
)

type fakeScreenProvider struct {
	name  string
	mu    sync.Mutex
	calls int
	fn    func(ctx context.Context, pages int) ([]quote.ScreenRow, error)
}

func (f *fakeScreenProvider) Name() string { return f.name }

func (f *fakeScreenProvider) FetchSnapshot(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
	f.mu.Lock()
	f.calls++
	fn := f.fn
	f.mu.Unlock()
	if fn == nil {
		return nil, errors.New("no fake fn")
	}
	return fn(ctx, pages)
}

func (f *fakeScreenProvider) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func boolPointer(v bool) *bool { return &v }

func testScreenRows(price float64) []quote.ScreenRow {
	return []quote.ScreenRow{
		{Code: "600519", Name: "贵州茅台", Price: price, TurnoverRate: 1.2, TotalMVYi: 1900},
		{Code: "000001", Name: "平安银行", Price: 11.5, TurnoverRate: 0.8, TotalMVYi: 220},
	}
}

func testScreenConfig(cacheFile string) config.IAScreenConfig {
	return config.IAScreenConfig{
		EastmoneyEnabled: boolPointer(true),
		Providers:        []string{"eastmoney"},
		CacheFile:        cacheFile,
		TTL:              10 * time.Minute,
		StaleTTL:         72 * time.Hour,
		FailureCooldown:  time.Minute,
		WarmPages:        2,
	}
}

func TestScreenSnapshotCacheLiveSuccessRefreshAndPersist(t *testing.T) {
	base := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	now := base
	cacheFile := filepath.Join(t.TempDir(), "ia_screen_snapshot.json")
	price := 1500.0
	providers := []quote.ScreenProvider{
		&fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
			return testScreenRows(price), nil
		}},
	}
	cache := newScreenSnapshotCache(testScreenConfig(cacheFile), providers...)
	cache.now = func() time.Time { return now }

	res, err := cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)
	require.Equal(t, 1500.0, res.Rows[0].Price)
	require.Equal(t, "eastmoney", res.Meta.Provider)
	require.Equal(t, screenSourceLive, res.Meta.Source)
	require.False(t, res.Meta.Stale)
	require.False(t, res.Meta.Degraded)

	raw, err := os.ReadFile(cacheFile)
	require.NoError(t, err)
	var persisted persistedScreenSnapshot
	require.NoError(t, json.Unmarshal(raw, &persisted))
	require.Equal(t, 1, persisted.Version)
	require.Equal(t, "eastmoney", persisted.Provider)
	require.Equal(t, 2, persisted.Pages)
	require.Len(t, persisted.Rows, 2)
	require.Equal(t, price, persisted.Rows[0].Price)

	// TTL 内命中缓存，不重复访问上游
	res, err = cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)
	require.Equal(t, screenSourceLive, res.Meta.Source)
	require.Equal(t, uint64(1), cache.Status().Counters.LiveSuccess)
	require.Equal(t, uint64(1), cache.Status().Counters.CacheHits)

	// TTL 过期后成功刷新并覆盖持久化文件
	now = base.Add(11 * time.Minute)
	price = 1510.0
	res, err = cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Equal(t, 1510.0, res.Rows[0].Price)
	require.Equal(t, uint64(2), cache.Status().Counters.LiveSuccess)
	require.Equal(t, uint64(3), cache.Status().Counters.Requests)

	raw, err = os.ReadFile(cacheFile)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &persisted))
	require.Equal(t, 1510.0, persisted.Rows[0].Price)
	require.True(t, persisted.FetchedAt.Equal(now))
}

func TestScreenSnapshotCacheEastmoneyFailureUsesStaleMemoryAndFile(t *testing.T) {
	base := time.Now().Add(-30 * time.Minute)
	now := base
	cacheFile := filepath.Join(t.TempDir(), "ia_screen_snapshot.json")
	liveProvider := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return testScreenRows(1500), nil
	}}
	cache := newScreenSnapshotCache(testScreenConfig(cacheFile), liveProvider)
	cache.now = func() time.Time { return now }

	_, err := cache.resolve(context.Background(), 2)
	require.NoError(t, err)

	// Eastmoney 被阻断：超过 TTL 但仍在 stale_ttl 内，使用内存 last-good 并标记 stale
	now = base.Add(11 * time.Minute)
	failing := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return nil, errors.New("EOF")
	}}
	cache.providers = []quote.ScreenProvider{failing}
	cache.byName = map[string]quote.ScreenProvider{"eastmoney": failing}

	res, err := cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)
	require.True(t, res.Meta.Stale)
	require.True(t, res.Meta.Degraded)
	require.Equal(t, screenSourceMemoryCache, res.Meta.Source)
	require.Equal(t, "eastmoney", res.Meta.Provider)
	require.Equal(t, screenFallbackUpstreamFailed, res.Meta.FallbackReason)
	require.GreaterOrEqual(t, res.Meta.AgeSeconds, (11 * time.Minute).Seconds())
	require.Equal(t, 1, failing.Calls())

	// 冷却期内不再请求上游，直接复用 stale（不刷请求风暴）
	res, err = cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.True(t, res.Meta.Stale)
	require.Equal(t, screenFallbackCooldown, res.Meta.FallbackReason)
	require.Equal(t, 1, failing.Calls())
	require.Equal(t, uint64(1), cache.Status().Counters.CooldownSkips)

	// 重启后（新实例）加载本地 last-good 文件，上游仍失败时使用 file_cache stale
	restartFail := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return nil, errors.New("EOF")
	}}
	restarted := newScreenSnapshotCache(testScreenConfig(cacheFile), restartFail)
	res, err = restarted.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Len(t, res.Rows, 2)
	require.True(t, res.Meta.Stale)
	require.Equal(t, screenSourceFileCache, res.Meta.Source)
	require.Equal(t, "eastmoney", res.Meta.Provider)
	require.Equal(t, screenFallbackUpstreamFailed, res.Meta.FallbackReason)
	require.Equal(t, 1, restartFail.Calls())
}

func TestScreenSnapshotCacheStaleExpiryAndEmptyDegrade(t *testing.T) {
	base := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	now := base
	cfg := testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json"))
	cfg.StaleTTL = time.Hour
	provider := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return testScreenRows(1500), nil
	}}
	cache := newScreenSnapshotCache(cfg, provider)
	cache.now = func() time.Time { return now }
	_, err := cache.resolve(context.Background(), 2)
	require.NoError(t, err)

	now = base.Add(2 * time.Hour) // 超过 stale_ttl
	snapshot := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return nil, errors.New("EOF")
	}}
	cache.providers = []quote.ScreenProvider{snapshot}
	cache.byName = map[string]quote.ScreenProvider{"eastmoney": snapshot}

	res, err := cache.resolve(context.Background(), 2)
	require.Error(t, err)
	require.Empty(t, res.Rows)
	require.Equal(t, screenSourceDegradedEmpty, res.Meta.Source)
	require.True(t, res.Meta.Degraded)
	require.False(t, res.Meta.Stale)
	require.Equal(t, screenFallbackStaleExpired, res.Meta.FallbackReason)
	require.Equal(t, uint64(1), cache.Status().Counters.DegradedEmpty)
}

func TestWarmScreenCacheNeverSucceededDegradesWithoutBlocking(t *testing.T) {
	provider := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return nil, errors.New("EOF")
	}}
	cache := newScreenSnapshotCache(testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json")), provider)

	res := warmScreenCache(context.Background(), cache)
	require.Empty(t, res.Rows)
	require.True(t, res.Meta.Degraded)
	require.Equal(t, screenSourceDegradedEmpty, res.Meta.Source)
	require.Equal(t, "eastmoney", res.Meta.Provider)
	require.Equal(t, screenFallbackUpstreamFailed, res.Meta.FallbackReason)
	require.Equal(t, 1, provider.Calls())

	status := cache.Status()
	require.True(t, status.Degraded)
	require.Equal(t, screenSourceDegradedEmpty, status.Source)
	require.Equal(t, uint64(1), status.Counters.DegradedEmpty)
	require.NotEmpty(t, status.LastError)
	require.NotEmpty(t, status.LastErrorAt)
	require.NotEmpty(t, status.CooldownUntil)
}

func TestScreenSnapshotCacheCooldownRecovery(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	provider := &fakeScreenProvider{name: "eastmoney"}
	provider.fn = func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		if provider.Calls() == 1 {
			return nil, errors.New("EOF")
		}
		return testScreenRows(1520), nil
	}
	cache := newScreenSnapshotCache(testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json")), provider)
	cache.now = func() time.Time { return now }

	_, err := cache.resolve(context.Background(), 2)
	require.Error(t, err)
	require.Equal(t, 1, provider.Calls())

	now = now.Add(30 * time.Second)
	_, err = cache.resolve(context.Background(), 2)
	require.Error(t, err)
	require.Equal(t, 1, provider.Calls(), "冷却期内不应再次请求上游")

	now = now.Add(2 * time.Minute)
	res, err := cache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.False(t, res.Meta.Stale)
	require.Equal(t, 1520.0, res.Rows[0].Price)
	require.Equal(t, 2, provider.Calls())
	status := cache.Status()
	require.Empty(t, status.LastError)
	require.Empty(t, status.CooldownUntil)
}

func TestScreenSnapshotCacheProviderSwitchAndPriority(t *testing.T) {
	cfg := testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json"))
	disabled := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return testScreenRows(1500), nil
	}}
	cfg.EastmoneyEnabled = boolPointer(false)
	cache := newScreenSnapshotCache(cfg, disabled)
	res, err := cache.resolve(context.Background(), 2)
	require.Error(t, err)
	require.Empty(t, res.Rows)
	require.Equal(t, 0, disabled.Calls())
	require.Equal(t, screenFallbackProviderDisabled, res.Meta.FallbackReason)
	require.False(t, cache.Status().EastmoneyEnabled)
	require.Empty(t, cache.Status().Providers)

	// 数据源优先级：backup 优先；失败时继续尝试 eastmoney
	cfg = testScreenConfig(filepath.Join(t.TempDir(), "snapshot-priority.json"))
	cfg.Providers = []string{"backup", "eastmoney"}
	backup := &fakeScreenProvider{name: "backup", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return nil, errors.New("backup down")
	}}
	eastmoney := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return testScreenRows(1530), nil
	}}
	priorityCache := newScreenSnapshotCache(cfg, eastmoney, backup)
	res, err = priorityCache.resolve(context.Background(), 2)
	require.NoError(t, err)
	require.Equal(t, "eastmoney", res.Meta.Provider)
	require.Equal(t, 1, backup.Calls())
	require.Equal(t, 1, eastmoney.Calls())
}

func TestScreenSnapshotCacheConcurrentAccess(t *testing.T) {
	base := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	provider := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		calls.Add(1)
		time.Sleep(15 * time.Millisecond)
		return testScreenRows(1540), nil
	}}
	cache := newScreenSnapshotCache(testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json")), provider)
	cache.now = func() time.Time { return base }

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := cache.resolve(context.Background(), 2)
			if err != nil {
				errs <- err
				return
			}
			if len(res.Rows) != 2 || res.Meta.Provider != "eastmoney" {
				errs <- errors.New("unexpected snapshot result")
			}
			_ = cache.Status()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int32(1), calls.Load(), "并发刷新应串行且只访问上游一次")
	require.Equal(t, uint64(1), cache.Status().Counters.LiveSuccess)
}

func TestQualityStockScreenIncludesSnapshotMeta(t *testing.T) {
	provider := &fakeScreenProvider{name: "eastmoney", fn: func(ctx context.Context, pages int) ([]quote.ScreenRow, error) {
		return []quote.ScreenRow{{Code: "600519", Name: "贵州茅台", Price: 1500, ROE: 1, PETTM: 10, PB: 1, ProfitGrowth: 1, TotalMVYi: 10}}, nil
	}}
	cache := newScreenSnapshotCache(testScreenConfig(filepath.Join(t.TempDir(), "snapshot.json")), provider)
	svc := NewService(nil)
	svc.AttachQuoteRegistry(quote.NewRegistry(nil))
	svc.AttachScreenSnapshotCache(cache)

	resp, err := svc.QualityStockScreen(context.Background(), &QualityStockReq{Top: 10, Pages: 1, MinROE: 10, MaxPE: 35, MaxPB: 8, MinMVYi: 50})
	require.NoError(t, err)
	require.Equal(t, 1, resp.Universe)
	require.NotNil(t, resp.Snapshot)
	require.Equal(t, "eastmoney", resp.Snapshot.Provider)
	require.Equal(t, screenSourceLive, resp.Snapshot.Source)
	require.False(t, resp.Snapshot.Stale)
}
