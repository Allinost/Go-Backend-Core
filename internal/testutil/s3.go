package testutil

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
)

// S3EnvConfig 读取可选的真实 S3（RustFS/MinIO）集成测试配置。
// 优先读取 TEST_RUSTFS_*，其次读取 TEST_S3_*；未设置 endpoint 时跳过测试。
// 凭据仅保存在内存中，不会写入日志或错误信息。
func S3EnvConfig(t *testing.T) config.S3Config {
	t.Helper()
	cfg, ok, err := s3EnvConfig(lookupEnv)
	if err != nil {
		t.Fatalf("testutil: %v", err)
	}
	if !ok {
		t.Skip("real S3 integration test skipped: set TEST_RUSTFS_ENDPOINT (or TEST_S3_ENDPOINT) and related variables")
	}
	return cfg
}

// S3TestKeyPrefix 返回本次测试唯一的 UATPROD 前缀。
// 生产对象只允许使用 UATPROD- 前缀临时数据，测试结束必须清理。
func S3TestKeyPrefix() string {
	return fmt.Sprintf("UATPROD-local-rustfs-%d-", time.Now().UnixNano())
}

func lookupEnv(name string) (string, bool) {
	return os.LookupEnv(name)
}

func s3EnvConfig(lookup func(string) (string, bool)) (config.S3Config, bool, error) {
	get := func(names ...string) string {
		for _, name := range names {
			if value, ok := lookup(name); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
		return ""
	}

	rawEndpoint := get("TEST_RUSTFS_ENDPOINT", "TEST_S3_ENDPOINT")
	if rawEndpoint == "" {
		return config.S3Config{}, false, nil
	}

	endpoint, useSSL := normalizeS3Endpoint(rawEndpoint)
	if rawUseSSL := get("TEST_RUSTFS_USE_SSL", "TEST_S3_USE_SSL"); rawUseSSL != "" {
		parsed, err := strconv.ParseBool(strings.ToLower(rawUseSSL))
		if err != nil {
			return config.S3Config{}, true, fmt.Errorf("invalid TEST_RUSTFS_USE_SSL/TEST_S3_USE_SSL (must be true or false)")
		}
		useSSL = parsed
	}

	accessKey := get("TEST_RUSTFS_ACCESS_KEY", "TEST_S3_ACCESS_KEY")
	secretKey := get("TEST_RUSTFS_SECRET_KEY", "TEST_S3_SECRET_KEY")
	bucket := get("TEST_RUSTFS_BUCKET", "TEST_S3_BUCKET")

	var missing []string
	if accessKey == "" {
		missing = append(missing, "TEST_RUSTFS_ACCESS_KEY/TEST_S3_ACCESS_KEY")
	}
	if secretKey == "" {
		missing = append(missing, "TEST_RUSTFS_SECRET_KEY/TEST_S3_SECRET_KEY")
	}
	if bucket == "" {
		missing = append(missing, "TEST_RUSTFS_BUCKET/TEST_S3_BUCKET")
	}
	if len(missing) > 0 {
		return config.S3Config{}, true, fmt.Errorf("incomplete S3 integration test config, missing: %s", strings.Join(missing, ", "))
	}

	region := get("TEST_RUSTFS_REGION", "TEST_S3_REGION")
	if region == "" {
		region = "us-east-1"
	}

	return config.S3Config{
		Enabled:   true,
		Endpoint:  endpoint,
		AccessKey: accessKey,
		SecretKey: secretKey,
		UseSSL:    useSSL,
		Bucket:    bucket,
		Region:    region,
	}, true, nil
}

func normalizeS3Endpoint(raw string) (string, bool) {
	endpoint := strings.TrimSpace(raw)
	useSSL := strings.HasSuffix(strings.ToLower(strings.TrimRight(endpoint, "/")), ":443")
	lower := strings.ToLower(endpoint)
	switch {
	case strings.HasPrefix(lower, "https://"):
		endpoint = endpoint[len("https://"):]
		useSSL = true
	case strings.HasPrefix(lower, "http://"):
		endpoint = endpoint[len("http://"):]
		useSSL = false
	}
	return strings.TrimRight(endpoint, "/"), useSSL
}
