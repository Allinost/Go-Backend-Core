package ops

import (
	"errors"
	"fmt"
	"strconv"

	appErrors "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/Allinost/go-backend-core/internal/services/audit"
	"github.com/gin-gonic/gin"
)

type MaintenanceHandler struct {
	svc *MaintenanceService
}

func NewMaintenanceHandler(svc *MaintenanceService) *MaintenanceHandler {
	return &MaintenanceHandler{svc: svc}
}

// Status 当前维护状态。
// @Summary      当前维护状态
// @Tags         ops-维护
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response{data=MaintenanceStatusResp}
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router       /ops/maintenance [get]
func (h *MaintenanceHandler) Status(c *gin.Context) {
	status, err := h.svc.Status(c.Request.Context())
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
		return
	}
	response.Success(c, status)
}

// Start 开始维护。
// @Summary      开始维护
// @Tags         ops-维护
// @Accept       json
// @Produce      json
// @Param        body  body  StartMaintenanceReq  true  "开始维护请求"
// @Success      200  {object}  response.Response{data=Maintenance}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 409 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router       /ops/maintenance/start [post]
func (h *MaintenanceHandler) Start(c *gin.Context) {
	var req StartMaintenanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	operator := maintenanceActor(c)
	item, err := h.svc.Start(c.Request.Context(), &req, operator)
	if err != nil {
		maintenanceFail(c, err)
		return
	}
	maintenanceAudit(c, "开始维护 mode="+item.Mode+" target="+item.TargetNode)
	response.Success(c, item)
}

// End 结束维护。
// @Summary      结束维护
// @Tags         ops-维护
// @Accept       json
// @Produce      json
// @Param        body  body  EndMaintenanceReq  true  "结束维护请求"
// @Success      200  {object}  response.Response{data=Maintenance}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 409 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router       /ops/maintenance/end [post]
func (h *MaintenanceHandler) End(c *gin.Context) {
	var req EndMaintenanceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	operator := maintenanceActor(c)
	item, err := h.svc.End(c.Request.Context(), &req, operator)
	if err != nil {
		maintenanceFail(c, err)
		return
	}
	maintenanceAudit(c, "结束维护 mode="+item.Mode+" switched_to_l2="+fmt.Sprint(item.SwitchedToL2))
	response.Success(c, item)
}

// History 维护历史。
// @Summary      维护历史
// @Tags         ops-维护
// @Accept       json
// @Produce      json
// @Param        limit  query  int  false  "返回条数，默认 50"
// @Success      200  {object}  response.Response{data=object{items=[]Maintenance}}
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router       /ops/maintenance/history [get]
func (h *MaintenanceHandler) History(c *gin.Context) {
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := h.svc.History(c.Request.Context(), limit)
	if err != nil {
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
		return
	}
	if items == nil {
		items = []Maintenance{}
	}
	response.Success(c, gin.H{"items": items})
}

func maintenanceFail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrMaintenanceActive):
		response.Fail(c, appErrors.New(appErrors.CodeConflict, err.Error()))
	case errors.Is(err, ErrMaintenanceNotFound):
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
	case errors.Is(err, ErrInvalidMaintenanceMode),
		errors.Is(err, ErrMaintenanceSyncRequired),
		errors.Is(err, ErrMaintenanceSyncBack):
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
	default:
		response.Fail(c, appErrors.New(appErrors.CodeSystemErr, err.Error()))
	}
}

func maintenanceActor(c *gin.Context) string {
	if v, ok := c.Get("username"); ok {
		return fmt.Sprint(v)
	}
	return ""
}

func maintenanceAudit(c *gin.Context, detail string) {
	uid := ""
	if v, ok := c.Get("user_id"); ok {
		uid = fmt.Sprint(v)
	}
	if err := audit.RecordUpdate(c.Request.Context(), uid, maintenanceActor(c), "ops.maintenance", detail); err != nil {
		logger.Warn().Err(err).Msg("ops: 维护审计记录失败")
	}
}
