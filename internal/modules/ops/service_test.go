package ops

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/storage"
)

func TestScanFileUsageAggregatesPrefixesAndSizes(t *testing.T) {
	store := storage.NewMemoryStore()
	for _, f := range []struct {
		path string
		size int
	}{
		{"goodser/products/a.jpg", 100},
		{"food/recipes/b.jpg", 200},
		{"misc/c.jpg", 300},
	} {
		_, err := store.Upload(context.Background(), f.path, strings.NewReader(strings.Repeat("x", f.size)))
		require.NoError(t, err)
	}

	svc := NewService(nil, "", store, "", false, nil)
	result, err := svc.ScanFileUsage(context.Background(), nil)
	require.NoError(t, err)
	require.Equal(t, 3, result.TotalFiles)
	require.Equal(t, int64(600), result.TotalSize)
	require.Equal(t, 0, result.ReferencedFiles)
	require.Equal(t, 3, result.OrphanFiles)
	require.Equal(t, int64(600), result.OrphanSize)
	require.InDelta(t, 100, result.OrphanSizePercent, 0.001)
	require.Len(t, result.Prefixes, 3)
	require.False(t, result.GeneratedAt.IsZero())
}
