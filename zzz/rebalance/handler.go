package rebalance

import (
	"errors"
	"net/http"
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

func parseProfileID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, "无效的配置模型 ID")
		return 0, false
	}
	return id, true
}

// ListProfiles /zzz-asset/rebalance/profiles
// @Summary      ListProfiles
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles [get]
func (h *Handler) ListProfiles(c *gin.Context) {
	var req ListProfilesReq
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

// CreateProfile /zzz-asset/rebalance/profiles
// @Summary      CreateProfile
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles [post]
func (h *Handler) CreateProfile(c *gin.Context) {
	var req CreateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.CreateProfile(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// GetProfile /zzz-asset/rebalance/profiles/{id}
// @Summary      GetProfile
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id} [get]
func (h *Handler) GetProfile(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	view, err := h.svc.GetProfile(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// UpdateProfile /zzz-asset/rebalance/profiles/{id}
// @Summary      UpdateProfile
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id} [put]
func (h *Handler) UpdateProfile(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	var req UpdateProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.UpdateProfile(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// DeleteProfile /zzz-asset/rebalance/profiles/{id}
// @Summary      DeleteProfile
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id} [delete]
func (h *Handler) DeleteProfile(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteProfile(c.Request.Context(), id, actorName(c), h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListTargets /zzz-asset/rebalance/profiles/{id}/targets
// @Summary      ListTargets
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/targets [get]
func (h *Handler) ListTargets(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	resp, err := h.svc.ListTargets(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// ReplaceTargets /zzz-asset/rebalance/profiles/{id}/targets
// @Summary      ReplaceTargets
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/targets [put]
func (h *Handler) ReplaceTargets(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	var req ReplaceTargetsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	view, err := h.svc.ReplaceTargets(c.Request.Context(), id, &req, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, view)
}

// Worksheet /zzz-asset/rebalance/profiles/{id}/worksheet
// @Summary      Worksheet
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/worksheet [get]
func (h *Handler) Worksheet(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	ws, err := h.svc.Worksheet(c.Request.Context(), id, h.scope(c), c.Query("as_of"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, ws)
}

// ExportWorksheetCSV /zzz-asset/rebalance/profiles/{id}/worksheet.csv
// @Summary      ExportWorksheetCSV
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/worksheet.csv [get]
func (h *Handler) ExportWorksheetCSV(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	data, err := h.svc.ExportWorksheetCSV(c.Request.Context(), id, h.scope(c), c.Query("as_of"))
	if err != nil {
		h.fail(c, err)
		return
	}
	filename := "rebalance-" + strconv.FormatInt(id, 10) + "-worksheet.csv"
	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", data)
}

// CreateDraft /zzz-asset/rebalance/profiles/{id}/drafts
// @Summary      CreateDraft
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/drafts [post]
func (h *Handler) CreateDraft(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	var req CreateDraftReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	draft, err := h.svc.CreateDraft(c.Request.Context(), id, &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, draft)
}

// ListDrafts /zzz-asset/rebalance/profiles/{id}/drafts
// @Summary      ListDrafts
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/profiles/{id}/drafts [get]
func (h *Handler) ListDrafts(c *gin.Context) {
	id, ok := parseProfileID(c)
	if !ok {
		return
	}
	resp, err := h.svc.ListDrafts(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

func parseDraftID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, "无效的草案 ID")
		return 0, false
	}
	return id, true
}

// GetDraft /zzz-asset/rebalance/drafts/{id}
// @Summary      GetDraft
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/drafts/{id} [get]
func (h *Handler) GetDraft(c *gin.Context) {
	id, ok := parseDraftID(c)
	if !ok {
		return
	}
	draft, err := h.svc.GetDraft(c.Request.Context(), id, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, draft)
}

// DeleteDraft /zzz-asset/rebalance/drafts/{id}
// @Summary      DeleteDraft
// @Tags         zzz-asset-rebalance
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/rebalance/drafts/{id} [delete]
func (h *Handler) DeleteDraft(c *gin.Context) {
	id, ok := parseDraftID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteDraft(c.Request.Context(), id, h.scope(c)); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) fail(c *gin.Context, err error) {
	var re *RebalanceError
	if errors.As(err, &re) {
		code := appErr.CodeParamErr
		switch re.Code {
		case ErrProfileNotFound, ErrSubjectNotFound, ErrDraftNotFound:
			code = appErr.CodeNotFound
		case ErrProfileForbidden:
			code = appErr.CodeForbidden
		case ErrDuplicateTarget, ErrTargetSum:
			code = appErr.CodeConflict
		}
		response.Fail(c, appErr.New(code, re.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "资产配置再平衡服务错误", err))
}
