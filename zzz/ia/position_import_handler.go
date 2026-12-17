package ia

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ImportOpeningPositions 导入期初持仓并重放持仓。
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
func (h *Handler) ListOpeningPositions(c *gin.Context) {
	items, err := h.svc.ListOpeningPositions(c.Request.Context(), c.Query("account_id"))
	if err != nil {
		h.handleError(c, err)
		return
	}
	response.Success(c, items)
}

// DeleteOpeningPosition 删除期初持仓并重放。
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
