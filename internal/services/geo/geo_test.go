package geo

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	geocodeCalls int
	distanceErr  error
	routeErr     error
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) Geocode(ctx context.Context, address, city string) ([]GeocodeResult, error) {
	f.geocodeCalls++
	return []GeocodeResult{{Address: address, City: city, Provider: f.Name()}}, nil
}
func (f *fakeProvider) ReverseGeocode(ctx context.Context, point Point) (*GeocodeResult, error) {
	return &GeocodeResult{Address: "reverse", Location: point, Provider: f.Name()}, nil
}
func (f *fakeProvider) SearchPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error) {
	return []Place{{Name: keyword, City: city, Provider: f.Name()}}, nil
}
func (f *fakeProvider) Distance(ctx context.Context, origins []Point, destination Point, mode string) ([]Distance, error) {
	if f.distanceErr != nil {
		return nil, f.distanceErr
	}
	out := make([]Distance, len(origins))
	for i := range origins {
		out[i] = Distance{OriginIndex: i, DistanceMeters: 100, DurationSeconds: 10, Source: f.Name()}
	}
	return out, nil
}
func (f *fakeProvider) Route(ctx context.Context, origin, destination Point, mode string) (*Route, error) {
	if f.routeErr != nil {
		return nil, f.routeErr
	}
	return &Route{DistanceMeters: 100, DurationSeconds: 10, Mode: mode, Source: f.Name()}, nil
}

func TestDistanceFallsBackWithoutProvider(t *testing.T) {
	svc := NewService(nil, Config{CacheTTL: time.Minute})
	items, err := svc.Distance(context.Background(), []Point{{Lat: 39.9, Lng: 116.4}}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving)
	if err != nil {
		t.Fatalf("Distance: %v", err)
	}
	if len(items) != 1 || items[0].Source != SourceFallback || items[0].DistanceMeters <= 0 {
		t.Fatalf("unexpected fallback result: %+v", items)
	}
}

func TestDistanceFallsBackOnProviderError(t *testing.T) {
	svc := NewService(&fakeProvider{distanceErr: errors.New("boom")}, Config{})
	items, err := svc.Distance(context.Background(), []Point{{Lat: 39.9, Lng: 116.4}}, Point{Lat: 39.91, Lng: 116.41}, ModeWalking)
	if err != nil {
		t.Fatalf("Distance: %v", err)
	}
	if items[0].Source != SourceFallback {
		t.Fatalf("expected fallback, got %+v", items[0])
	}
}

func TestDistanceDisableFallback(t *testing.T) {
	svc := NewService(&fakeProvider{distanceErr: errors.New("boom")}, Config{DisableFallback: true})
	_, err := svc.Distance(context.Background(), []Point{{Lat: 39.9, Lng: 116.4}}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving)
	if err == nil {
		t.Fatal("expected error when fallback disabled")
	}
}

func TestRouteFallsBack(t *testing.T) {
	svc := NewService(nil, Config{})
	item, err := svc.Route(context.Background(), Point{Lat: 39.9, Lng: 116.4}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if item.Source != SourceFallback || item.DistanceMeters <= 0 || len(item.Steps) == 0 {
		t.Fatalf("unexpected fallback route: %+v", item)
	}
}

func TestProviderCache(t *testing.T) {
	provider := &fakeProvider{}
	svc := NewService(provider, Config{CacheTTL: time.Minute})
	for i := 0; i < 2; i++ {
		if _, err := svc.Geocode(context.Background(), "天安门", "北京"); err != nil {
			t.Fatalf("Geocode: %v", err)
		}
	}
	if provider.geocodeCalls != 1 {
		t.Fatalf("expected 1 provider call, got %d", provider.geocodeCalls)
	}
}

func TestProviderMetrics(t *testing.T) {
	provider := &fakeProvider{}
	svc := NewService(provider, Config{CacheTTL: time.Minute})
	ctx := context.Background()
	if _, err := svc.Geocode(ctx, "天安门", "北京"); err != nil {
		t.Fatalf("geocode: %v", err)
	}
	if _, err := svc.Geocode(ctx, "天安门", "北京"); err != nil {
		t.Fatalf("geocode cached: %v", err)
	}
	if _, err := svc.SearchPOI(ctx, "故宫", "北京", 5); err != nil {
		t.Fatalf("poi: %v", err)
	}
	if _, err := svc.Distance(ctx, []Point{{Lat: 39.9, Lng: 116.4}}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving); err != nil {
		t.Fatalf("distance: %v", err)
	}
	if _, err := svc.Route(ctx, Point{Lat: 39.9, Lng: 116.4}, Point{Lat: 39.91, Lng: 116.41}, ModeDriving); err != nil {
		t.Fatalf("route: %v", err)
	}
	metrics := svc.Metrics()
	if metrics.Provider != "fake" || metrics.GeocodeTotal != 2 || metrics.GeocodeCacheHits != 1 {
		t.Fatalf("unexpected geocode metrics: %+v", metrics)
	}
	if metrics.POITotal != 1 || metrics.DistanceTotal != 1 || metrics.RouteTotal != 1 || metrics.ProviderCalls != 4 {
		t.Fatalf("unexpected metrics: %+v", metrics)
	}
}

func TestGeocodeWithoutProvider(t *testing.T) {
	svc := NewService(nil, Config{})
	_, err := svc.Geocode(context.Background(), "天安门", "")
	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("expected ErrProviderUnavailable, got %v", err)
	}
}

