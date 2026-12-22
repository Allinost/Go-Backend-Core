package middleware

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestRedisRateLimit_RealRedisCountAndTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	rl := NewRedisRateLimit(rdb.Client, 2, time.Minute)

	ip := rdb.Key("ip")
	require.True(t, rl.Allow(ip))
	require.True(t, rl.Allow(ip))
	require.False(t, rl.Allow(ip))

	key := "ratelimit:" + ip
	count, err := rdb.Get(ctx, key).Int()
	require.NoError(t, err)
	require.Equal(t, 3, count, "被拒绝的请求同样计入固定窗口尝试次数")

	pttl, err := rdb.PTTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, pttl, time.Duration(0))
	require.LessOrEqual(t, pttl, time.Minute)

	// 不同 IP 独立计数。
	require.True(t, rl.Allow(rdb.Key("ip-other")))
}

func TestRedisRateLimit_RealRedisWindowExpiry(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	rl := NewRedisRateLimit(rdb.Client, 1, 150*time.Millisecond)
	ip := rdb.Key("ip-short")

	require.True(t, rl.Allow(ip))
	require.False(t, rl.Allow(ip))

	require.Eventually(t, func() bool {
		return rl.Allow(ip)
	}, 3*time.Second, 30*time.Millisecond)
}

func TestRedisRateLimit_RealRedisRepairsKeyWithoutTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	ip := rdb.Key("ip-no-ttl")
	key := "ratelimit:" + ip

	// 模拟历史遗留/异常写入的无 TTL key。
	require.NoError(t, rdb.Set(ctx, key, "5", 0).Err())

	rl := NewRedisRateLimit(rdb.Client, 10, time.Minute)
	require.True(t, rl.Allow(ip))

	pttl, err := rdb.PTTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, pttl, time.Duration(0))
	require.LessOrEqual(t, pttl, time.Minute)
}
