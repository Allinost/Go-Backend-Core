package geo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	pkgnet "github.com/Allinost/go-backend-core/pkg/net"
)

// OSMConfig 自部署 OSM 栈配置。
type OSMConfig struct {
	NominatimURL string
	OSRMURL      string
	OverpassURL  string
	TileURL      string
	UserAgent    string
}

// OSMProvider 自部署 OpenStreetMap 栈适配：
//   - Nominatim：地理编码 / 逆地理编码 / POI 兜底
//   - OSRM：距离矩阵 / 路线
//   - Overpass：附近 POI（城市中心附近搜索）
type OSMProvider struct {
	client       *pkgnet.HTTPClient
	nominatimURL string
	osrmURL      string
	overpassURL  string
}

// NewOSMProvider 创建 OSM provider。
func NewOSMProvider(client *pkgnet.HTTPClient, cfg OSMConfig) *OSMProvider {
	return &OSMProvider{
		client:       client,
		nominatimURL: strings.TrimRight(strings.TrimSpace(cfg.NominatimURL), "/"),
		osrmURL:      strings.TrimRight(strings.TrimSpace(cfg.OSRMURL), "/"),
		overpassURL:  strings.TrimSpace(cfg.OverpassURL),
	}
}

// Name 返回 provider 名称。
func (p *OSMProvider) Name() string { return "osm" }

func (p *OSMProvider) nominatimAvailable() bool { return p.nominatimURL != "" }
func (p *OSMProvider) osrmAvailable() bool      { return p.osrmURL != "" }

// Geocode 地址转坐标（Nominatim /search）。
func (p *OSMProvider) Geocode(ctx context.Context, address, city string) ([]GeocodeResult, error) {
	if !p.nominatimAvailable() {
		return nil, fmt.Errorf("osm: 未配置 Nominatim URL")
	}
	q := strings.TrimSpace(address)
	if city != "" {
		q = strings.TrimSpace(q + " " + city)
	}
	params := url.Values{}
	params.Set("q", q)
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	params.Set("limit", "10")
	params.Set("accept-language", "zh-CN,zh,en")

	var items []nominatimPlace
	if err := p.getJSON(ctx, p.nominatimURL+"/search?"+params.Encode(), &items); err != nil {
		return nil, err
	}
	out := make([]GeocodeResult, 0, len(items))
	for _, item := range items {
		point, err := parseNominatimPoint(item.Lat, item.Lon)
		if err != nil {
			continue
		}
		out = append(out, GeocodeResult{
			Address:          item.DisplayName,
			FormattedAddress: item.DisplayName,
			Province:         firstNonEmpty(item.Address.State, item.Address.Province, item.Address.Region),
			City:             firstNonEmpty(item.Address.City, item.Address.Town, item.Address.County, item.Address.Municipality),
			District:         firstNonEmpty(item.Address.CityDistrict, item.Address.District, item.Address.Suburb),
			Street:           firstNonEmpty(item.Address.Road, item.Address.Pedestrian, item.Address.Neighbourhood),
			Level:            item.Addresstype,
			Location:         point,
			Provider:         p.Name(),
		})
	}
	return out, nil
}

// ReverseGeocode 坐标转地址（Nominatim /reverse）。
func (p *OSMProvider) ReverseGeocode(ctx context.Context, point Point) (*GeocodeResult, error) {
	if !p.nominatimAvailable() {
		return nil, fmt.Errorf("osm: 未配置 Nominatim URL")
	}
	params := url.Values{}
	params.Set("lat", strconv.FormatFloat(point.Lat, 'f', 7, 64))
	params.Set("lon", strconv.FormatFloat(point.Lng, 'f', 7, 64))
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	params.Set("accept-language", "zh-CN,zh,en")

	var item nominatimPlace
	if err := p.getJSON(ctx, p.nominatimURL+"/reverse?"+params.Encode(), &item); err != nil {
		return nil, err
	}
	return &GeocodeResult{
		Address:          item.DisplayName,
		FormattedAddress: item.DisplayName,
		Province:         firstNonEmpty(item.Address.State, item.Address.Province, item.Address.Region),
		City:             firstNonEmpty(item.Address.City, item.Address.Town, item.Address.County, item.Address.Municipality),
		District:         firstNonEmpty(item.Address.CityDistrict, item.Address.District, item.Address.Suburb),
		Street:           firstNonEmpty(item.Address.Road, item.Address.Pedestrian, item.Address.Neighbourhood),
		Level:            "regeo",
		Location:         point,
		Provider:         p.Name(),
	}, nil
}

// SearchPOI 优先用 Overpass 在城市中心附近搜索；失败时回退 Nominatim 文本搜索。
func (p *OSMProvider) SearchPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error) {
	if p.overpassURL != "" && city != "" {
		if center, err := p.cityCenter(ctx, city); err == nil {
			if items, err := p.searchOverpass(ctx, keyword, center, limit); err == nil && len(items) > 0 {
				return items, nil
			}
		}
	}
	return p.searchNominatimPOI(ctx, keyword, city, limit)
}

