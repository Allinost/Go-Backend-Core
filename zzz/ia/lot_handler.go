package ia

import (
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListLots 查询成本批次（FIFO 开仓/平仓/剩余份额与成本）。
func (h *Handler) ListLots(c *gin.Context) {
	var req ListLotsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListLots(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, resp)
}

// BackfillLots 重放 FIFO 账户并回填/校验成本批次。
func (h *Handler) BackfillLots(c *gin.Context) {
	res, err := h.svc.BackfillLots(c.Request.Context())
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, res)
}
