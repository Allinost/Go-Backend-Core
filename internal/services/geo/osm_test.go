package geo

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pkgnet "github.com/Allinost/go-backend-core/pkg/net"
)

func newOSMTestProvider(t *testing.T) *OSMProvider {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query().Get("q")
		switch {
		case strings.Contains(q, "故宫"):
			fmt.Fprint(w, `[{"place_id":1,"osm_type":"node","osm_id":2,"lat":"39.9174","lon":"116.3908","name":"故宫博物院","display_name":"故宫博物院, 北京市","address":{"city":"北京市","city_district":"东城区"},"class":"tourism","type":"museum"}]`)
		default:
			fmt.Fprint(w, `[{"place_id":3,"osm_type":"relation","osm_id":4,"lat":"39.9075","lon":"116.3913","name":"天安门","display_name":"天安门, 北京市","addresstype":"historic","address":{"state":"北京市","city":"北京市","district":"东城区","road":"西长安街"}}]`)
		}
	})
	mux.HandleFunc("/reverse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"place_id":5,"lat":"39.9087","lon":"116.3975","display_name":"皇史宬, 南池子大街, 北京市","address":{"state":"北京市","city":"北京市","district":"东城区","road":"南池子大街"}}`)
	})
	mux.HandleFunc("/table/v1/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":"Ok","distances":[[0,0,1700],[0,0,3900],[0,0,0]],"durations":[[0,0,160],[0,0,260],[0,0,0]]}`)
	})
	mux.HandleFunc("/route/v1/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":"Ok","routes":[{"distance":1776.4,"duration":169.2,"legs":[{"steps":[{"distance":566.2,"duration":55.1,"name":"南池子大街","maneuver":{"type":"depart"}},{"distance":312.0,"duration":23.0,"name":"东华门大街","maneuver":{"type":"turn"}}]}]}]}`)
	})
	mux.HandleFunc("/interpreter", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"elements":[{"type":"node","id":3884441391,"lat":39.9174311,"lon":116.3907817,"tags":{"name":"故宫博物院","amenity":"museum","addr:city":"北京市"}}]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client := pkgnet.NewHTTPClient(pkgnet.HTTPConfig{Timeout: 2 * time.Second, DefaultHeaders: map[string]string{"User-Agent": "test-agent"}})
	return NewOSMProvider(client, OSMConfig{
		NominatimURL: srv.URL,
		OSRMURL:      srv.URL,
		OverpassURL:  srv.URL + "/interpreter",
		UserAgent:    "test-agent",
	})
}

func TestOSMProviderGeocodeReverse(t *testing.T) {
	p := newOSMTestProvider(t)
	ctx := context.Background()

	items, err := p.Geocode(ctx, "天安门", "北京")
	if err != nil {
		t.Fatalf("geocode: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("geocode len=%d", len(items))
	}
	if items[0].Provider != "osm" || items[0].Location.Lat != 39.9075 || items[0].City != "北京市" {
		t.Fatalf("unexpected geocode: %+v", items[0])
	}

	rev, err := p.ReverseGeocode(ctx, Point{Lat: 39.9087, Lng: 116.3975})
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	if rev.District != "东城区" || rev.Street != "南池子大街" || rev.Provider != "osm" {
		t.Fatalf("unexpected reverse: %+v", rev)
	}
}

func TestOSMProviderDistanceRoute(t *testing.T) {
	p := newOSMTestProvider(t)
	ctx := context.Background()
	dest := Point{Lat: 39.915, Lng: 116.410}

	distances, err := p.Distance(ctx, []Point{{Lat: 39.9087, Lng: 116.3975}, {Lat: 39.90, Lng: 116.39}}, dest, ModeDriving)
	if err != nil {
		t.Fatalf("distance: %v", err)
	}
	if len(distances) != 2 || distances[0].DistanceMeters != 1700 || distances[1].DurationSeconds != 260 {
		t.Fatalf("unexpected distances: %+v", distances)
	}

	route, err := p.Route(ctx, Point{Lat: 39.9087, Lng: 116.3975}, dest, ModeDriving)
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	if route.DistanceMeters != 1776 || route.DurationSeconds != 169 || len(route.Steps) != 2 {
		t.Fatalf("unexpected route: %+v", route)
	}
	if route.Steps[0].Instruction != "depart 南池子大街" {
		t.Fatalf("unexpected instruction: %q", route.Steps[0].Instruction)
	}
}

func TestOSMProviderSearchPOI(t *testing.T) {
	p := newOSMTestProvider(t)
	ctx := context.Background()

	items, err := p.SearchPOI(ctx, "故宫", "北京", 5)
	if err != nil {
		t.Fatalf("poi: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected poi results")
	}
	if items[0].ID != "node/3884441391" || items[0].Name != "故宫博物院" {
		t.Fatalf("unexpected poi: %+v", items[0])
	}
	if items[0].Location.Lat == 0 || items[0].Provider != "osm" {
		t.Fatalf("unexpected poi location: %+v", items[0])
	}
}

func TestOSMProviderMissingURLs(t *testing.T) {
	p := NewOSMProvider(pkgnet.NewHTTPClient(pkgnet.HTTPConfig{Timeout: time.Second}), OSMConfig{})
	if _, err := p.Geocode(context.Background(), "x", ""); err == nil {
		t.Fatal("expected error when nominatim url missing")
	}
	if _, err := p.Distance(context.Background(), []Point{{}}, Point{}, ModeDriving); err == nil {
		t.Fatal("expected error when osrm url missing")
	}
}
