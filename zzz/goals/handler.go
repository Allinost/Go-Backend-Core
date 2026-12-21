package goals

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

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

func parseGoalID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, "无效的目标 ID")
		return 0, false
	}
	return id, true
}

// ListGoals 查询理财目标列表与汇总。
// ListGoals /zzz-asset/goals
// @Summary      ListGoals
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals [get]
func (h *Handler) ListGoals(c *gin.Context) {
	var req ListGoalsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListGoals(c.Request.Context(), &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// CreateGoal 创建理财目标。
// CreateGoal /zzz-asset/goals
// @Summary      CreateGoal
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals [post]
func (h *Handler) CreateGoal(c *gin.Context) {
	var req CreateGoalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.CreateGoal(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// GetGoal 获取理财目标详情。
// GetGoal /zzz-asset/goals/{id}
// @Summary      GetGoal
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id} [get]
func (h *Handler) GetGoal(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	view, err := h.svc.GetGoal(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// UpdateGoal 更新理财目标。
// UpdateGoal /zzz-asset/goals/{id}
// @Summary      UpdateGoal
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id} [put]
func (h *Handler) UpdateGoal(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	var req UpdateGoalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.UpdateGoal(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// DeleteGoal 删除理财目标。
// DeleteGoal /zzz-asset/goals/{id}
// @Summary      DeleteGoal
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id} [delete]
func (h *Handler) DeleteGoal(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteGoal(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListGoalShares 查询目标关联的账户份额与估值明细。
// ListGoalShares /zzz-asset/goals/{id}/shares
// @Summary      ListGoalShares
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id}/shares [get]
func (h *Handler) ListGoalShares(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	resp, err := h.svc.ListGoalShares(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// ReplaceGoalShares 全量替换目标关联的账户份额。
// ReplaceGoalShares /zzz-asset/goals/{id}/shares
// @Summary      ReplaceGoalShares
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id}/shares [put]
func (h *Handler) ReplaceGoalShares(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	var req ReplaceSharesReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.ReplaceGoalShares(c.Request.Context(), id, &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

func parseProjectionQuery(c *gin.Context) (string, int, bool) {
	months := 0
	if raw := strings.TrimSpace(c.Query("months")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			response.ParamErr(c, "months 参数应为非负整数")
			return "", 0, false
		}
		months = v
	}
	return strings.TrimSpace(c.Query("as_of")), months, true
}

// GetGoalProjection 计算目标储蓄投影（三情景、里程碑与曲线）。
// GetGoalProjection /zzz-asset/goals/{id}/projection
// @Summary      GetGoalProjection
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id}/projection [get]
func (h *Handler) GetGoalProjection(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	asOf, months, ok := parseProjectionQuery(c)
	if !ok {
		return
	}
	proj, err := h.svc.GetGoalProjection(c.Request.Context(), id, h.scope(c), asOf, months)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, proj)
}

// ExportGoalProjection 导出目标三情景月度投影 CSV。
// ExportGoalProjection /zzz-asset/goals/{id}/export.csv
// @Summary      ExportGoalProjection
// @Tags         zzz-asset-goals
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/goals/{id}/export.csv [get]
func (h *Handler) ExportGoalProjection(c *gin.Context) {
	id, ok := parseGoalID(c)
	if !ok {
		return
	}
	asOf, months, ok := parseProjectionQuery(c)
	if !ok {
		return
	}
	proj, err := h.svc.GetGoalProjection(c.Request.Context(), id, h.scope(c), asOf, months)
	if err != nil {
		h.fail(c, err)
		return
	}
	data, err := BuildProjectionCSV(proj)
	if err != nil {
		h.fail(c, err)
		return
	}
	filename := "goal-" + strconv.FormatInt(id, 10) + "-projection.csv"
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var ge *GoalError
	if errors.As(err, &ge) {
		code := appErr.CodeParamErr
		switch ge.Code {
		case ErrGoalNotFound, ErrSubjectNotFound, ErrAccountNotFound:
			code = appErr.CodeNotFound
		case ErrGoalForbidden:
			code = appErr.CodeForbidden
		case ErrDuplicateShare, ErrShareExceeded:
			code = appErr.CodeConflict
		}
		response.Fail(c, appErr.New(code, ge.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "理财目标服务错误", err))
}
