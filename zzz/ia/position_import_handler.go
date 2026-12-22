package ia

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ImportOpeningPositions 导入期初持仓并重放持仓。
// @Summary      批量导入期初持仓并重放持仓
// @Description  期初持仓作为重放基线，不生成交易流水；同一账户+标的重复导入时更新
// @Tags         zzz-ia
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  ImportOpeningPositionsReq  true  "期初持仓导入请求"
// @Success      200  {object}  response.Response{data=ImportOpeningPositionsResult}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/positions/opening/import [post]
func (h *Handler) ImportOpeningPositions(c *gin.Context) {
	var req ImportOpeningPositionsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.ImportOpeningPositions(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, res)
}

// ListOpeningPositions 查询期初持仓。
// @Summary      查询期初持仓
// @Tags         zzz-ia
// @Security     BearerAuth
// @Produce      json
// @Param        account_id  query  string  false  "账户 ID（空=全部账户）"
// @Success      200  {object}  response.Response{data=[]OpeningPosition}
// @Failure      401  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/positions/opening [get]
func (h *Handler) ListOpeningPositions(c *gin.Context) {
	items, err := h.svc.ListOpeningPositions(c.Request.Context(), c.Query("account_id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, items)
}

// DeleteOpeningPosition 删除期初持仓并重放。
// @Summary      删除期初持仓并重放持仓
// @Tags         zzz-ia
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "期初持仓 ID"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/positions/opening/{id} [delete]
func (h *Handler) DeleteOpeningPosition(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.ParamErr(c, "无效 ID")
		return
	}
	if err := h.svc.DeleteOpeningPosition(c.Request.Context(), id); err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ImportPositionSnapshots 导入持仓快照（只存时点，不生成交易）。
// @Summary      批量导入持仓时点快照
// @Description  只写入持仓快照表，不生成交易，也不改动当前持仓
// @Tags         zzz-ia
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  ImportPositionSnapshotsReq  true  "持仓快照导入请求"
// @Success      200  {object}  response.Response{data=ImportPositionSnapshotsResult}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/positions/snapshot/import [post]
func (h *Handler) ImportPositionSnapshots(c *gin.Context) {
	var req ImportPositionSnapshotsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.ImportPositionSnapshots(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, res)
}

// ListPositionSnapshots 查询持仓快照。
// @Summary      查询持仓快照
// @Tags         zzz-ia
// @Security     BearerAuth
// @Produce      json
// @Param        account_id  query  string  false  "账户 ID"
// @Param        date        query  string  false  "快照日期 YYYY-MM-DD"
// @Param        start       query  string  false  "开始日期 YYYY-MM-DD"
// @Param        end         query  string  false  "结束日期 YYYY-MM-DD"
// @Success      200  {object}  response.Response{data=[]PositionSnapshot}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-ia/positions/snapshots [get]
func (h *Handler) ListPositionSnapshots(c *gin.Context) {
	var req ListPositionSnapshotsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误")
		return
	}
	items, err := h.svc.ListPositionSnapshots(c.Request.Context(), &req)
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, items)
}
