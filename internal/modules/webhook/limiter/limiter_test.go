package limiter

import (
	"context"
	"fmt"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestNew_NilClientReturnsNoop(t *testing.T) {
	l := New(nil)
	_, ok := l.(*NoopLimiter)
	require.True(t, ok)

	allowed, err := l.Allow(context.Background(), "wh", 0, 0)
	require.NoError(t, err)
	require.True(t, allowed)
}

func TestRedisLimiter_RedisUnavailableDegradesAllow(t *testing.T) {
	client := goredis.NewClient(&goredis.Options{Addr: "127.0.0.1:1"})
	require.NoError(t, client.Close())

	l := New(client)
	allowed, err := l.Allow(context.Background(), "wh", 1, 1)
	require.NoError(t, err)
	require.True(t, allowed)
}

func TestRedisLimiter_AllowCountExceedAndTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()

	raw := New(rdb.Client)
	l, ok := raw.(*RedisLimiter)
	require.True(t, ok)

	fixed := time.Unix(1700000000, 0)
	l.now = func() time.Time { return fixed }
	key := rdb.Key("wh")

	minuteKey := fmt.Sprintf("webhook:ratelimit:%s:minute:%d", key, fixed.Unix()/60)
	hourKey := fmt.Sprintf("webhook:ratelimit:%s:hour:%d", key, fixed.Unix()/3600)

	// 分钟上限 2（小时不限制）：前两次通过，第 3 次触发分钟限流。
	allowed, err := l.Allow(ctx, key, 2, 0)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = l.Allow(ctx, key, 2, 0)
	require.NoError(t, err)
	require.True(t, allowed)
	allowed, err = l.Allow(ctx, key, 2, 0)
	require.NoError(t, err)
	require.False(t, allowed)

	minuteCount, err := rdb.Get(ctx, minuteKey).Int64()
	require.NoError(t, err)
	require.EqualValues(t, 3, minuteCount)

	hourCount, err := rdb.Get(ctx, hourKey).Int64()
	require.NoError(t, err)
	require.EqualValues(t, 3, hourCount)

	minuteTTL, err := rdb.TTL(ctx, minuteKey).Result()
	require.NoError(t, err)
	require.Greater(t, minuteTTL, time.Duration(0))
	require.LessOrEqual(t, minuteTTL, 70*time.Second)

	hourTTL, err := rdb.TTL(ctx, hourKey).Result()
	require.NoError(t, err)
	require.Greater(t, hourTTL, time.Duration(0))
	require.LessOrEqual(t, hourTTL, 3700*time.Second)

	// 超过分钟上限后仍拒绝。
	allowed, err = l.Allow(ctx, key, 2, 0)
	require.NoError(t, err)
	require.False(t, allowed)

	// 进入下一自然分钟：新桶重新计数。
	fixed = fixed.Add(time.Minute)
	allowed, err = l.Allow(ctx, key, 2, 0)
	require.NoError(t, err)
	require.True(t, allowed)
	nextMinuteKey := fmt.Sprintf("webhook:ratelimit:%s:minute:%d", key, fixed.Unix()/60)
	require.NotEqual(t, minuteKey, nextMinuteKey)
	nextMinuteCount, err := rdb.Get(ctx, nextMinuteKey).Int64()
	require.NoError(t, err)
	require.EqualValues(t, 1, nextMinuteCount)
}

func TestRedisLimiter_HourLimitAndWindowReset(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	l := New(rdb.Client).(*RedisLimiter)
	fixed := time.Unix(1700003600, 0)
	l.now = func() time.Time { return fixed }
	key := rdb.Key("wh-hour")

	// maxPerMinute=0 表示分钟不限制；小时上限 2。
	for i := 0; i < 2; i++ {
		allowed, err := l.Allow(ctx, key, 0, 2)
		require.NoError(t, err)
		require.True(t, allowed)
	}
	allowed, err := l.Allow(ctx, key, 0, 2)
	require.NoError(t, err)
	require.False(t, allowed)

	// 进入下一自然小时：小时桶重置。
	fixed = fixed.Add(time.Hour)
	allowed, err = l.Allow(ctx, key, 0, 2)
	require.NoError(t, err)
	require.True(t, allowed)
}

func TestRedisLimiter_UnlimitedWhenBothZero(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	l := New(rdb.Client).(*RedisLimiter)
	l.now = func() time.Time { return time.Unix(1700007200, 0) }
	key := rdb.Key("wh-unlimited")

	for i := 0; i < 5; i++ {
		allowed, err := l.Allow(ctx, key, 0, 0)
		require.NoError(t, err)
		require.True(t, allowed)
	}
}
