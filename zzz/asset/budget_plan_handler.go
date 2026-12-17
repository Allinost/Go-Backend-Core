package asset

import (
	"strconv"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

func queryOptionalInt64(c *gin.Context, key string) (*int64, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		response.ParamErr(c, key+" 应为正整数")
		return nil, false
	}
	return &v, true
}

func (h *Handler) ListBudgetGroups(c *gin.Context) {
	subjectID, ok := queryOptionalInt64(c, "subject_id")
	if !ok {
		return
	}
	items, err := h.svc.ListBudgetGroups(c.Request.Context(), subjectID, c.Query("status"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}

func (h *Handler) CreateBudgetGroup(c *gin.Context) {
	var req CreateBudgetGroupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.CreateBudgetGroup(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

func (h *Handler) GetBudgetGroup(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.GetBudgetGroup(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

func (h *Handler) UpdateBudgetGroup(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateBudgetGroupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.UpdateBudgetGroup(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

func (h *Handler) DeleteBudgetGroup(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteBudgetGroup(c.Request.Context(), id, actorName(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) GetBudgetGroupItems(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	view, err := h.svc.GetBudgetGroup(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": view.Items})
}

func (h *Handler) ReplaceBudgetGroupItems(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req ReplaceBudgetGroupItemsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.ReplaceBudgetGroupItems(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

func (h *Handler) GetBudgetGroupPlan(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	plan, err := h.svc.GetBudgetGroupPlan(c.Request.Context(), id, c.Query("period_key"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, plan)
}

func (h *Handler) ReplaceBudgetMonthOverrides(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req ReplaceBudgetMonthOverridesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	plan, err := h.svc.ReplaceBudgetMonthOverrides(c.Request.Context(), id, c.Param("period_key"), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, plan)
}

func (h *Handler) DeleteBudgetMonthOverrides(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	plan, err := h.svc.DeleteBudgetMonthOverrides(c.Request.Context(), id, c.Param("period_key"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, plan)
}

func (h *Handler) CopyBudgetMonth(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CopyBudgetMonthReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.CopyBudgetMonth(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) SpendingInsights(c *gin.Context) {
	var req SpendingInsightsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.SpendingInsights(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}
