package retirement

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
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
	uid := int64(c.GetUint("user_id"))
	all := h.rbac != nil && h.rbac.IsAdmin(uint(uid))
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
	var re *RetirementError
	if errors.As(err, &re) {
		code := appErr.CodeParamErr
		switch re.Code {
		case ErrPlanNotFound, ErrRunNotFound, ErrSubjectNotFound:
			code = appErr.CodeNotFound
		case ErrPlanForbidden:
			code = appErr.CodeForbidden
		case ErrShareExceeded, ErrDuplicateShare:
			code = appErr.CodeConflict
		}
		response.Fail(c, appErr.New(code, re.Message).WithDetail(re.Detail))
		return
	}
	var ee *engine.Error
	if errors.As(err, &ee) {
		code := appErr.CodeParamErr
		if ee.Code == engine.CodeSimulationFailed {
			code = appErr.CodeSystemErr
		}
		response.Fail(c, appErr.New(code, ee.Message).WithDetail(ee.Detail))
		return
	}
	if strings.Contains(err.Error(), "no rows") {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "退休方案不存在"))
		return
	}
	if errors.Is(err, contextCanceled()) {
		response.Fail(c, appErr.New(appErr.CodeSystemErr, "请求已取消"))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "退休规划服务错误", err))
}

// contextCanceled 避免直接 import context 仅做错误匹配（在 handler 中保留简单错误映射）。
func contextCanceled() error { return errContextCanceled }

var errContextCanceled = errors.New("context canceled")

func (h *Handler) ListPlans(c *gin.Context) {
	var subjectID *int64
	if raw := strings.TrimSpace(c.Query("subject_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			response.ParamErr(c, "subject_id 非法")
			return
		}
		subjectID = &v
	}
	items, err := h.svc.ListPlans(c.Request.Context(), h.scope(c), subjectID, c.Query("status"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreatePlan(c *gin.Context) {
	var req CreatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreatePlan(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetPlan(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetPlan(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdatePlan(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req UpdatePlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdatePlan(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeletePlan(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeletePlan(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) ReplaceStages(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceStagesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceStages(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ReplaceBenefits(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceBenefitsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceBenefits(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ReplaceEvents(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceEventsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceEvents(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ReplaceAssetLinks(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceAssetLinksReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceAssetLinks(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ReplaceLiabilities(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceLiabilitiesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceLiabilities(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ReplaceScenarios(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req ReplaceScenariosReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.ReplaceScenarios(c.Request.Context(), id, req.Items, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeriveBaseline(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	months, _ := strconv.Atoi(c.Query("months"))
	if months < 1 {
		months = 12
	}
	item, err := h.svc.DeriveBaseline(c.Request.Context(), id, months, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) SimulatePlan(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req SimulateReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	scope := h.scope(c)
	if req.SaveRun {
		if h.rbac != nil && !h.rbac.HasPermission(uint(scope.UserID), "asset.retirement", "update") {
			response.Fail(c, appErr.New(appErr.CodeForbidden, "保存模拟快照需要 asset.retirement.update 权限"))
			return
		}
	}
	res, saved, err := h.svc.Simulate(c.Request.Context(), id, &req, actorName(c), scope)
	if err != nil {
		h.fail(c, err)
		return
	}
	if saved != nil {
		response.Success(c, gin.H{"result": res, "saved_run": saved})
		return
	}
	response.Success(c, res)
}

func (h *Handler) ComparePlans(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req CompareReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	res, err := h.svc.Compare(c.Request.Context(), id, &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handler) ListRuns(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 20
	}
	runs, err := h.svc.ListRuns(c.Request.Context(), id, limit, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, runs)
}

func (h *Handler) GetRun(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	runID, ok := parseID(c, "run_id")
	if !ok {
		return
	}
	run, err := h.svc.GetRun(c.Request.Context(), id, runID, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, run)
}

func (h *Handler) ExportJSON(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.ExportJSON(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ExportCSV(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	data, filename, err := h.svc.ExportCSV(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}
