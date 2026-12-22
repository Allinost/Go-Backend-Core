package geo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	geosvc "github.com/Allinost/go-backend-core/internal/services/geo"
	"github.com/gin-gonic/gin"
)

// Handler 地图/导航 HTTP 处理器。
type Handler struct {
	svc   *geosvc.Service
	audit *auditStore
}

// NewHandler 创建 Handler。
func NewHandler(svc *geosvc.Service) *Handler {
	return &Handler{svc: svc}
}

// SetAudit 注入审计存储。
func (h *Handler) SetAudit(audit *auditStore) { h.audit = audit }

// Provider 返回当前地图 provider 与降级状态。
// @Summary      地图 provider 状态
// @Tags         geo
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /geo/provider [get]
func (h *Handler) Provider(c *gin.Context) {
	tileURL := h.svc.Config().TileURL
	if strings.TrimSpace(tileURL) != "" {
		// 浏览器无法直接访问 Docker 内网 tile-server，统一走后端代理。
		tileURL = "/api/v1/geo/tiles/{z}/{x}/{y}"
	}
	response.Success(c, gin.H{
		"provider":           h.svc.ProviderName(),
		"disable_fallback":   h.svc.Config().DisableFallback,
		"cache_ttl":          h.svc.Config().CacheTTL.String(),
		"default_coordinate": h.svc.Config().DefaultCoordinate,
		"tile_url":           tileURL,
	})
}

var tileHTTPClient = &http.Client{Timeout: 12 * time.Second}

const (
	maxDistanceOrigins         = 100
	maxTileResponseBytes int64 = 2 << 20 // 2 MiB
)

// TileStatus 探测瓦片上游是否已就绪（z0/x0/y0）。
// @Summary      瓦片状态
// @Tags         geo
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /geo/tile-status [get]
func (h *Handler) TileStatus(c *gin.Context) {
	template := strings.TrimSpace(h.svc.Config().TileURL)
	if template == "" {
		response.Success(c, gin.H{"ready": false, "error": "未配置 OSM_TILE_URL"})
		return
	}
	target := strings.NewReplacer("{z}", "0", "{x}", "0", "{y}", "0").Replace(template)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		response.Success(c, gin.H{"ready": false, "error": err.Error()})
		return
	}
	req.Header.Set("User-Agent", "go-backend-core-geo/1.0")
	resp, err := tileHTTPClient.Do(req)
	if err != nil {
		response.Success(c, gin.H{"ready": false, "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	response.Success(c, gin.H{
		"ready":       resp.StatusCode == http.StatusOK,
		"status_code": resp.StatusCode,
		"url":         target,
	})
}

// Tile 代理自部署瓦片；路径不鉴权，方便前端 <img>/地图组件直接加载。
// @Summary      获取地图瓦片
// @Tags         geo
// @Produce      image/png
// @Param        z  path  int  true  "缩放级别 0-19"
// @Param        x  path  int  true  "瓦片 X 坐标"
// @Param        y  path  int  true  "瓦片 Y 坐标，可带 .png 后缀"
// @Success      200  {file}  binary
// @Failure      404  {string}  string  "瓦片不存在或未配置瓦片服务"
// @Failure      502  {string}  string  "上游瓦片服务异常"
// @Router       /geo/tiles/{z}/{x}/{y} [get]
func (h *Handler) Tile(c *gin.Context) {
	template := strings.TrimSpace(h.svc.Config().TileURL)
	if template == "" {
		c.Status(http.StatusNotFound)
		return
	}
	z, errZ := strconv.Atoi(c.Param("z"))
	x, errX := strconv.Atoi(c.Param("x"))
	yStr := strings.TrimSuffix(c.Param("y"), ".png")
	y, errY := strconv.Atoi(yStr)
	if errZ != nil || errX != nil || errY != nil || z < 0 || z > 19 || x < 0 || y < 0 {
		c.Status(http.StatusNotFound)
		return
	}
	if z < 31 {
		max := 1 << uint(z)
		if x >= max || y >= max {
			c.Status(http.StatusNotFound)
			return
		}
	}
	target := strings.NewReplacer("{z}", strconv.Itoa(z), "{x}", strconv.Itoa(x), "{y}", strconv.Itoa(y)).Replace(template)
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, target, nil)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	req.Header.Set("User-Agent", "go-backend-core-geo/1.0")
	resp, err := tileHTTPClient.Do(req)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		c.Status(http.StatusNotFound)
		return
	}
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(strings.ToLower(mediaType), "image/") {
		c.Status(http.StatusBadGateway)
		return
	}
	if resp.ContentLength > maxTileResponseBytes {
		c.Status(http.StatusBadGateway)
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTileResponseBytes+1))
	if err != nil || int64(len(body)) > maxTileResponseBytes {
		c.Status(http.StatusBadGateway)
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mediaType, body)
}

