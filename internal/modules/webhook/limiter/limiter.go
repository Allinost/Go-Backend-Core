package limiter

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter 限流器接口
type Limiter interface {
	Allow(ctx context.Context, key string, maxPerMinute, maxPerHour int) (bool, error)
}

// allowScript 原子完成分钟/小时计数器的 INCR 与过期时间设置，
// 避免 INCR 成功但 EXPIRE 失败导致计数器永不过期。
var allowScript = redis.NewScript(`
local minute = redis.call('INCR', KEYS[1])
redis.call('EXPIRE', KEYS[1], ARGV[1])
local hour = redis.call('INCR', KEYS[2])
redis.call('EXPIRE', KEYS[2], ARGV[2])
return {minute, hour}
`)

// RedisLimiter Redis 固定窗口限流实现，按自然分钟和小时两个粒度分别计数。
type RedisLimiter struct {
	client *redis.Client
	now    func() time.Time
}

// New 创建限流器，client 为 nil 时返回 NoopLimiter（不限流）
func New(client *redis.Client) Limiter {
	if client == nil {
		return &NoopLimiter{}
	}
	return &RedisLimiter{client: client}
}

// Allow 检查是否允许通过：超过分钟或小时限制时拒绝。
// maxPerMinute / maxPerHour <= 0 表示该粒度不限制。
// Redis 不可用时降级为允许通过。
func (l *RedisLimiter) Allow(ctx context.Context, key string, maxPerMinute, maxPerHour int) (bool, error) {
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	minuteKey := fmt.Sprintf("webhook:ratelimit:%s:minute:%d", key, now.Unix()/60)
	hourKey := fmt.Sprintf("webhook:ratelimit:%s:hour:%d", key, now.Unix()/3600)

	counts, err := allowScript.Run(ctx, l.client, []string{minuteKey, hourKey}, 70, 3700).Int64Slice()
	if err != nil || len(counts) != 2 {
		return true, nil
	}

	if maxPerMinute > 0 && counts[0] > int64(maxPerMinute) {
		return false, nil
	}
	if maxPerHour > 0 && counts[1] > int64(maxPerHour) {
		return false, nil
	}
	return true, nil
}

// NoopLimiter 空实现，Redis 不可用时可安全降级
type NoopLimiter struct{}

func (l *NoopLimiter) Allow(_ context.Context, _ string, _, _ int) (bool, error) {
	return true, nil
}
