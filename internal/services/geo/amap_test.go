package geo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pkgnet "github.com/Allinost/go-backend-core/pkg/net"
)

func TestAMapGeocode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v3/geocode/geo" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("key") != "test-key" {
			t.Errorf("missing key")
		}
		_, _ = w.Write([]byte(`{
			"status":"1","info":"OK","infocode":"10000",
			"geocodes":[
				{"formatted_address":"北京市东城区天安门","province":"北京市","city":[],"district":"东城区","street":"","level":"兴趣点","location":"116.397499,39.908722"}
			]
		}`))
	}))
	defer server.Close()

	provider := NewAMapProvider(pkgnet.NewHTTPClient(pkgnet.DefaultHTTPConfig()), "test-key", server.URL)
	items, err := provider.Geocode(context.Background(), "天安门", "北京")
	if err != nil {
		t.Fatalf("Geocode: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	item := items[0]
	if item.City != "" || item.District != "东城区" || item.Location.Lat != 39.908722 || item.Location.Lng != 116.397499 {
		t.Fatalf("unexpected item: %+v", item)
	}
}

func TestAMapDistance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v3/distance") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"status":"1","info":"OK","infocode":"10000",
			"results":[{"origin_id":"1","dest_id":"1","distance":"1234","duration":"300"}]
		}`))
	}))
	defer server.Close()

	provider := NewAMapProvider(pkgnet.NewHTTPClient(pkgnet.DefaultHTTPConfig()), "test-key", server.URL)
	items, err := provider.Distance(context.Background(), []Point{{Lat: 39.9, Lng: 116.4}}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving)
	if err != nil {
		t.Fatalf("Distance: %v", err)
	}
	if len(items) != 1 || items[0].DistanceMeters != 1234 || items[0].DurationSeconds != 300 {
		t.Fatalf("unexpected distance: %+v", items)
	}
	if items[0].OriginIndex != 0 || items[0].DestIndex != 0 {
		t.Fatalf("expected 0-based indexes: %+v", items[0])
	}
}

func TestAMapRoute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"status":"1","info":"OK","infocode":"10000",
			"route":{"paths":[{"distance":"1500","duration":"600","steps":[{"instruction":"向东","distance":"1500","duration":"600"}]}]}
		}`))
	}))
	defer server.Close()

	provider := NewAMapProvider(pkgnet.NewHTTPClient(pkgnet.DefaultHTTPConfig()), "test-key", server.URL)
	item, err := provider.Route(context.Background(), Point{Lat: 39.9, Lng: 116.4}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if item.DistanceMeters != 1500 || item.DurationSeconds != 600 || len(item.Steps) != 1 {
		t.Fatalf("unexpected route: %+v", item)
	}
}

func TestAMapErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"0","info":"INVALID_USER_KEY","infocode":"10001"}`))
	}))
	defer server.Close()

	provider := NewAMapProvider(pkgnet.NewHTTPClient(pkgnet.DefaultHTTPConfig()), "bad-key", server.URL)
	_, err := provider.Geocode(context.Background(), "天安门", "")
	if err == nil || !strings.Contains(err.Error(), "INVALID_USER_KEY") {
		t.Fatalf("expected amap error, got %v", err)
	}
}
