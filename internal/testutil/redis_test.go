package testutil_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestOpenRedis(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()

	require.NotEmpty(t, rdb.Prefix)
	key := rdb.Key("smoke")
	require.NoError(t, rdb.Set(ctx, key, "ok", time.Minute).Err())

	val, err := rdb.Get(ctx, key).Result()
	require.NoError(t, err)
	require.Equal(t, "ok", val)

	require.NoError(t, rdb.Del(ctx, key).Err())
}

func TestOpenRedis_CleanupOnlyDeletesPrefixedKeys(t *testing.T) {
	ctx := context.Background()
	var prefixedKey, foreignKey string

	t.Run("inner", func(t *testing.T) {
		rdb := testutil.OpenRedis(t)
		prefixedKey = rdb.Key("cleanup-check")
		require.NoError(t, rdb.Set(ctx, prefixedKey, "1", time.Minute).Err())
	})

	rdb := testutil.OpenRedis(t)
	foreignKey = rdb.Key("should-stay")
	require.NoError(t, rdb.Set(ctx, foreignKey, "1", time.Minute).Err())

	exists, err := rdb.Exists(ctx, prefixedKey).Result()
	require.NoError(t, err)
	require.Zero(t, exists, "inner cleanup should remove its prefixed key")

	exists, err = rdb.Exists(ctx, foreignKey).Result()
	require.NoError(t, err)
	require.EqualValues(t, 1, exists, "unrelated key must not be deleted")
}
