package geo

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	geosvc "github.com/Allinost/go-backend-core/internal/services/geo"
	"github.com/gin-gonic/gin"
)

func testRouter() *gin.Engine {
	return testRouterWithConfig(geosvc.Config{})
}

func testRouterWithConfig(cfg geosvc.Config) *gin.Engine {
	gin.SetMode(gin.TestMode)
	svc := geosvc.NewService(nil, cfg)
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

func TestDistanceOriginsLimit(t *testing.T) {
	r := testRouter()
	origins := make([]geosvc.Point, maxDistanceOrigins+1)
	for i := range origins {
		origins[i] = geosvc.Point{Lat: 39.9, Lng: 116.4}
	}
	raw, err := json.Marshal(DistanceReq{
		Origins:     origins,
		Destination: geosvc.Point{Lat: 39.91, Lng: 116.41},
		Mode:        "driving",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geo/distance", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("超过上限应返回 400，status=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "100") {
		t.Fatalf("错误信息应包含上限 100: %s", w.Body.String())
	}

	raw, err = json.Marshal(DistanceReq{
		Origins:     origins[:maxDistanceOrigins],
		Destination: geosvc.Point{Lat: 39.91, Lng: 116.41},
		Mode:        "driving",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/geo/distance", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("上限内应成功，status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestTileProxyValidatesContentTypeAndSize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	png := []byte{0x89, 0x50, 0x4e, 0x47}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/0/0/0":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/1/0/0":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<html>blocked</html>"))
		case "/2/0/0":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(bytes.Repeat([]byte{1}, int(maxTileResponseBytes)+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	r := testRouterWithConfig(geosvc.Config{TileURL: upstream.URL + "/{z}/{x}/{y}"})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/geo/tiles/0/0/0.png", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("合法瓦片应成功，status=%d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type=%q", got)
	}
	if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("缺少 nosniff: %q", got)
	}
	if got := w.Header().Get("Cache-Control"); !strings.Contains(got, "max-age=86400") {
		t.Fatalf("Cache-Control=%q", got)
	}
	if !bytes.Equal(w.Body.Bytes(), png) {
		t.Fatalf("瓦片内容不一致: %x", w.Body.Bytes())
	}

	for _, path := range []string{"/api/v1/geo/tiles/1/0/0.png", "/api/v1/geo/tiles/2/0/0.png"} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusBadGateway {
			t.Fatalf("%s 应被拒绝为 502，实际 status=%d", path, w.Code)
		}
	}
}
