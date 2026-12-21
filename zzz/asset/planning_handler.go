package asset

import (
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ---------- 预算 ----------

// ListBudgets 预算列表。
// @Summary      预算列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]Budget}
// @Router       /zzz-asset/budgets [get]
func (h *Handler) ListBudgets(c *gin.Context) {
	var req ListBudgetsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListBudgets(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateBudget 创建预算。
// @Summary      创建预算
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateBudgetReq  true  "预算"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-asset/budgets [post]
func (h *Handler) CreateBudget(c *gin.Context) {
	var req CreateBudgetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateBudget(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetBudget 预算详情。
// @Summary      预算详情
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "预算 ID"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-asset/budgets/{id} [get]
func (h *Handler) GetBudget(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetBudget(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateBudget 更新预算。
// @Summary      更新预算
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int              true  "预算 ID"
// @Param        body  body  UpdateBudgetReq  true  "预算"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-asset/budgets/{id} [put]
func (h *Handler) UpdateBudget(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateBudgetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateBudget(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteBudget 删除预算。
// @Summary      删除预算
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "预算 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/budgets/{id} [delete]
func (h *Handler) DeleteBudget(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteBudget(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// BudgetProgress 预算执行情况。
// @Summary      预算执行
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]BudgetProgress}
// @Router       /zzz-asset/budgets/progress [get]
func (h *Handler) BudgetProgress(c *gin.Context) {
	var req BudgetProgressReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.BudgetProgress(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// ---------- 分类规则 ----------

// ListCategoryRules 规则列表。
// @Summary      分类规则列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]CategoryRule}
// @Router       /zzz-asset/rules [get]
func (h *Handler) ListCategoryRules(c *gin.Context) {
	var req ListCategoryRulesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListCategoryRules(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateCategoryRule 创建规则。
// @Summary      创建分类规则
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateCategoryRuleReq  true  "规则"
// @Success      200  {object}  response.Response{data=CategoryRule}
// @Router       /zzz-asset/rules [post]
func (h *Handler) CreateCategoryRule(c *gin.Context) {
	var req CreateCategoryRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateCategoryRule(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetCategoryRule 规则详情。
// @Summary      分类规则详情
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "规则 ID"
// @Success      200  {object}  response.Response{data=CategoryRule}
// @Router       /zzz-asset/rules/{id} [get]
func (h *Handler) GetCategoryRule(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetCategoryRule(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateCategoryRule 更新规则。
// @Summary      更新分类规则
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                    true  "规则 ID"
// @Param        body  body  UpdateCategoryRuleReq  true  "规则"
// @Success      200  {object}  response.Response{data=CategoryRule}
// @Router       /zzz-asset/rules/{id} [put]
func (h *Handler) UpdateCategoryRule(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateCategoryRuleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateCategoryRule(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteCategoryRule 删除规则。
// @Summary      删除分类规则
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "规则 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rules/{id} [delete]
func (h *Handler) DeleteCategoryRule(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteCategoryRule(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// DryRunCategoryRules 规则 dry_run。
// @Summary      规则 dry_run
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  RuleMatchInput  true  "匹配输入"
// @Success      200  {object}  response.Response{data=[]CategoryRule}
// @Router       /zzz-asset/rules/dry-run [post]
func (h *Handler) DryRunCategoryRules(c *gin.Context) {
	var req RuleMatchInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	items, err := h.svc.DryRunCategoryRules(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// ApplyRulesToJournal 对已有凭证应用 auto 规则。
// @Summary      应用分类规则
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "凭证 ID"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/journals/{id}/apply-rules [post]
func (h *Handler) ApplyRulesToJournal(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.ApplyRulesToJournalScoped(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}
