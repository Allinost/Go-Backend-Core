package ia

import (
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListLots 查询成本批次（FIFO 开仓/平仓/剩余份额与成本）。
// @Summary      查询成本批次（开仓/平仓/剩余份额与成本）
// @Tags         zzz-ia
// @Security     BearerAuth
// @Produce      json
// @Param        account_id  query  string  false  "账户 ID"
// @Param        asset_id    query  string  false  "标的 ID"
// @Param        method      query  string  false  "成本法 wa/wac/fifo/lifo/hifo"
// @Param        status      query  string  false  "批次状态 open/closed"
// @Param        page        query  int     false  "页码"
// @Param        page_size   query  int     false  "每页数量"
// @Success      200  {object}  response.Response{data=LotListResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/lots [get]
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
// @Summary      回填并校验成本批次
// @Description  重放 FIFO 账户，回填/校验成本批次（幂等）
// @Tags         zzz-ia
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response{data=LotBackfillResult}
// @Failure      401  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/tasks/backfill-lots [post]
func (h *Handler) BackfillLots(c *gin.Context) {
	res, err := h.svc.BackfillLots(c.Request.Context())
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, res)
}
