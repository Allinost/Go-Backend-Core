package dedup

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func TestNew_NilClient(t *testing.T) {
	require.Nil(t, New(nil))

	var d *Deduper
	dup, err := d.IsDuplicate(context.Background(), "wh", "hash", 60)
	require.NoError(t, err)
	require.False(t, dup)
	require.NoError(t, d.Release(context.Background(), "wh", "hash"))
}

func TestDeduperRedis_FirstDuplicateReleaseAndTTL(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	d := New(rdb.Client)
	require.NotNil(t, d)

	webhookID := rdb.Key("wh")
	contentHash := "hash-1"
	key := fmt.Sprintf("webhook:dedup:%s:%s", webhookID, contentHash)

	// 首次出现：非重复，并写入带 TTL 的占位 key。
	dup, err := d.IsDuplicate(ctx, webhookID, contentHash, 30)
	require.NoError(t, err)
	require.False(t, dup)

	ttl, err := rdb.TTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, time.Duration(0))
	require.LessOrEqual(t, ttl, 30*time.Second)

	// 窗口内重复：判重。
	dup, err = d.IsDuplicate(ctx, webhookID, contentHash, 30)
	require.NoError(t, err)
	require.True(t, dup)

	// Release 后允许同一内容重试。
	require.NoError(t, d.Release(ctx, webhookID, contentHash))
	exists, err := rdb.Exists(ctx, key).Result()
	require.NoError(t, err)
	require.Zero(t, exists)

	dup, err = d.IsDuplicate(ctx, webhookID, contentHash, 30)
	require.NoError(t, err)
	require.False(t, dup)

	// 不同内容哈希互不影响。
	dup, err = d.IsDuplicate(ctx, webhookID, "hash-2", 30)
	require.NoError(t, err)
	require.False(t, dup)
}

func TestDeduperRedis_WindowExpiry(t *testing.T) {
	rdb := testutil.OpenRedis(t)
	ctx := context.Background()
	d := New(rdb.Client)

	webhookID := rdb.Key("wh-expire")
	contentHash := "hash-expire"

	dup, err := d.IsDuplicate(ctx, webhookID, contentHash, 1)
	require.NoError(t, err)
	require.False(t, dup)

	dup, err = d.IsDuplicate(ctx, webhookID, contentHash, 1)
	require.NoError(t, err)
	require.True(t, dup)

	// 1 秒 TTL 到期后应可再次投递（再次以首次出现返回 false 并重新占位）。
	require.Eventually(t, func() bool {
		dup, err := d.IsDuplicate(ctx, webhookID, contentHash, 1)
		return err == nil && !dup
	}, 3*time.Second, 50*time.Millisecond)
}