func TestNavigationURL(t *testing.T) {
	svc := NewService(nil, Config{DefaultCoordinate: "gcj02"})
	nav, err := svc.NavigationURL(nil, Point{Lat: 39.9087, Lng: 116.3975}, "天安门", ModeWalking, "")
	if err != nil {
		t.Fatalf("NavigationURL: %v", err)
	}
	if nav.Provider != "amap" || !strings.Contains(nav.URL, "position=116.397500,39.908700") {
		t.Fatalf("unexpected nav: %+v", nav)
	}
	if !strings.Contains(nav.URL, "%E5%A4%A9%E5%AE%89%E9%97%A8") {
		t.Fatalf("name not escaped: %s", nav.URL)
	}
	if len(nav.Links) != 4 || !strings.Contains(nav.Links["baidu"], "39.908700,116.397500") {
		t.Fatalf("unexpected links: %+v", nav.Links)
	}

	from := Point{Lat: 39.9, Lng: 116.4}
	nav, err = svc.NavigationURL(&from, Point{Lat: 39.9087, Lng: 116.3975}, "", ModeDriving, "apple")
	if err != nil {
		t.Fatalf("NavigationURL: %v", err)
	}
	if nav.Platform != "apple" || !strings.Contains(nav.URL, "saddr=116.400000,39.900000") {
		t.Fatalf("unexpected navigation url: %+v", nav)
	}
}

func TestNavigationByAddress(t *testing.T) {
	svc := NewService(nil, Config{})
	nav, err := svc.NavigationByAddress("东城区天安门", "北京市", "天安门", "")
	if err != nil {
		t.Fatalf("NavigationByAddress: %v", err)
	}
	if nav.Provider != "amap" || !strings.Contains(nav.URL, "uri.amap.com/search") {
		t.Fatalf("unexpected nav: %+v", nav)
	}
	if !strings.Contains(nav.Links["amap"], "%E5%8C%97%E4%BA%AC%E5%B8%82") {
		t.Fatalf("city/address not encoded: %s", nav.Links["amap"])
	}
}

func TestRegions(t *testing.T) {
	store, err := DefaultRegions()
	if err != nil {
		t.Fatalf("DefaultRegions: %v", err)
	}
	provinces := store.Regions("")
	if len(provinces) < 30 {
		t.Fatalf("expected >=30 provinces, got %d", len(provinces))
	}
	if store.Name("110000") != "北京市" {
		t.Fatalf("unexpected province name: %s", store.Name("110000"))
	}
	cities := store.Regions("110000")
	if len(cities) == 0 || !cities[0].HasChildren {
		t.Fatalf("unexpected cities: %+v", cities)
	}
	districts := store.Regions("110100")
	if len(districts) == 0 {
		t.Fatalf("expected districts")
	}
	found := false
	for _, item := range districts {
		if item.Name == "东城区" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("东城区 not found in %+v", districts)
	}
}

func TestHaversineMeters(t *testing.T) {
	// 北京天安门 -> 故宫，约 1km 量级
	meters := HaversineMeters(Point{Lat: 39.9087, Lng: 116.3975}, Point{Lat: 39.9163, Lng: 116.3972})
	if meters < 700 || meters > 1000 {
		t.Fatalf("unexpected distance: %.2f", meters)
	}
}
