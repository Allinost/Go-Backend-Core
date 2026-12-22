package storage

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/database/rustfs"
	"github.com/Allinost/go-backend-core/internal/testutil"
)

// TestS3Store_RustFSIntegration 仅在设置 TEST_RUSTFS_*（或 TEST_S3_*）时运行。
// 测试对象使用 UATPROD-local-rustfs-<timestamp>- 唯一前缀，结束时删除并确认不存在；
// List 只按本次唯一前缀查询，不读取或修改其他对象。
func TestS3Store_RustFSIntegration(t *testing.T) {
	cfg := testutil.S3EnvConfig(t)

	client, err := rustfs.NewClient(cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	store := NewS3StoreFromClient(client.Client, cfg.Bucket)
	defer func() { _ = store.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	require.NoError(t, store.Health(ctx))

	prefix := testutil.S3TestKeyPrefix()
	key := prefix + "s3-store-integration.txt"
	payload := []byte("UATPROD-local-rustfs-" + prefix)

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if err := store.Delete(cleanupCtx, key); err != nil {
			t.Errorf("cleanup: delete %s failed: %v", key, err)
		}
		exists, err := store.Exists(cleanupCtx, key)
		if err != nil {
			t.Errorf("cleanup: verify %s deleted failed: %v", key, err)
		} else if exists {
			t.Errorf("cleanup: object %s still exists after delete", key)
		}
	}()

	info, err := store.Upload(ctx, key, bytes.NewReader(payload),
		WithContentType("text/plain"),
		WithMetadata(map[string]string{"uatprod-test": "local-rustfs"}))
	require.NoError(t, err)
	assert.Equal(t, key, info.Path)
	assert.Equal(t, int64(len(payload)), info.Size)
	assert.Equal(t, "text/plain", info.ContentType)

	reader, err := store.Download(ctx, key)
	require.NoError(t, err)
	downloaded, readErr := io.ReadAll(reader)
	closeErr := reader.Close()
	require.NoError(t, readErr)
	require.NoError(t, closeErr)
	assert.Equal(t, payload, downloaded)

	stat, err := store.Stat(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, key, stat.Path)
	assert.Equal(t, int64(len(payload)), stat.Size)
	assert.Equal(t, "text/plain", stat.ContentType)

	exists, err := store.Exists(ctx, key)
	require.NoError(t, err)
	assert.True(t, exists)

	// List 仅按本次唯一前缀查询，避免读取其他对象。
	listed, err := store.List(ctx, prefix, WithRecursive(true))
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, key, listed[0].Path)

	// 生成预签名下载 URL，仅验证签名参数，不打印 URL（避免泄露签名）。
	signedURL, err := store.SignedURL(ctx, key, time.Minute)
	require.NoError(t, err)
	parsed, err := url.Parse(signedURL)
	require.NoError(t, err)
	assert.NotEmpty(t, parsed.Query().Get("X-Amz-Signature"))
	assert.True(t, strings.Contains(parsed.EscapedPath(), key) || strings.HasPrefix(parsed.Host, cfg.Bucket+"."),
		"unexpected signed URL host/path shape")
}
