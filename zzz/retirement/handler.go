package retirement

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/reqctx"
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

// bindOptionalJSON 解析可选 JSON 请求体：空请求体视为成功，非空但非法 JSON 返回错误。
// 使用 ContentLength 0 判断空体，兼容 Transfer-Encoding: chunked（ContentLength=-1）。
func bindOptionalJSON(c *gin.Context, dst any) error {
	if c.Request == nil || c.Request.Body == nil || c.Request.ContentLength == 0 {
		return nil
	}
	if err := c.ShouldBindJSON(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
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
	if errors.Is(err, sql.ErrNoRows) {
		response.Fail(c, appErr.New(appErr.CodeNotFound, "退休方案不存在"))
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		response.Fail(c, appErr.New(appErr.CodeSystemErr, "请求已取消"))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "退休规划服务错误", err))
}

// ListPlans 退休方案列表
// @Summary      退休规划方案列表
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        subject_id  query  int     false  "财务主体 ID"
// @Param        status      query  string  false  "方案状态 draft/active/archived"
// @Success      200  {object}  response.Response{data=[]Plan}
// @Router       /zzz-asset/retirement/plans [get]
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

// CreatePlan 创建退休规划方案
// @Summary      创建退休规划方案
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  CreatePlanReq  true  "方案及可选子资源"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans [post]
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

// GetPlan 获取退休规划方案详情
// @Summary      获取退休规划方案详情
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "方案 ID"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id} [get]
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

// UpdatePlan 更新退休规划方案
// @Summary      更新退休规划方案参数
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int              true  "方案 ID"
// @Param        body  body  UpdatePlanReq    true  "更新字段"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id} [put]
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

// DeletePlan 软删除退休规划方案
// @Summary      软删除退休规划方案
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "方案 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/retirement/plans/{id} [delete]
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

// ReplaceStages 批量替换方案阶段
// @Summary      批量替换退休方案阶段
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                  true  "方案 ID"
// @Param        body  body  ReplaceStagesReq     true  "阶段列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/stages [put]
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

// ReplaceBenefits 批量替换延迟福利
// @Summary      批量替换退休方案延迟福利
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                    true  "方案 ID"
// @Param        body  body  ReplaceBenefitsReq     true  "福利列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/benefits [put]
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

// ReplaceEvents 批量替换现金流事件
// @Summary      批量替换退休方案现金流事件
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                  true  "方案 ID"
// @Param        body  body  ReplaceEventsReq     true  "事件列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/events [put]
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

// ReplaceAssetLinks 批量替换资产关联
// @Summary      批量替换退休方案资产关联（份额约束）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                      true  "方案 ID"
// @Param        body  body  ReplaceAssetLinksReq     true  "资产关联列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/asset-links [put]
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

// ReplaceLiabilities 批量替换负债
// @Summary      批量替换退休方案负债
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                      true  "方案 ID"
// @Param        body  body  ReplaceLiabilitiesReq    true  "负债列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/liabilities [put]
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

// ReplaceScenarios 批量替换情景
// @Summary      批量替换退休方案情景
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int                      true  "方案 ID"
// @Param        body  body  ReplaceScenariosReq      true  "情景列表"
// @Success      200  {object}  response.Response{data=PlanDetail}
// @Router       /zzz-asset/retirement/plans/{id}/scenarios [put]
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

// DeriveBaseline 只读派生跨模块数据基线
// @Summary      只读派生退休方案数据基线（不自动写入）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id      path   int  true   "方案 ID"
// @Param        months  query  int  false  "统计月数 6/12/24，默认 12"
// @Success      200  {object}  response.Response{data=BaselineResp}
// @Router       /zzz-asset/retirement/plans/{id}/derive-baseline [post]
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

// SimulatePlan 模拟退休方案
// @Summary      模拟退休方案（月度多情景 + MC + 敏感性 + 风险门禁）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int          true  "方案 ID"
// @Param        body  body  SimulateReq  false  "模拟参数（支持 save_run、curve_sampling、curve_page、curve_page_size）"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/retirement/plans/{id}/simulate [post]
func (h *Handler) SimulatePlan(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req SimulateReq
	if err := bindOptionalJSON(c, &req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	scope := h.scope(c)
	if req.SaveRun {
		if h.rbac != nil && !h.rbac.HasPermission(reqctx.UintFromInt64(scope.UserID), "asset.retirement", "update") {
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

// ComparePlans 退休方案多情景对比
// @Summary      退休方案多情景对比
// @Tags         zzz-asset
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int         true  "方案 ID"
// @Param        body  body  CompareReq  false  "对比参数（scenario_codes、curve_*）"
// @Success      200  {object}  response.Response{data=engine.SimulationResult}
// @Router       /zzz-asset/retirement/plans/{id}/compare [post]
func (h *Handler) ComparePlans(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req CompareReq
	if err := bindOptionalJSON(c, &req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.Compare(c.Request.Context(), id, &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, res)
}

// ListRuns 模拟快照列表
// @Summary      退休方案模拟快照列表（含 stale 标记）
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id     path   int  true   "方案 ID"
// @Param        limit  query  int  false  "返回条数，默认 20"
// @Success      200  {object}  response.Response{data=[]RunView}
// @Router       /zzz-asset/retirement/plans/{id}/runs [get]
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

// GetRun 模拟快照详情
// @Summary      退休方案模拟快照详情
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id      path  int  true  "方案 ID"
// @Param        run_id  path  int  true  "快照 ID"
// @Success      200  {object}  response.Response{data=RunView}
// @Router       /zzz-asset/retirement/plans/{id}/runs/{run_id} [get]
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

// ExportJSON 导出方案与模拟结果 JSON
// @Summary      导出退休方案与模拟结果 JSON
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "方案 ID"
// @Success      200  {object}  response.Response{data=ExportJSONResp}
// @Router       /zzz-asset/retirement/plans/{id}/export.json [get]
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

// ExportCSV 导出月度模拟曲线 CSV
// @Summary      导出退休方案月度模拟曲线 CSV
// @Tags         zzz-asset
// @Security     BearerAuth
// @Produce      text/csv
// @Param        id  path  int  true  "方案 ID"
// @Success      200  {file}  file
// @Router       /zzz-asset/retirement/plans/{id}/export.csv [get]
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
