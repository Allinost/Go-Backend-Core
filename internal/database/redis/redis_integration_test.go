package redis

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/config"
)

func TestNewClient_RealRedis(t *testing.T) {
	raw := strings.TrimSpace(os.Getenv("TEST_REDIS_URL"))
	if raw == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	opts, err := goredis.ParseURL(raw)
	require.NoError(t, err)

	client, err := NewClient(config.RedisInstance{
		Addr:     opts.Addr,
		Username: opts.Username,
		Password: opts.Password,
		DB:       opts.DB,
		PoolSize: 2,
	}, false)
	require.NoError(t, err)
	require.NotNil(t, client)
	t.Cleanup(func() { _ = client.Close() })

	assert.Equal(t, opts.Addr, client.Endpoint)
	assert.False(t, client.UsingFallback)
	require.NoError(t, client.Health())

	ctx := context.Background()
	key := fmt.Sprintf("gbc:test:redis-client:%d:%d", time.Now().UnixNano(), os.Getpid())
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = client.Del(cleanupCtx, key).Err()
	})

	require.NoError(t, client.Set(ctx, key, "ok", time.Minute).Err())
	val, err := client.Get(ctx, key).Result()
	require.NoError(t, err)
	assert.Equal(t, "ok", val)
}

func TestNewClient_RealRedisSkipPingAndBadAuth(t *testing.T) {
	raw := strings.TrimSpace(os.Getenv("TEST_REDIS_URL"))
	if raw == "" {
		t.Skip("TEST_REDIS_URL not set")
	}
	opts, err := goredis.ParseURL(raw)
	require.NoError(t, err)

	// skipPing=true 不校验连接；后续命令仍会因认证失败返回错误。
	bad, err := NewClient(config.RedisInstance{
		Addr:     opts.Addr,
		Username: opts.Username,
		Password: "definitely-wrong-password",
		DB:       opts.DB,
	}, true)
	require.NoError(t, err)
	require.NotNil(t, bad)
	t.Cleanup(func() { _ = bad.Close() })
	assert.Error(t, bad.Health())

	client, err := NewClient(config.RedisInstance{
		Addr:     opts.Addr,
		Username: opts.Username,
		Password: opts.Password,
		DB:       opts.DB,
	}, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	require.NoError(t, client.Health())
}
