package rustfs

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// TestRustFSIntegration_BucketAccess 仅在设置 TEST_RUSTFS_*（或 TEST_S3_*）时运行，
// 验证真实 RustFS 端点可连通且 bucket 可访问。
func TestRustFSIntegration_BucketAccess(t *testing.T) {
	cfg := testutil.S3EnvConfig(t)

	client, err := NewClient(cfg)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	require.NoError(t, client.Health())

	exists, err := client.BucketExists(ctx, cfg.Bucket)
	require.NoError(t, err)
	assert.True(t, exists)
}
