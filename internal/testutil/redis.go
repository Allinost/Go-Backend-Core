package testutil

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

var redisSeq atomic.Uint64

// RedisClient 包装测试用 Redis 客户端，并携带本次测试唯一的 key 前缀。
// 嵌入的 *redis.Client 可直接作为 redis.UniversalClient 使用；
// 需要 *redis.Client 的接口可传 Client 字段。
type RedisClient struct {
	*goredis.Client
	Prefix string
}

// Key 返回带本次测试唯一前缀的完整 key。
func (c *RedisClient) Key(suffix string) string {
	return c.Prefix + suffix
}

// OpenRedis 连接测试 Redis。未设置 TEST_REDIS_URL 时跳过测试。
// 每次调用生成唯一 key 前缀，测试结束时按前缀 SCAN+DEL 清理本次测试写入的 key，
// 不使用 FLUSHALL/FLUSHDB。调用方创建 key 时应把业务标识拼上返回的 Prefix（或使用 Key 方法）。
func OpenRedis(t *testing.T) *RedisClient {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("TEST_REDIS_URL"))
	if raw == "" {
		t.Skip("TEST_REDIS_URL not set")
	}

	opts, err := goredis.ParseURL(raw)
	if err != nil {
		t.Fatalf("testutil: parse TEST_REDIS_URL: %v", err)
	}
	if opts.DialTimeout <= 0 {
		opts.DialTimeout = 5 * time.Second
	}
	if opts.ReadTimeout <= 0 {
		opts.ReadTimeout = 3 * time.Second
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = 3 * time.Second
	}

	client := goredis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = client.Ping(ctx).Err()
	cancel()
	if err != nil {
		_ = client.Close()
		t.Fatalf("testutil: ping redis: %v", err)
	}

	// 小写前缀：部分业务 key（如登录锁定）会做 strings.ToLower。
	prefix := fmt.Sprintf("gbc:test:%d:%d:%d:", time.Now().UnixNano(), os.Getpid(), redisSeq.Add(1))
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		cleanupRedisPrefix(cleanupCtx, client, prefix)
		_ = client.Close()
	})
	return &RedisClient{Client: client, Prefix: prefix}
}

// cleanupRedisPrefix 使用 SCAN 查找包含前缀的 key 并分批删除。
func cleanupRedisPrefix(ctx context.Context, client *goredis.Client, prefix string) {
	pattern := "*" + prefix + "*"
	var cursor uint64
	for {
		keys, next, err := client.Scan(ctx, cursor, pattern, 200).Result()
		if err != nil {
			return
		}
		if len(keys) > 0 {
			_ = client.Del(ctx, keys...).Err()
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}
