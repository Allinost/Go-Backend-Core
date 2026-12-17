package asset

import (
	"strconv"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type SyncFxRatesReqBody struct {
	Currencies []string `json:"currencies"`
}

// FxRateStatus 汇率新鲜度。
// @Summary      汇率状态
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]FxRateStatus}
// @Router       /zzz-asset/fx-rates/status [get]
func (h *Handler) FxRateStatus(c *gin.Context) {
	items, err := h.svc.FxRateStatuses(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// SyncFxRates 手动触发汇率同步。
// @Summary      同步汇率
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  SyncFxRatesReqBody  false  "指定币种，默认同步账户币种与常用币种"
// @Success      200  {object}  response.Response{data=[]FxSyncResult}
// @Router       /zzz-asset/fx-rates/sync [post]
func (h *Handler) SyncFxRates(c *gin.Context) {
	var body SyncFxRatesReqBody
	_ = c.ShouldBindJSON(&body)
	items, err := h.svc.SyncFxRates(c.Request.Context(), body.Currencies)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// FxProviders FX Provider 健康状态（优先级/启用/熔断统计）。
func (h *Handler) FxProviders(c *gin.Context) {
	response.Success(c, h.svc.FxProviderHealth())
}

// UpdateFxProvider 调整 FX Provider 启用状态/优先级。
func (h *Handler) UpdateFxProvider(c *gin.Context) {
	var req struct {
		Enabled  *bool `json:"enabled"`
		Priority *int  `json:"priority"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	health, ok, err := h.svc.UpdateFxProvider(c.Request.Context(), c.Param("name"), req.Enabled, req.Priority, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	if !ok {
		response.ParamErr(c, "未知 FX Provider: "+c.Param("name"))
		return
	}
	response.Success(c, health)
}

// ResolveFxRate 历史/最新汇率解析（直接/反向/传递、最近可用日期、GBp/GBX 归一化、过期标记）。
func (h *Handler) ResolveFxRate(c *gin.Context) {
	base := strings.TrimSpace(c.Query("base"))
	quote := strings.TrimSpace(c.Query("quote"))
	if base == "" || quote == "" {
		response.ParamErr(c, "base 与 quote 不能为空")
		return
	}
	maxStaleDays := 7
	if raw := strings.TrimSpace(c.Query("max_stale_days")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			response.ParamErr(c, "max_stale_days 必须是正整数")
			return
		}
		maxStaleDays = v
	}
	resolved, err := h.svc.ResolveFxRate(c.Request.Context(), base, quote, c.Query("date"), maxStaleDays)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resolved)
}
