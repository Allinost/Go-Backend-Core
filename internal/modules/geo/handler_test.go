package geo

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	geosvc "github.com/Allinost/go-backend-core/internal/services/geo"
	"github.com/gin-gonic/gin"
)

func testRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := geosvc.NewService(nil, geosvc.Config{})
	m := &Module{svc: svc, h: NewHandler(svc)}
	r := gin.New()
	m.RegisterRoutes(r.Group("/api/v1/geo"))
	return r
}

func TestRegionsEndpoint(t *testing.T) {
	r := testRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/regions", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "北京市") {
		t.Fatalf("regions missing 北京市: %s", w.Body.String())
	}
}

func TestNavigationByAddressEndpoint(t *testing.T) {
	r := testRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/navigation-url?address=%E4%B8%9C%E5%9F%8E%E5%8C%BA%E5%A4%A9%E5%AE%89%E9%97%A8&city=%E5%8C%97%E4%BA%AC%E5%B8%82", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Data geosvc.Navigation `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.URL == "" || resp.Data.Links["baidu"] == "" {
		t.Fatalf("unexpected navigation: %+v", resp.Data)
	}
}

func TestDistanceFallbackEndpoint(t *testing.T) {
	r := testRouter()
	body := `{"origins":[{"lat":39.9,"lng":116.4}],"destination":{"lat":39.91,"lng":116.41},"mode":"driving"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/distance", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "fallback") {
		t.Fatalf("expected fallback source: %s", w.Body.String())
	}
}
