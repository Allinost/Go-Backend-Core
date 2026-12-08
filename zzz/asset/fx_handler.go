package asset

import (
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
