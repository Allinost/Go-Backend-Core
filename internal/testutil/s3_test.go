package testutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mapLookup(values map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := values[name]
		return v, ok
	}
}

func TestS3EnvConfig_NotSetSkips(t *testing.T) {
	cfg, ok, err := s3EnvConfig(mapLookup(map[string]string{}))
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, cfg.Endpoint)
}

func TestS3EnvConfig_RustFSVars(t *testing.T) {
	cfg, ok, err := s3EnvConfig(mapLookup(map[string]string{
		"TEST_RUSTFS_ENDPOINT":   "https://rfs.example.test:443/",
		"TEST_RUSTFS_ACCESS_KEY": "access",
		"TEST_RUSTFS_SECRET_KEY": "secret",
		"TEST_RUSTFS_BUCKET":     "bucket",
		"TEST_RUSTFS_REGION":     "eu-west-1",
	}))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "rfs.example.test:443", cfg.Endpoint)
	assert.Equal(t, "access", cfg.AccessKey)
	assert.Equal(t, "secret", cfg.SecretKey)
	assert.Equal(t, "bucket", cfg.Bucket)
	assert.Equal(t, "eu-west-1", cfg.Region)
	assert.True(t, cfg.UseSSL)
	assert.True(t, cfg.Enabled)
}

func TestS3EnvConfig_S3FallbackVarsAndSSLOverride(t *testing.T) {
	cfg, ok, err := s3EnvConfig(mapLookup(map[string]string{
		"TEST_S3_ENDPOINT":   "minio.example.test:9000",
		"TEST_S3_ACCESS_KEY": "access",
		"TEST_S3_SECRET_KEY": "secret",
		"TEST_S3_BUCKET":     "bucket",
		"TEST_S3_USE_SSL":    "true",
	}))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "minio.example.test:9000", cfg.Endpoint)
	assert.True(t, cfg.UseSSL)
}

func TestS3EnvConfig_HTTPEndpointDefaultsNoSSL(t *testing.T) {
	cfg, ok, err := s3EnvConfig(mapLookup(map[string]string{
		"TEST_S3_ENDPOINT":   "http://minio.example.test:9000",
		"TEST_S3_ACCESS_KEY": "access",
		"TEST_S3_SECRET_KEY": "secret",
		"TEST_S3_BUCKET":     "bucket",
	}))
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "minio.example.test:9000", cfg.Endpoint)
	assert.False(t, cfg.UseSSL)
	assert.Equal(t, "us-east-1", cfg.Region)
}

func TestS3EnvConfig_MissingRequiredFields(t *testing.T) {
	_, ok, err := s3EnvConfig(mapLookup(map[string]string{
		"TEST_RUSTFS_ENDPOINT": "rfs.example.test:443",
	}))
	require.Error(t, err)
	assert.True(t, ok)
	assert.Contains(t, err.Error(), "TEST_RUSTFS_ACCESS_KEY")
	assert.Contains(t, err.Error(), "TEST_RUSTFS_SECRET_KEY")
	assert.Contains(t, err.Error(), "TEST_RUSTFS_BUCKET")
	assert.NotContains(t, err.Error(), "rfs.example.test")
}

func TestS3EnvConfig_InvalidUseSSL(t *testing.T) {
	_, ok, err := s3EnvConfig(mapLookup(map[string]string{
		"TEST_RUSTFS_ENDPOINT":   "rfs.example.test:443",
		"TEST_RUSTFS_ACCESS_KEY": "access",
		"TEST_RUSTFS_SECRET_KEY": "secret",
		"TEST_RUSTFS_BUCKET":     "bucket",
		"TEST_RUSTFS_USE_SSL":    "maybe",
	}))
	require.Error(t, err)
	assert.True(t, ok)
	assert.Contains(t, err.Error(), "USE_SSL")
}

func TestS3TestKeyPrefix(t *testing.T) {
	prefix := S3TestKeyPrefix()
	assert.Contains(t, prefix, "UATPROD-local-rustfs-")
	assert.True(t, len(prefix) > len("UATPROD-local-rustfs-"))
}
