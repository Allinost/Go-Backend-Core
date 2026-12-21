package wealth

import (
	"errors"
	"strconv"
	"strings"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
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

// Overview 统一财富总览：资产 + 投资 + 对账 + 口径质量。
// Overview /zzz-asset/wealth/overview
// @Summary      Overview
// @Tags         zzz-asset-wealth
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/wealth/overview [get]
func (h *Handler) Overview(c *gin.Context) {
	var subjectID *int64
	if raw := strings.TrimSpace(c.Query("subject_id")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || v <= 0 {
			response.ParamErr(c, "subject_id 应为正整数")
			return
		}
		subjectID = &v
	}
	resp, err := h.svc.Overview(c.Request.Context(), subjectID)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var we *WealthError
	if errors.As(err, &we) {
		code := appErr.CodeParamErr
		if we.Code == ErrInvalidParams {
			code = appErr.CodeParamErr
		}
		response.Fail(c, appErr.New(code, we.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "统一财富总览服务错误", err))
}