func (p *OSMProvider) cityCenter(ctx context.Context, city string) (Point, error) {
	items, err := p.Geocode(ctx, city, "")
	if err != nil {
		return Point{}, err
	}
	if len(items) == 0 {
		return Point{}, fmt.Errorf("osm: 城市中心未找到: %s", city)
	}
	return items[0].Location, nil
}

func (p *OSMProvider) searchOverpass(ctx context.Context, keyword string, center Point, limit int) ([]Place, error) {
	kw := strings.ReplaceAll(strings.ReplaceAll(keyword, `\`, `\\`), `"`, `\"`)
	query := fmt.Sprintf(`[out:json][timeout:15];
(
  node["name"~"%s",i](around:8000,%.7f,%.7f);
  way["name"~"%s",i](around:8000,%.7f,%.7f);
  relation["name"~"%s",i](around:8000,%.7f,%.7f);
);
out center %d;`, kw, center.Lat, center.Lng, kw, center.Lat, center.Lng, kw, center.Lat, center.Lng, limit)

	resp, err := p.client.Post(ctx, p.overpassURL, []byte("data="+url.QueryEscape(query)), "application/x-www-form-urlencoded")
	if err != nil {
		return nil, fmt.Errorf("osm: Overpass 请求失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("osm: Overpass HTTP %d", resp.StatusCode)
	}
	var raw overpassResp
	if err := json.Unmarshal(resp.Body, &raw); err != nil {
		return nil, fmt.Errorf("osm: Overpass 解析失败: %w", err)
	}
	items := make([]Place, 0, len(raw.Elements))
	for _, el := range raw.Elements {
		lat, lon := el.Lat, el.Lon
		if lat == 0 && lon == 0 && el.Center != nil {
			lat, lon = el.Center.Lat, el.Center.Lon
		}
		if lat == 0 && lon == 0 {
			continue
		}
		name := el.Tags["name"]
		if name == "" {
			name = keyword
		}
		items = append(items, Place{
			ID:       fmt.Sprintf("%s/%d", el.Type, el.ID),
			Name:     name,
			Address:  firstNonEmpty(el.Tags["addr:full"], el.Tags["addr:street"], el.Tags["addr:city"]),
			City:     firstNonEmpty(el.Tags["addr:city"], el.Tags["addr:town"]),
			District: firstNonEmpty(el.Tags["addr:district"], el.Tags["addr:suburb"]),
			Type:     firstNonEmpty(el.Tags["amenity"], el.Tags["shop"], el.Tags["tourism"], el.Tags["leisure"]),
			Location: Point{Lat: lat, Lng: lon},
			Provider: p.Name(),
		})
	}
	return items, nil
}

func (p *OSMProvider) searchNominatimPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error) {
	if !p.nominatimAvailable() {
		return nil, fmt.Errorf("osm: 未配置 Nominatim/Overpass URL")
	}
	q := strings.TrimSpace(keyword)
	if city != "" {
		q = strings.TrimSpace(q + " " + city)
	}
	params := url.Values{}
	params.Set("q", q)
	params.Set("format", "jsonv2")
	params.Set("addressdetails", "1")
	params.Set("limit", strconv.Itoa(limit))
	params.Set("accept-language", "zh-CN,zh,en")
	var items []nominatimPlace
	if err := p.getJSON(ctx, p.nominatimURL+"/search?"+params.Encode(), &items); err != nil {
		return nil, err
	}
	out := make([]Place, 0, len(items))
	for _, item := range items {
		point, err := parseNominatimPoint(item.Lat, item.Lon)
		if err != nil {
			continue
		}
		out = append(out, Place{
			ID:       fmt.Sprintf("%s/%d", item.OSMType, item.OSMID),
			Name:     firstNonEmpty(item.Name, item.DisplayName),
			Address:  item.DisplayName,
			City:     firstNonEmpty(item.Address.City, item.Address.Town, item.Address.County),
			District: firstNonEmpty(item.Address.CityDistrict, item.Address.District, item.Address.Suburb),
			Type:     firstNonEmpty(item.Type, item.Class),
			Location: point,
			Provider: p.Name(),
		})
	}
	return out, nil
}

// Distance OSRM 距离矩阵（多起点单终点）。
func (p *OSMProvider) Distance(ctx context.Context, origins []Point, destination Point, mode string) ([]Distance, error) {
	if !p.osrmAvailable() {
		return nil, fmt.Errorf("osm: 未配置 OSRM URL")
	}
	coords := make([]string, 0, len(origins)+1)
	for _, o := range origins {
		coords = append(coords, osrmCoord(o))
	}
	coords = append(coords, osrmCoord(destination))
	destIndex := len(origins)
	endpoint := fmt.Sprintf("%s/table/v1/%s/%s?annotations=distance,duration", p.osrmURL, osrmProfile(mode), strings.Join(coords, ";"))
	var raw osrmTableResp
	if err := p.getJSON(ctx, endpoint, &raw); err != nil {
		return nil, err
	}
	if raw.Code != "Ok" {
		return nil, fmt.Errorf("osm: OSRM table %s: %s", raw.Code, raw.Message)
	}
	items := make([]Distance, 0, len(origins))
	for i := range origins {
		distance, duration := 0.0, 0.0
		if i < len(raw.Distances) && destIndex < len(raw.Distances[i]) {
			distance = raw.Distances[i][destIndex]
		}
		if i < len(raw.Durations) && destIndex < len(raw.Durations[i]) {
			duration = raw.Durations[i][destIndex]
		}
		items = append(items, Distance{
			OriginIndex:     i,
			DestIndex:       0,
			DistanceMeters:  int(distance + 0.5),
			DurationSeconds: int(duration + 0.5),
			Source:          p.Name(),
		})
	}
	return items, nil
}

// Route OSRM 路线规划。
func (p *OSMProvider) Route(ctx context.Context, origin, destination Point, mode string) (*Route, error) {
	if !p.osrmAvailable() {
		return nil, fmt.Errorf("osm: 未配置 OSRM URL")
	}
	endpoint := fmt.Sprintf("%s/route/v1/%s/%s;%s?overview=false&steps=true&alternatives=false",
		p.osrmURL, osrmProfile(mode), osrmCoord(origin), osrmCoord(destination))
	var raw osrmRouteResp
	if err := p.getJSON(ctx, endpoint, &raw); err != nil {
		return nil, err
	}
	if raw.Code != "Ok" {
		return nil, fmt.Errorf("osm: OSRM route %s: %s", raw.Code, raw.Message)
	}
	if len(raw.Routes) == 0 {
		return nil, fmt.Errorf("osm: OSRM 路线为空")
	}
	r := raw.Routes[0]
	steps := make([]RouteStep, 0)
	for _, leg := range r.Legs {
		for _, step := range leg.Steps {
			instruction := strings.TrimSpace(step.Maneuver.Type)
			if step.Name != "" {
				instruction = strings.TrimSpace(instruction + " " + step.Name)
			}
			steps = append(steps, RouteStep{
				Instruction:     instruction,
				DistanceMeters:  int(step.Distance + 0.5),
				DurationSeconds: int(step.Duration + 0.5),
			})
		}
	}
	return &Route{
		DistanceMeters:  int(r.Distance + 0.5),
		DurationSeconds: int(r.Duration + 0.5),
		Mode:            normalizeMode(mode),
		Source:          p.Name(),
		Steps:           steps,
	}, nil
}

func (p *OSMProvider) getJSON(ctx context.Context, endpoint string, out any) error {
	resp, err := p.client.Get(ctx, endpoint)
	if err != nil {
		return fmt.Errorf("osm: 请求失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("osm: HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("osm: 解析响应失败: %w", err)
	}
	return nil
}

func osrmCoord(point Point) string {
	return fmt.Sprintf("%.7f,%.7f", point.Lng, point.Lat)
}

func osrmProfile(mode string) string {
	switch normalizeMode(mode) {
	case ModeWalking:
		return "walking"
	case ModeBicycling:
		return "cycling"
	default:
		return "driving"
	}
}

func parseNominatimPoint(lat, lon string) (Point, error) {
	la, err := strconv.ParseFloat(strings.TrimSpace(lat), 64)
	if err != nil {
		return Point{}, err
	}
	lo, err := strconv.ParseFloat(strings.TrimSpace(lon), 64)
	if err != nil {
		return Point{}, err
	}
	return Point{Lat: la, Lng: lo}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type nominatimPlace struct {
	PlaceID     int64  `json:"place_id"`
	OSMType     string `json:"osm_type"`
	OSMID       int64  `json:"osm_id"`
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Class       string `json:"class"`
	Type        string `json:"type"`
	Addresstype string `json:"addresstype"`
	Address     struct {
		State         string `json:"state"`
		Province      string `json:"province"`
		Region        string `json:"region"`
		City          string `json:"city"`
		Town          string `json:"town"`
		County        string `json:"county"`
		Municipality  string `json:"municipality"`
		CityDistrict  string `json:"city_district"`
		District      string `json:"district"`
		Suburb        string `json:"suburb"`
		Road          string `json:"road"`
		Pedestrian    string `json:"pedestrian"`
		Neighbourhood string `json:"neighbourhood"`
	} `json:"address"`
}

type overpassResp struct {
	Elements []struct {
		Type   string  `json:"type"`
		ID     int64   `json:"id"`
		Lat    float64 `json:"lat"`
		Lon    float64 `json:"lon"`
		Center *struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		} `json:"center"`
		Tags map[string]string `json:"tags"`
	} `json:"elements"`
}

type osrmTableResp struct {
	Code      string      `json:"code"`
	Message   string      `json:"message"`
	Distances [][]float64 `json:"distances"`
	Durations [][]float64 `json:"durations"`
}

type osrmRouteResp struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Routes  []struct {
		Distance float64 `json:"distance"`
		Duration float64 `json:"duration"`
		Legs     []struct {
			Steps []struct {
				Distance float64 `json:"distance"`
				Duration float64 `json:"duration"`
				Name     string  `json:"name"`
				Maneuver struct {
					Type string `json:"type"`
				} `json:"maneuver"`
			} `json:"steps"`
		} `json:"legs"`
	} `json:"routes"`
}
