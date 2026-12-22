package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestRedisBlacklist_RealRedisRevokeAndTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	bl := NewRedisBlacklist(rdb.Client)

	jti := rdb.Key("jti-1")
	revoked, err := bl.IsRevoked(ctx, jti)
	require.NoError(t, err)
	require.False(t, revoked)

	require.NoError(t, bl.Revoke(ctx, jti, time.Now().Add(2*time.Second)))
	revoked, err = bl.IsRevoked(ctx, jti)
	require.NoError(t, err)
	require.True(t, revoked)

	pttl, err := rdb.PTTL(ctx, "blacklist:"+jti).Result()
	require.NoError(t, err)
	require.Greater(t, pttl, time.Duration(0))
	require.LessOrEqual(t, pttl, 2*time.Second)

	// 短 TTL 到期后自动失效。
	shortJTI := rdb.Key("jti-short")
	require.NoError(t, bl.Revoke(ctx, shortJTI, time.Now().Add(150*time.Millisecond)))
	revoked, err = bl.IsRevoked(ctx, shortJTI)
	require.NoError(t, err)
	require.True(t, revoked)

	require.Eventually(t, func() bool {
		revoked, err := bl.IsRevoked(ctx, shortJTI)
		return err == nil && !revoked
	}, 3*time.Second, 50*time.Millisecond)
}

func TestRedisBlacklist_RealRedisExpiredTokenNotRevoked(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	bl := NewRedisBlacklist(rdb.Client)

	// 与 InMemoryBlacklist 一致：已过期 token 不应写入长效黑名单。
	pastJTI := rdb.Key("jti-past")
	require.NoError(t, bl.Revoke(ctx, pastJTI, time.Now().Add(-time.Hour)))
	revoked, err := bl.IsRevoked(ctx, pastJTI)
	require.NoError(t, err)
	require.False(t, revoked)

	exists, err := rdb.Exists(ctx, "blacklist:"+pastJTI).Result()
	require.NoError(t, err)
	require.Zero(t, exists)

	// 曾用未来过期时间拉黑后，再以已过期时间 Revoke 应清理记录。
	jti := rdb.Key("jti-clear")
	require.NoError(t, bl.Revoke(ctx, jti, time.Now().Add(time.Hour)))
	revoked, err = bl.IsRevoked(ctx, jti)
	require.NoError(t, err)
	require.True(t, revoked)
	require.NoError(t, bl.Revoke(ctx, jti, time.Now().Add(-time.Second)))
	revoked, err = bl.IsRevoked(ctx, jti)
	require.NoError(t, err)
	require.False(t, revoked)
}

func TestLoginGuard_RealRedisLockAndReset(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	g := NewLoginGuard(2, 300*time.Millisecond)
	g.SetRedis(rdb.Client)
	key := rdb.Key("alice")

	locked, _ := g.Check(ctx, key)
	require.False(t, locked)

	g.Fail(ctx, key)
	locked, _ = g.Check(ctx, key)
	require.False(t, locked)

	// 失败计数 key 带 TTL。
	failCount, err := rdb.Get(ctx, "v3:login:fail:"+strings.ToLower(key)).Int()
	require.NoError(t, err)
	require.Equal(t, 1, failCount)
	failTTL, err := rdb.PTTL(ctx, "v3:login:fail:"+strings.ToLower(key)).Result()
	require.NoError(t, err)
	require.Greater(t, failTTL, time.Duration(0))

	g.Fail(ctx, key)
	locked, remaining := g.Check(ctx, key)
	require.True(t, locked)
	require.Greater(t, remaining, time.Duration(0))
	require.LessOrEqual(t, remaining, 300*time.Millisecond)

	lockTTL, err := rdb.PTTL(ctx, "v3:login:lock:"+strings.ToLower(key)).Result()
	require.NoError(t, err)
	require.Greater(t, lockTTL, time.Duration(0))

	g.Success(ctx, key)
	locked, _ = g.Check(ctx, key)
	require.False(t, locked)

	exists, err := rdb.Exists(ctx, "v3:login:fail:"+strings.ToLower(key), "v3:login:lock:"+strings.ToLower(key)).Result()
	require.NoError(t, err)
	require.Zero(t, exists)
}

func TestLoginGuard_RealRedisLockExpiry(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	g := NewLoginGuard(1, 150*time.Millisecond)
	g.SetRedis(rdb.Client)
	key := rdb.Key("bob")

	g.Fail(ctx, key)
	locked, _ := g.Check(ctx, key)
	require.True(t, locked)

	require.Eventually(t, func() bool {
		locked, _ := g.Check(ctx, key)
		return !locked
	}, 3*time.Second, 30*time.Millisecond)
}
