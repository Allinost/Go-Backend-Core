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

const defaultAMapBaseURL = "https://restapi.amap.com"

// AMapProvider 高德 Web 服务适配。
// 文档：https://lbs.amap.com/api/webservice/summary
type AMapProvider struct {
	client  *pkgnet.HTTPClient
	key     string
	baseURL string
}

// NewAMapProvider 创建高德 provider；key 为空时返回 provider，但调用会报错。
func NewAMapProvider(client *pkgnet.HTTPClient, key, baseURL string) *AMapProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultAMapBaseURL
	}
	return &AMapProvider{
		client:  client,
		key:     strings.TrimSpace(key),
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

// Name 返回 provider 名称。
func (p *AMapProvider) Name() string { return "amap" }

// Geocode 地址转坐标。
func (p *AMapProvider) Geocode(ctx context.Context, address, city string) ([]GeocodeResult, error) {
	params := url.Values{}
	params.Set("address", address)
	if city != "" {
		params.Set("city", city)
	}
	var resp amapGeocodeResp
	if err := p.get(ctx, "/v3/geocode/geo", params, &resp); err != nil {
		return nil, err
	}
	items := make([]GeocodeResult, 0, len(resp.Geocodes))
	for _, item := range resp.Geocodes {
		location, err := parseAMapLocation(string(item.Location))
		if err != nil {
			continue
		}
		items = append(items, GeocodeResult{
			Address:          string(item.FormattedAddress),
			FormattedAddress: string(item.FormattedAddress),
			Province:         string(item.Province),
			City:             string(item.City),
			District:         string(item.District),
			Street:           string(item.Street),
			Level:            string(item.Level),
			Location:         location,
			Provider:         p.Name(),
		})
	}
	return items, nil
}

// ReverseGeocode 坐标转地址。
func (p *AMapProvider) ReverseGeocode(ctx context.Context, point Point) (*GeocodeResult, error) {
	params := url.Values{}
	params.Set("location", formatPoint(point))
	var resp amapRegeoResp
	if err := p.get(ctx, "/v3/geocode/regeo", params, &resp); err != nil {
		return nil, err
	}
	item := resp.Regeocode
	return &GeocodeResult{
		Address:          string(item.FormattedAddress),
		FormattedAddress: string(item.FormattedAddress),
		Province:         string(item.AddressComponent.Province),
		City:             string(item.AddressComponent.City),
		District:         string(item.AddressComponent.District),
		Street:           string(item.AddressComponent.Township),
		Level:            "regeo",
		Location:         point,
		Provider:         p.Name(),
	}, nil
}

// SearchPOI 搜索地点。
func (p *AMapProvider) SearchPOI(ctx context.Context, keyword, city string, limit int) ([]Place, error) {
	params := url.Values{}
	params.Set("keywords", keyword)
	params.Set("offset", strconv.Itoa(limit))
	params.Set("page", "1")
	params.Set("extensions", "base")
	if city != "" {
		params.Set("city", city)
		params.Set("citylimit", "false")
	}
	var resp amapPOIResp
	if err := p.get(ctx, "/v3/place/text", params, &resp); err != nil {
		return nil, err
	}
	items := make([]Place, 0, len(resp.POIs))
	for _, item := range resp.POIs {
		location, err := parseAMapLocation(string(item.Location))
		if err != nil {
			continue
		}
		items = append(items, Place{
			ID:       string(item.ID),
			Name:     string(item.Name),
			Address:  string(item.Address),
			City:     string(item.CityName),
			District: string(item.ADName),
			Type:     string(item.Type),
			Location: location,
			Provider: p.Name(),
		})
	}
	return items, nil
}

// Distance 距离测量（高德 /v3/distance 支持多起点单终点）。
func (p *AMapProvider) Distance(ctx context.Context, origins []Point, destination Point, mode string) ([]Distance, error) {
	params := url.Values{}
	params.Set("origins", formatPoints(origins))
	params.Set("destination", formatPoint(destination))
	params.Set("type", amapDistanceType(mode))
	var resp amapDistanceResp
	if err := p.get(ctx, "/v3/distance", params, &resp); err != nil {
		return nil, err
	}
	items := make([]Distance, 0, len(resp.Results))
	for _, item := range resp.Results {
		originIndex, _ := strconv.Atoi(string(item.OriginID))
		destIndex, _ := strconv.Atoi(string(item.DestID))
		if originIndex > 0 {
			originIndex--
		}
		if destIndex > 0 {
			destIndex--
		}
		meters, _ := strconv.Atoi(string(item.Distance))
		duration, _ := strconv.Atoi(string(item.Duration))
		items = append(items, Distance{
			OriginIndex:     originIndex,
			DestIndex:       destIndex,
			DistanceMeters:  meters,
			DurationSeconds: duration,
			Source:          p.Name(),
		})
	}
	return items, nil
}

// Route 路线规划。
func (p *AMapProvider) Route(ctx context.Context, origin, destination Point, mode string) (*Route, error) {
	mode = normalizeMode(mode)
	path := "/v3/direction/driving"
	if mode == ModeWalking {
		path = "/v3/direction/walking"
	}
	if mode == ModeBicycling {
		path = "/v4/direction/bicycling"
	}
	params := url.Values{}
	params.Set("origin", formatPoint(origin))
	params.Set("destination", formatPoint(destination))
	params.Set("extensions", "base")
	if mode == ModeDriving {
		params.Set("strategy", "0")
	}
	var raw struct {
		amapBase
		Route *amapRoute `json:"route"`
		Data  *amapRoute `json:"data"`
	}
	if err := p.get(ctx, path, params, &raw); err != nil {
		return nil, err
	}
	selected := raw.Route
	if selected == nil {
		selected = raw.Data
	}
	if selected == nil || len(selected.Paths) == 0 {
		return nil, fmt.Errorf("amap: 路线为空")
	}
	pathItem := selected.Paths[0]
	distance, _ := strconv.Atoi(string(pathItem.Distance))
	duration, _ := strconv.Atoi(string(pathItem.Duration))
	steps := make([]RouteStep, 0, len(pathItem.Steps))
	for _, step := range pathItem.Steps {
		stepDistance, _ := strconv.Atoi(string(step.Distance))
		stepDuration, _ := strconv.Atoi(string(step.Duration))
		steps = append(steps, RouteStep{
			Instruction:     string(step.Instruction),
			DistanceMeters:  stepDistance,
			DurationSeconds: stepDuration,
		})
	}
	return &Route{
		DistanceMeters:  distance,
		DurationSeconds: duration,
		Mode:            mode,
		Source:          p.Name(),
		Steps:           steps,
	}, nil
}

func (p *AMapProvider) get(ctx context.Context, path string, params url.Values, out any) error {
	if p.key == "" {
		return fmt.Errorf("amap: 未配置 AMAP key")
	}
	params.Set("key", p.key)
	params.Set("output", "json")
	resp, err := p.client.Get(ctx, p.baseURL+path+"?"+params.Encode())
	if err != nil {
		return fmt.Errorf("amap: 请求失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("amap: HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(resp.Body, out); err != nil {
		return fmt.Errorf("amap: 解析响应失败: %w", err)
	}
	var base amapBase
	if err := json.Unmarshal(resp.Body, &base); err == nil {
		if base.Status != "" && base.Status != "1" {
			return fmt.Errorf("amap: %s (%s)", base.Info, base.InfoCode)
		}
	}
	return nil
}

type amapBase struct {
	Status   string `json:"status"`
	Info     string `json:"info"`
	InfoCode string `json:"infocode"`
}

// amapText 兼容高德返回 string 或 [] 的字段（city/district 等有时为空数组）。
type amapText string

func (t *amapText) UnmarshalJSON(data []byte) error {
	value := strings.TrimSpace(string(data))
	if value == "" || value == "null" {
		*t = ""
		return nil
	}
	if value[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*t = amapText(s)
		return nil
	}
	if value[0] == '[' {
		var arr []string
		if err := json.Unmarshal(data, &arr); err != nil {
			return err
		}
		*t = amapText(strings.Join(arr, ""))
		return nil
	}
	*t = ""
	return nil
}

type amapGeocodeResp struct {
	amapBase
	Geocodes []struct {
		FormattedAddress amapText `json:"formatted_address"`
		Province         amapText `json:"province"`
		City             amapText `json:"city"`
		District         amapText `json:"district"`
		Street           amapText `json:"street"`
		Level            amapText `json:"level"`
		Location         amapText `json:"location"`
	} `json:"geocodes"`
}

type amapRegeoResp struct {
	amapBase
	Regeocode struct {
		FormattedAddress amapText `json:"formatted_address"`
		AddressComponent struct {
			Province amapText `json:"province"`
			City     amapText `json:"city"`
			District amapText `json:"district"`
			Township amapText `json:"township"`
		} `json:"addressComponent"`
	} `json:"regeocode"`
}

type amapPOIResp struct {
	amapBase
	POIs []struct {
		ID       amapText `json:"id"`
		Name     amapText `json:"name"`
		Address  amapText `json:"address"`
		CityName amapText `json:"cityname"`
		ADName   amapText `json:"adname"`
		Type     amapText `json:"type"`
		Location amapText `json:"location"`
	} `json:"pois"`
}

type amapDistanceResp struct {
	amapBase
	Results []struct {
		OriginID amapText `json:"origin_id"`
		DestID   amapText `json:"dest_id"`
		Distance amapText `json:"distance"`
		Duration amapText `json:"duration"`
	} `json:"results"`
}

type amapRoute struct {
	Paths []struct {
		Distance amapText `json:"distance"`
		Duration amapText `json:"duration"`
		Steps    []struct {
			Instruction amapText `json:"instruction"`
			Distance    amapText `json:"distance"`
			Duration    amapText `json:"duration"`
		} `json:"steps"`
	} `json:"paths"`
}

func parseAMapLocation(value string) (Point, error) {
	parts := strings.Split(value, ",")
	if len(parts) != 2 {
		return Point{}, fmt.Errorf("amap: 坐标格式错误 %q", value)
	}
	lng, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil {
		return Point{}, err
	}
	lat, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil {
		return Point{}, err
	}
	return Point{Lat: lat, Lng: lng}, nil
}

func amapDistanceType(mode string) string {
	switch normalizeMode(mode) {
	case ModeWalking:
		return "3"
	default:
		return "1"
	}
}
