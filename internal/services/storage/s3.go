package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3Store 基于 MinIO S3 的文件存储实现
type S3Store struct {
	client *minio.Client
	bucket string
}

// NewS3StoreFromClient 从已有的 minio 客户端创建 S3Store
func NewS3StoreFromClient(client *minio.Client, bucket string) *S3Store {
	return &S3Store{client: client, bucket: bucket}
}

// NewS3Store 创建 S3 存储客户端
func NewS3Store(endpoint, accessKey, secretKey, bucket string, useSSL bool) (*S3Store, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: s3 client failed: %w", err)
	}
	return &S3Store{client: client, bucket: bucket}, nil
}

// Upload 上传文件到 S3，返回文件元信息
func (s *S3Store) Upload(ctx context.Context, filePath string, reader io.Reader, opts ...UploadOption) (*FileInfo, error) {
	var o UploadOptions
	for _, opt := range opts {
		opt(&o)
	}
	ct := o.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	info, err := s.client.PutObject(ctx, s.bucket, filePath, reader, -1, minio.PutObjectOptions{
		ContentType:  ct,
		UserMetadata: o.Metadata,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: s3 upload %s failed: %w", filePath, err)
	}
	return &FileInfo{
		Name:         path.Base(filePath),
		Path:         filePath,
		Size:         info.Size,
		ContentType:  ct,
		LastModified: info.LastModified,
		ETag:         info.ETag,
		Metadata:     o.Metadata,
	}, nil
}

// Download 从 S3 下载文件
func (s *S3Store) Download(ctx context.Context, filePath string) (io.ReadCloser, error) {
	// minio.GetObject 是惰性的，真正请求发生在读取时；先 Stat 确认对象存在且存储可达，
	// 这样 FallbackStore 才能在对象不存在或对象存储故障时降级读取 Redis 暂存。
	if _, err := s.client.StatObject(ctx, s.bucket, filePath, minio.StatObjectOptions{}); err != nil {
		if isS3NotFound(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("storage: s3 download %s failed: %w", filePath, err)
	}
	obj, err := s.client.GetObject(ctx, s.bucket, filePath, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("storage: s3 download %s failed: %w", filePath, err)
	}
	return obj, nil
}

// Delete 从 S3 删除文件
func (s *S3Store) Delete(ctx context.Context, filePath string) error {
	err := s.client.RemoveObject(ctx, s.bucket, filePath, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("storage: s3 delete %s failed: %w", filePath, err)
	}
	return nil
}

// Stat 获取 S3 对象元信息
func (s *S3Store) Stat(ctx context.Context, filePath string) (*FileInfo, error) {
	obj, err := s.client.StatObject(ctx, s.bucket, filePath, minio.StatObjectOptions{})
	if err != nil {
		if isS3NotFound(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("storage: s3 stat %s failed: %w", filePath, err)
	}
	return &FileInfo{
		Name:         path.Base(obj.Key),
		Path:         obj.Key,
		Size:         obj.Size,
		ContentType:  obj.ContentType,
		LastModified: obj.LastModified,
		ETag:         obj.ETag,
		Metadata:     cloneMetadata(obj.UserMetadata),
	}, nil
}

// List 按前缀列出 S3 文件
func (s *S3Store) List(ctx context.Context, prefix string, opts ...ListOption) ([]FileInfo, error) {
	var o ListOptions
	for _, opt := range opts {
		opt(&o)
	}

	ctxDone, cancel := context.WithCancel(ctx)
	defer cancel()

	var result []FileInfo
	var skipped int
	objCh := s.client.ListObjects(ctxDone, s.bucket, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: o.Recursive,
	})
	for obj := range objCh {
		if obj.Err != nil {
			return nil, fmt.Errorf("storage: s3 list failed: %w", obj.Err)
		}
		if o.Offset > 0 && skipped < o.Offset {
			skipped++
			continue
		}
		if o.Limit > 0 && len(result) >= o.Limit {
			break
		}
		result = append(result, FileInfo{
			Name:         path.Base(obj.Key),
			Path:         obj.Key,
			Size:         obj.Size,
			ContentType:  obj.ContentType,
			LastModified: obj.LastModified,
			ETag:         obj.ETag,
		})
	}
	if result == nil {
		result = []FileInfo{}
	}
	return result, nil
}

// Exists 检查 S3 文件是否存在
func (s *S3Store) Exists(ctx context.Context, filePath string) (bool, error) {
	_, err := s.client.StatObject(ctx, s.bucket, filePath, minio.StatObjectOptions{})
	if err != nil {
		if isS3NotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("storage: s3 stat %s failed: %w", filePath, err)
	}
	return true, nil
}

func isS3NotFound(err error) bool {
	if err == nil {
		return false
	}
	response := minio.ToErrorResponse(err)
	return response.Code == "NoSuchKey" || response.Code == "NoSuchObject" || response.StatusCode == http.StatusNotFound
}

// SignedURL 生成 S3 预签名下载 URL
func (s *S3Store) SignedURL(ctx context.Context, filePath string, expire time.Duration) (string, error) {
	url, err := s.client.PresignedGetObject(ctx, s.bucket, filePath, expire, nil)
	if err != nil {
		return "", fmt.Errorf("storage: s3 signed url %s failed: %w", filePath, err)
	}
	return url.String(), nil
}

func (s *S3Store) Close() error {
	return nil
}

// Health 检查 bucket 是否可访问。
func (s *S3Store) Health(ctx context.Context) error {
	if s.client == nil {
		return fmt.Errorf("storage: s3 客户端未初始化")
	}
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("storage: bucket %s 不存在", s.bucket)
	}
	return nil
}
