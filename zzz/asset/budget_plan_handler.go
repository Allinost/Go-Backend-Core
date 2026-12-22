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

// ListBudgetGroups 预算组列表。
// @Summary      预算组列表
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        subject_id  query  int     false  "财务主体 ID"
// @Param        status      query  string  false  "状态 active/paused/archived"
// @Success      200  {object}  response.Response{data=object{items=[]BudgetGroupView}}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups [get]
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

// CreateBudgetGroup 创建预算组。
// @Summary      创建预算组
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  CreateBudgetGroupReq  true  "预算组"
// @Success      200  {object}  response.Response{data=BudgetGroupView}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups [post]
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

// GetBudgetGroup 预算组详情。
// @Summary      预算组详情
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "预算组 ID"
// @Success      200  {object}  response.Response{data=BudgetGroupView}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id} [get]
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

// UpdateBudgetGroup 更新预算组。
// @Summary      更新预算组
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "预算组 ID"
// @Param        body  body  UpdateBudgetGroupReq  true  "预算组"
// @Success      200  {object}  response.Response{data=BudgetGroupView}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id} [put]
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

// DeleteBudgetGroup 删除预算组。
// @Summary      删除预算组
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "预算组 ID"
// @Success      200  {object}  response.Response
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id} [delete]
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

// GetBudgetGroupItems 预算组分类项列表。
// @Summary      预算组分类项列表
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "预算组 ID"
// @Success      200  {object}  response.Response{data=object{items=[]BudgetGroupItem}}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/items [get]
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

// ReplaceBudgetGroupItems 全量替换预算组分类项。
// @Summary      全量替换预算组分类项
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                          true  "预算组 ID"
// @Param        body  body  ReplaceBudgetGroupItemsReq  true  "分类项列表"
// @Success      200  {object}  response.Response{data=BudgetGroupView}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/items [put]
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

// GetBudgetGroupPlan 查询预算组月度计划。
// @Summary      预算组月度计划（覆盖/结转/有效预算/支出/剩余/使用率）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id          path   int     true   "预算组 ID"
// @Param        period_key  query  string  false  "月份 YYYY-MM（默认当前月）"
// @Success      200  {object}  response.Response{data=BudgetGroupPlanResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/plan [get]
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

// ReplaceBudgetMonthOverrides 全量替换指定月份的单月覆盖。
// @Summary      全量替换单月覆盖
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id          path  int                              true  "预算组 ID"
// @Param        period_key  path  string                           true  "月份 YYYY-MM"
// @Param        body        body  ReplaceBudgetMonthOverridesReq  true  "单月覆盖列表"
// @Success      200  {object}  response.Response{data=BudgetGroupPlanResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/overrides/{period_key} [put]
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

// DeleteBudgetMonthOverrides 清除指定月份全部单月覆盖。
// @Summary      清除单月覆盖
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id          path  int     true  "预算组 ID"
// @Param        period_key  path  string  true  "月份 YYYY-MM"
// @Success      200  {object}  response.Response{data=BudgetGroupPlanResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/overrides/{period_key} [delete]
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

// CopyBudgetMonth 复制源月份单月覆盖到目标月份。
// @Summary      复制月份（源月覆盖到目标月）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                  true  "预算组 ID"
// @Param        body  body  CopyBudgetMonthReq  true  "源月与目标月"
// @Success      200  {object}  response.Response{data=CopyBudgetMonthResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/budget-groups/{id}/copy [post]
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

// SpendingInsights 支出洞察。
// @Summary      支出洞察（汇总/Top 分类/月度趋势/最大单笔/摘要）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        subject_id   query  int     false  "财务主体 ID"
// @Param        as_of_month  query  string  false  "截止月份 YYYY-MM（默认当前月）"
// @Param        months       query  int     false  "统计窗口月数（1-24，默认 6）"
// @Param        top_n        query  int     false  "Top 条数（1-50，默认 10）"
// @Success      200  {object}  response.Response{data=SpendingInsightsResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /zzz-asset/spending-insights [get]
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
