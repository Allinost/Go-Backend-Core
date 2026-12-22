package action

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestRedisIdempotencyStore_SaveGetOverwriteAndTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	store := NewRedisIdempotencyStore(rdb.Client)

	// 未命中。
	key := rdb.Key("req-missing")
	value, ok, err := store.Get(ctx, key)
	require.NoError(t, err)
	require.False(t, ok)
	require.Nil(t, value)

	// 首次保存并读取。
	key = rdb.Key("req-save")
	payload := []byte(`{"status":"ok"}`)
	require.NoError(t, store.Save(ctx, key, payload, time.Minute))

	value, ok, err = store.Get(ctx, key)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, payload, value)

	ttl, err := rdb.PTTL(ctx, "integration:idempotency:"+key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, time.Duration(0))
	require.LessOrEqual(t, ttl, time.Minute)

	// 覆盖保存。
	updated := []byte(`{"status":"updated"}`)
	require.NoError(t, store.Save(ctx, key, updated, time.Minute))
	value, ok, err = store.Get(ctx, key)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, updated, value)

	// ttl<=0 与内存实现一致：永久保存，不设置过期时间。
	persistentKey := rdb.Key("req-persistent")
	require.NoError(t, store.Save(ctx, persistentKey, []byte("forever"), 0))
	value, ok, err = store.Get(ctx, persistentKey)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []byte("forever"), value)
	pttl, err := rdb.PTTL(ctx, "integration:idempotency:"+persistentKey).Result()
	require.NoError(t, err)
	require.Equal(t, time.Duration(-1), pttl)

	// 短 TTL 过期后 Get 未命中。
	expiringKey := rdb.Key("req-expire")
	require.NoError(t, store.Save(ctx, expiringKey, []byte("short"), 200*time.Millisecond))
	value, ok, err = store.Get(ctx, expiringKey)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []byte("short"), value)

	require.Eventually(t, func() bool {
		_, ok, err := store.Get(ctx, expiringKey)
		return err == nil && !ok
	}, 3*time.Second, 50*time.Millisecond)
}

func TestGatewayIdempotencyWithRedisStore(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()

	registry := NewRegistry()
	calls := 0
	registry.MustRegister(Definition{
		Name:     "order.create",
		Scopes:   []string{authz.ScopeOwnerWrite},
		Mutating: true,
		Handler: func(_ context.Context, _ Request) (any, error) {
			calls++
			return map[string]any{"call": calls}, nil
		},
	})
	gateway := NewGateway(registry, WithIdempotency(NewRedisIdempotencyStore(rdb.Client), time.Minute))
	req := Request{
		Action:    "order.create",
		Scopes:    authz.ScopeOwnerWrite,
		Actor:     rdb.Key("actor"),
		RequestID: "req-1",
	}

	first, err := gateway.Invoke(ctx, req)
	require.NoError(t, err)
	second, err := gateway.Invoke(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.False(t, first.Replayed)
	require.True(t, second.Replayed)
}
