package wellness

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/reqctx"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc  *Service
	rbac *svcAuth.RBACService
}

func NewHandler(svc *Service, rbac *svcAuth.RBACService) *Handler {
	return &Handler{svc: svc, rbac: rbac}
}

func actorName(c *gin.Context) string {
	if v, ok := c.Get("username"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func (h *Handler) scope(c *gin.Context) AccessScope {
	uid := reqctx.UserID(c)
	all := h.rbac != nil && h.rbac.IsAdmin(reqctx.UintFromInt64(uid))
	return AccessScope{UserID: uid, All: all}
}

func parseID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, param+" 必须是正整数")
		return 0, false
	}
	return id, true
}

func (h *Handler) fail(c *gin.Context, err error) {
	var we *WellnessError
	if errors.As(err, &we) {
		code := appErr.CodeParamErr
		switch we.Code {
		case ErrProfileNotFound, ErrBudgetNotFound, ErrScenarioNotFound, ErrSubjectNotFound:
			code = appErr.CodeNotFound
		case ErrProfileForbidden, ErrSubjectForbidden:
			code = appErr.CodeForbidden
		}
		response.Fail(c, appErr.New(code, we.Message))
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "健康管理数据不存在"))
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		response.Fail(c, appErr.New(appErr.CodeSystemErr, "请求已取消"))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "健康管理服务错误", err))
}

// ListProfiles 查询个人健康档案列表。
// @Summary      个人健康档案列表
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        page        query  int     false  "页码"
// @Param        page_size   query  int     false  "每页数量"
// @Param        subject_id  query  int     false  "财务主体 ID"
// @Param        keyword     query  string  false  "名称/备注关键词"
// @Success      200  {object}  response.Response{data=ProfileListResp}
// @Router       /zzz-wellness/profiles [get]
func (h *Handler) ListProfiles(c *gin.Context) {
	var req ProfileListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListProfiles(c.Request.Context(), &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// CreateProfile 创建个人健康档案。
// @Summary      创建个人健康档案
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  CreateProfileReq  true  "健康档案"
// @Success      200  {object}  response.Response{data=Profile}
// @Router       /zzz-wellness/profiles [post]
func (h *Handler) CreateProfile(c *gin.Context) {
	var req CreateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateProfile(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetProfile 获取个人健康档案详情。
// @Summary      个人健康档案详情
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康档案 ID"
// @Success      200  {object}  response.Response{data=Profile}
// @Router       /zzz-wellness/profiles/{id} [get]
func (h *Handler) GetProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetProfile(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// RetirementSuggestions 返回健康预算/情景转退休现金流事件的只读建议。
// @Summary      健康预算转退休事件建议（只读）
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id           path   int     true   "健康档案 ID"
// @Param        start_month  query  string  false  "建议事件起始月 YYYY-MM，默认当前月"
// @Success      200  {object}  response.Response{data=RetirementSuggestionResp}
// @Router       /zzz-wellness/profiles/{id}/retirement-suggestions [get]
func (h *Handler) RetirementSuggestions(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.RetirementSuggestions(c.Request.Context(), id, c.Query("start_month"), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateProfile 更新个人健康档案。
// @Summary      更新个人健康档案
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int               true  "健康档案 ID"
// @Param        body  body  UpdateProfileReq  true  "更新字段"
// @Success      200  {object}  response.Response{data=Profile}
// @Router       /zzz-wellness/profiles/{id} [put]
func (h *Handler) UpdateProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateProfile(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteProfile 删除个人健康档案。
// @Summary      删除个人健康档案
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康档案 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-wellness/profiles/{id} [delete]
func (h *Handler) DeleteProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteProfile(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListBudgets 查询健康预算列表。
// @Summary      健康预算列表
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        page        query  int  false  "页码"
// @Param        page_size   query  int  false  "每页数量"
// @Param        profile_id  query  int  false  "健康档案 ID"
// @Param        subject_id  query  int  false  "财务主体 ID"
// @Success      200  {object}  response.Response{data=BudgetListResp}
// @Router       /zzz-wellness/budgets [get]
func (h *Handler) ListBudgets(c *gin.Context) {
	var req BudgetListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListBudgets(c.Request.Context(), &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// CreateBudget 创建健康预算。
// @Summary      创建健康预算
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  CreateBudgetReq  true  "健康预算"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-wellness/budgets [post]
func (h *Handler) CreateBudget(c *gin.Context) {
	var req CreateBudgetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateBudget(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetBudget 获取健康预算详情。
// @Summary      健康预算详情
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康预算 ID"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-wellness/budgets/{id} [get]
func (h *Handler) GetBudget(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetBudget(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateBudget 更新健康预算。
// @Summary      更新健康预算
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int              true  "健康预算 ID"
// @Param        body  body  UpdateBudgetReq  true  "更新字段"
// @Success      200  {object}  response.Response{data=Budget}
// @Router       /zzz-wellness/budgets/{id} [put]
func (h *Handler) UpdateBudget(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateBudgetReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateBudget(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteBudget 删除健康预算。
// @Summary      删除健康预算
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康预算 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-wellness/budgets/{id} [delete]
func (h *Handler) DeleteBudget(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteBudget(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListScenarios 查询健康寿命情景列表。
// @Summary      健康寿命情景列表
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        page        query  int  false  "页码"
// @Param        page_size   query  int  false  "每页数量"
// @Param        profile_id  query  int  false  "健康档案 ID"
// @Param        subject_id  query  int  false  "财务主体 ID"
// @Success      200  {object}  response.Response{data=ScenarioListResp}
// @Router       /zzz-wellness/scenarios [get]
func (h *Handler) ListScenarios(c *gin.Context) {
	var req ScenarioListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListScenarios(c.Request.Context(), &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// CreateScenario 创建健康寿命情景。
// @Summary      创建健康寿命情景
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  CreateScenarioReq  true  "健康寿命情景"
// @Success      200  {object}  response.Response{data=Scenario}
// @Router       /zzz-wellness/scenarios [post]
func (h *Handler) CreateScenario(c *gin.Context) {
	var req CreateScenarioReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateScenario(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetScenario 获取健康寿命情景详情。
// @Summary      健康寿命情景详情
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康寿命情景 ID"
// @Success      200  {object}  response.Response{data=Scenario}
// @Router       /zzz-wellness/scenarios/{id} [get]
func (h *Handler) GetScenario(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetScenario(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateScenario 更新健康寿命情景。
// @Summary      更新健康寿命情景
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                true  "健康寿命情景 ID"
// @Param        body  body  UpdateScenarioReq  true  "更新字段"
// @Success      200  {object}  response.Response{data=Scenario}
// @Router       /zzz-wellness/scenarios/{id} [put]
func (h *Handler) UpdateScenario(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdateScenarioReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateScenario(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteScenario 删除健康寿命情景。
// @Summary      删除健康寿命情景
// @Tags         zzz-wellness
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "健康寿命情景 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-wellness/scenarios/{id} [delete]
func (h *Handler) DeleteScenario(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteScenario(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}
