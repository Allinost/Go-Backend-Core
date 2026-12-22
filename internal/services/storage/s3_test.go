package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestS3Store(t *testing.T, status int) *S3Store {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(status)
		if status == http.StatusNotFound {
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>The specified key does not exist.</Message></Error>`))
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>ServiceUnavailable</Code><Message>unavailable</Message></Error>`))
	}))
	t.Cleanup(server.Close)

	endpoint := strings.TrimPrefix(server.URL, "http://")
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4("test-access", "test-secret", ""),
		Secure: false,
		Region: "us-east-1",
	})
	require.NoError(t, err)
	return NewS3StoreFromClient(client, "test-bucket")
}

func TestS3Store_DownloadMissingObjectReturnsErrNotFound(t *testing.T) {
	store := newTestS3Store(t, http.StatusNotFound)
	ctx := context.Background()

	reader, err := store.Download(ctx, "missing.txt")
	require.ErrorIs(t, err, ErrNotFound)
	assert.Nil(t, reader)

	_, err = store.Stat(ctx, "missing.txt")
	require.ErrorIs(t, err, ErrNotFound)

	exists, err := store.Exists(ctx, "missing.txt")
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestIsS3NotFound(t *testing.T) {
	assert.False(t, isS3NotFound(nil))
	assert.True(t, isS3NotFound(minio.ErrorResponse{Code: "NoSuchKey"}))
	assert.True(t, isS3NotFound(minio.ErrorResponse{Code: "NoSuchObject"}))
	assert.True(t, isS3NotFound(minio.ErrorResponse{StatusCode: http.StatusNotFound}))
	assert.False(t, isS3NotFound(minio.ErrorResponse{StatusCode: http.StatusForbidden, Code: "AccessDenied"}))
	assert.False(t, isS3NotFound(minio.ErrorResponse{StatusCode: http.StatusInternalServerError, Code: "InternalError"}))
}

func TestFallbackStore_DownloadFallsBackToStageWhenPrimaryFails(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
	}{
		{name: "not found", status: http.StatusNotFound},
		{name: "unavailable", status: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage, cleanup := newTestStage(t)
			defer cleanup()

			primary := newTestS3Store(t, tc.status)
			store := NewFallbackStore(primary, stage, 1<<20)
			ctx := context.Background()

			const filePath = "images/staged-only.png"
			payload := []byte("staged-content")
			err := stage.Upload(ctx, filePath, payload, FileInfo{
				Path:        filePath,
				Size:        int64(len(payload)),
				ContentType: "image/png",
			}, time.Minute)
			require.NoError(t, err)

			reader, err := store.Download(ctx, filePath)
			require.NoError(t, err)
			data, err := io.ReadAll(reader)
			require.NoError(t, err)
			require.NoError(t, reader.Close())
			assert.Equal(t, payload, data)
		})
	}
}
