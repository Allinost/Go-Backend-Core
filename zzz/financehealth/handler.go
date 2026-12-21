package financehealth

import (
	"errors"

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

// ListFindings 运行健康检查并返回 finding 列表与汇总。
// ListFindings /zzz-asset/financehealth/findings
// @Summary      ListFindings
// @Tags         zzz-asset-financehealth
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/financehealth/findings [get]
func (h *Handler) ListFindings(c *gin.Context) {
	resp, err := h.svc.Run(c.Request.Context(), c.Query("category"), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// RunChecks 主动触发健康检查，可按分类过滤。
// RunChecks /zzz-asset/financehealth/run
// @Summary      RunChecks
// @Tags         zzz-asset-financehealth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/financehealth/run [post]
func (h *Handler) RunChecks(c *gin.Context) {
	var req RunReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	if req.Category == "" {
		req.Category = c.Query("category")
	}
	resp, err := h.svc.Run(c.Request.Context(), req.Category, h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// ListDismissals 列出已忽略 finding。
// ListDismissals /zzz-asset/financehealth/dismissals
// @Summary      ListDismissals
// @Tags         zzz-asset-financehealth
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/financehealth/dismissals [get]
func (h *Handler) ListDismissals(c *gin.Context) {
	items, err := h.svc.ListDismissals(c.Request.Context(), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// DismissFinding 忽略指定 finding（绑定 data_hash，数据变化后自动重新出现）。
// DismissFinding /zzz-asset/financehealth/findings/dismiss
// @Summary      DismissFinding
// @Tags         zzz-asset-financehealth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/financehealth/findings/dismiss [post]
func (h *Handler) DismissFinding(c *gin.Context) {
	var req DismissReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.Dismiss(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// FixFinding 执行安全的幂等自动修复动作。
// FixFinding /zzz-asset/financehealth/findings/fix
// @Summary      FixFinding
// @Tags         zzz-asset-financehealth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/financehealth/findings/fix [post]
func (h *Handler) FixFinding(c *gin.Context) {
	var req FixReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	result, err := h.svc.Fix(c.Request.Context(), &req, actorName(c), h.scope(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, result)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var he *HealthError
	if errors.As(err, &he) {
		code := appErr.CodeParamErr
		if he.Code == ErrFindingNotFound {
			code = appErr.CodeNotFound
		}
		response.Fail(c, appErr.New(code, he.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "财务健康服务错误", err))
}