// Metrics 地图服务运行指标。
// @Summary      地图服务指标
// @Tags         geo
// @Produce      json
// @Success      200  {object}  response.Response{data=geosvc.MetricsSnapshot}
// @Router       /geo/metrics [get]
func (h *Handler) Metrics(c *gin.Context) {
	response.Success(c, h.svc.Metrics())
}

// Audit 最近的调用审计。
// @Summary      地图调用审计
// @Tags         geo
// @Produce      json
// @Param        limit  query  int  false  "条数，默认 50"
// @Success      200  {object}  response.Response{data=[]AuditRow}
// @Router       /geo/audit [get]
func (h *Handler) Audit(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	items, err := h.audit.List(c.Request.Context(), limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// Regions 行政区划级联数据（离线，不调用地图 API）。
// @Summary      行政区划
// @Tags         geo
// @Produce      json
// @Param        parent  query  string  false  "父级代码；空=省级，根 86"
// @Success      200  {object}  response.Response{data=[]geosvc.Region}
// @Router       /geo/regions [get]
func (h *Handler) Regions(c *gin.Context) {
	response.Success(c, h.svc.Regions(c.Query("parent")))
}

// Geocode 地址转坐标。
// @Summary      地理编码
// @Tags         geo
// @Produce      json
// @Param        address  query  string  true   "地址"
// @Param        city     query  string  false  "城市"
// @Success      200  {object}  response.Response{data=[]geosvc.GeocodeResult}
// @Router       /geo/geocode [get]
func (h *Handler) Geocode(c *gin.Context) {
	address := c.Query("address")
	if address == "" {
		response.ParamErr(c, "address 不能为空")
		return
	}
	items, err := h.svc.Geocode(c.Request.Context(), address, c.Query("city"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// ReverseGeocode 坐标转地址。
// @Summary      逆地理编码
// @Tags         geo
// @Produce      json
// @Param        lat  query  number  true  "纬度"
// @Param        lng  query  number  true  "经度"
// @Success      200  {object}  response.Response{data=geosvc.GeocodeResult}
// @Router       /geo/reverse [get]
func (h *Handler) ReverseGeocode(c *gin.Context) {
	point, ok := parsePointQuery(c, "lat", "lng")
	if !ok {
		return
	}
	item, err := h.svc.ReverseGeocode(c.Request.Context(), point)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// SearchPOI 搜索地点。
// @Summary      POI 搜索
// @Tags         geo
// @Produce      json
// @Param        keyword  query  string  true   "关键词"
// @Param        city     query  string  false  "城市"
// @Param        limit    query  int     false  "数量，默认 10，最大 50"
// @Success      200  {object}  response.Response{data=[]geosvc.Place}
// @Router       /geo/poi/search [get]
func (h *Handler) SearchPOI(c *gin.Context) {
	keyword := c.Query("keyword")
	if keyword == "" {
		response.ParamErr(c, "keyword 不能为空")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	items, err := h.svc.SearchPOI(c.Request.Context(), keyword, c.Query("city"), limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// DistanceReq 距离请求。
type DistanceReq struct {
	Origins     []geosvc.Point `json:"origins" binding:"required"`
	Destination geosvc.Point   `json:"destination"`
	Mode        string         `json:"mode"`
}

// Distance 距离测量。
// @Summary      距离测量
// @Tags         geo
// @Accept       json
// @Produce      json
// @Param        body  body  DistanceReq  true  "起点/终点"
// @Success      200  {object}  response.Response{data=[]geosvc.Distance}
// @Router       /geo/distance [post]
func (h *Handler) Distance(c *gin.Context) {
	var req DistanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	if len(req.Origins) == 0 || !req.Destination.Valid() {
		response.ParamErr(c, "origins 不能为空且 destination 坐标必须合法")
		return
	}
	if len(req.Origins) > maxDistanceOrigins {
		response.ParamErr(c, fmt.Sprintf("origins 数量不能超过 %d", maxDistanceOrigins))
		return
	}
	for _, origin := range req.Origins {
		if !origin.Valid() {
			response.ParamErr(c, "origins 坐标必须合法")
			return
		}
	}
	items, err := h.svc.Distance(c.Request.Context(), req.Origins, req.Destination, req.Mode)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// RouteReq 路线请求。
type RouteReq struct {
	Origin      geosvc.Point `json:"origin"`
	Destination geosvc.Point `json:"destination"`
	Mode        string       `json:"mode"`
}

// Route 路线规划。
// @Summary      路线规划
// @Tags         geo
// @Accept       json
// @Produce      json
// @Param        body  body  RouteReq  true  "起点/终点/模式"
// @Success      200  {object}  response.Response{data=geosvc.Route}
// @Router       /geo/route [post]
func (h *Handler) Route(c *gin.Context) {
	var req RouteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	if !req.Origin.Valid() || !req.Destination.Valid() {
		response.ParamErr(c, "origin/destination 坐标必须合法")
		return
	}
	item, err := h.svc.Route(c.Request.Context(), req.Origin, req.Destination, req.Mode)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// NavigationURL 生成导航链接。
// 支持两种模式：
//  1. 有坐标：to_lat/to_lng（可选 from_lat/from_lng）；
//  2. 只有行政区划/地址：address + city（无需地图 API Key）。
//
// @Summary      导航链接（坐标或地址）
// @Tags         geo
// @Produce      json
// @Param        to_lat    query  number  false  "终点纬度"
// @Param        to_lng    query  number  false  "终点经度"
// @Param        from_lat  query  number  false  "起点纬度"
// @Param        from_lng  query  number  false  "起点经度"
// @Param        address   query  string  false  "地址（无坐标时使用）"
// @Param        city      query  string  false  "城市（无坐标时使用）"
// @Param        name      query  string  false  "终点名称"
// @Param        mode      query  string  false  "driving/walking/bicycling"
// @Param        platform  query  string  false  "amap/baidu/apple/google，默认 amap"
// @Success      200  {object}  response.Response{data=geosvc.Navigation}
// @Router       /geo/navigation-url [get]
func (h *Handler) NavigationURL(c *gin.Context) {
	platform := c.Query("platform")
	address := c.Query("address")
	if address != "" && c.Query("to_lat") == "" {
		item, err := h.svc.NavigationByAddress(address, c.Query("city"), c.Query("name"), platform)
		if err != nil {
			h.fail(c, err)
			return
		}
		response.Success(c, item)
		return
	}
	to, ok := parsePointQuery(c, "to_lat", "to_lng")
	if !ok {
		return
	}
	var origin *geosvc.Point
	if c.Query("from_lat") != "" || c.Query("from_lng") != "" {
		from, valid := parsePointQuery(c, "from_lat", "from_lng")
		if !valid {
			return
		}
		origin = &from
	}
	item, err := h.svc.NavigationURL(origin, to, c.Query("name"), c.Query("mode"), platform)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func parsePointQuery(c *gin.Context, latKey, lngKey string) (geosvc.Point, bool) {
	lat, err := strconv.ParseFloat(c.Query(latKey), 64)
	if err != nil {
		response.ParamErr(c, latKey+" 必须是数字")
		return geosvc.Point{}, false
	}
	lng, err := strconv.ParseFloat(c.Query(lngKey), 64)
	if err != nil {
		response.ParamErr(c, lngKey+" 必须是数字")
		return geosvc.Point{}, false
	}
	point := geosvc.Point{Lat: lat, Lng: lng}
	if !point.Valid() {
		response.ParamErr(c, "坐标超出合法范围")
		return geosvc.Point{}, false
	}
	return point, true
}

func (h *Handler) fail(c *gin.Context, err error) {
	if errors.Is(err, geosvc.ErrProviderUnavailable) {
		response.Fail(c, appErr.Wrap(appErr.CodeBadGateway, "地图 provider 未配置", err))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeBadGateway, "地图服务调用失败", err))
}
