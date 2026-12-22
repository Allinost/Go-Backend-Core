package ops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/storage"
)

func TestCleanupOrphansRejectsInvalidJSONWithoutDeleting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	store := storage.NewMemoryStore()
	_, err := store.Upload(ctx, "orphan.jpg", strings.NewReader("data"))
	require.NoError(t, err)

	svc := NewService(nil, "", store, "", false, nil)
	h := NewHandler(svc)
	r := gin.New()
	r.POST("/cleanup", h.CleanupOrphans)

	// 非法 JSON 不应被当作空请求体触发全量清理
	req := httptest.NewRequest(http.MethodPost, "/cleanup", strings.NewReader("{bad"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	exists, err := store.Exists(ctx, "orphan.jpg")
	require.NoError(t, err)
	require.True(t, exists, "非法 JSON 不得删除孤立文件")

	// 空请求体仍按原契约执行全量扫描清理
	req = httptest.NewRequest(http.MethodPost, "/cleanup", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Code int `json:"code"`
		Data struct {
			DeletedCount int `json:"deleted_count"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, 1, body.Data.DeletedCount)
	exists, err = store.Exists(ctx, "orphan.jpg")
	require.NoError(t, err)
	require.False(t, exists)
}

func TestListReferencesClampsPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := NewService(nil, "", storage.NewMemoryStore(), "", false, nil)
	h := NewHandler(svc)
	r := gin.New()
	r.GET("/references", h.ListReferences)

	req := httptest.NewRequest(http.MethodGet, "/references?offset=-5&limit=99999", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Code int `json:"code"`
		Data struct {
			Offset int `json:"offset"`
			Limit  int `json:"limit"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, 0, body.Data.Offset)
	require.Equal(t, 100, body.Data.Limit)
}
