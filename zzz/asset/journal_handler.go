package asset

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListJournals 分页查询凭证。
// @Summary      凭证列表
// @Tags         zzz-asset
// @Produce      json
// @Param        subject_id  query  int     false  "主体 ID"
// @Param        entry_type  query  string  false  "凭证类型"
// @Param        from        query  string  false  "开始日期"
// @Param        to          query  string  false  "结束日期"
// @Param        page        query  int     false  "页码"
// @Param        page_size   query  int     false  "每页数量"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/journals [get]
func (h *Handler) ListJournals(c *gin.Context) {
	var req ListJournalsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListJournalsScoped(c.Request.Context(), &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "has_more": hasMore, "total": total, "page": req.Page, "page_size": req.PageSize})
}

// CreateJournal 创建复式记账凭证。
// @Summary      创建凭证
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateJournalReq  true  "凭证"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals [post]
func (h *Handler) CreateJournal(c *gin.Context) {
	var req CreateJournalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateJournalScoped(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetJournal 查询凭证详情。
// @Summary      凭证详情
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "凭证 ID"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals/{id} [get]
func (h *Handler) GetJournal(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetJournalScoped(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// CreateTransfer 账户互转。
// @Summary      账户互转
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateTransferReq  true  "转账"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals/transfer [post]
func (h *Handler) CreateTransfer(c *gin.Context) {
	var req CreateTransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateTransferScoped(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// CreateRefund 按原凭证生成反向退款凭证。
// @Summary      凭证退款冲销
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int        true  "原凭证 ID"
// @Param        body  body  RefundReq  false "退款"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals/{id}/refund [post]
func (h *Handler) CreateRefund(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req RefundReq
	_ = c.ShouldBindJSON(&req)
	item, err := h.svc.CreateRefundScoped(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// TrashJournal 删除凭证到回收站。
// @Summary      删除凭证到回收站
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int     true  "凭证 ID"
// @Param        body  body  object  false "删除原因"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/journals/{id} [delete]
func (h *Handler) TrashJournal(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	if err := h.svc.TrashJournalScoped(c.Request.Context(), id, actorName(c), body.Reason, h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListTrash 回收站列表。
// @Summary      凭证回收站
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]TrashEntry}
// @Router       /zzz-asset/journals/trash [get]
func (h *Handler) ListTrash(c *gin.Context) {
	items, err := h.svc.ListTrashScoped(c.Request.Context(), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// RestoreJournal 从回收站恢复凭证。
// @Summary      恢复凭证
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "回收站条目 ID"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals/trash/{id}/restore [post]
func (h *Handler) RestoreJournal(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.RestoreJournalScoped(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// PurgeTrash 清理过期回收站。
// @Summary      清理过期回收站
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/journals/trash/purge [post]
func (h *Handler) PurgeTrash(c *gin.Context) {
	n, err := h.svc.PurgeTrash(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"purged": n})
}

// JournalReconciliation 账户余额与分录差异。
// @Summary      复式对账
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/journals/reconciliation [get]
func (h *Handler) JournalReconciliation(c *gin.Context) {
	rows, err := h.svc.JournalReconciliationScoped(c.Request.Context(), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"rows": rows, "count": len(rows)})
}

// MonthlyJournalBill 复式账单聚合。
// @Summary      复式月度账单
// @Tags         zzz-asset
// @Produce      json
// @Param        year   query  int  false  "年"
// @Param        month  query  int  false  "月"
// @Success      200  {object}  response.Response{data=MonthlyJournalBill}
// @Router       /zzz-asset/journals/bills/monthly [get]
func (h *Handler) MonthlyJournalBill(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	item, err := h.svc.MonthlyJournalBillScoped(c.Request.Context(), year, month, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}
