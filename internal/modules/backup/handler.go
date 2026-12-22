package backup

import (
	"errors"
	"strconv"
	"time"

	appErrors "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func actorName(c *gin.Context) string {
	if v, ok := c.Get("username"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, "id 必须是正整数")
		return 0, false
	}
	return id, true
}

// ListModules 返回可导出的逻辑模块与表清单。
// @Summary      获取可导出的逻辑模块与表清单
// @Description  需 ops.backup.read 权限
// @Tags         backup
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response{data=object{modules=[]ModuleCatalog}}
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/modules [get]
func (h *Handler) ListModules(c *gin.Context) {
	items, err := h.svc.ModuleCatalog(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"modules": items})
}

// CreateExport 创建异步模块化导出任务。
// @Summary      创建异步模块化导出任务
// @Description  需 ops.backup.execute 权限；modules 为空或 ["all"] 表示全量导出
// @Tags         backup
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  ExportReq  false  "导出参数（可选）"
// @Success      200  {object}  response.Response{data=Job}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/exports [post]
func (h *Handler) CreateExport(c *gin.Context) {
	var req ExportReq
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.ParamErr(c, "参数错误: "+err.Error())
			return
		}
	}
	job, err := h.svc.StartExportJob(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, job)
}

// ListJobs 分页查询导出与恢复演练任务。
// @Summary      分页查询导出与恢复演练任务
// @Description  需 ops.backup.read 权限
// @Tags         backup
// @Security     BearerAuth
// @Produce      json
// @Param        type       query  string  false  "任务类型 export/restore_dry_run"
// @Param        status     query  string  false  "任务状态 pending/running/success/failed"
// @Param        page       query  int     false  "页码（默认 1）"
// @Param        page_size  query  int     false  "每页数量（1-100，默认 20）"
// @Success      200  {object}  response.Response{data=JobListResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/jobs [get]
func (h *Handler) ListJobs(c *gin.Context) {
	var filter JobFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ListJobs(c.Request.Context(), &filter)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// GetJob 查询单个任务。
// @Summary      查询单个备份任务详情
// @Description  需 ops.backup.read 权限；report 为导出 manifest 或 dry-run 报告
// @Tags         backup
// @Security     BearerAuth
// @Produce      json
// @Param        id  path  int  true  "任务 ID"
// @Success      200  {object}  response.Response{data=Job}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/jobs/{id} [get]
func (h *Handler) GetJob(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	job, err := h.svc.GetJob(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, job)
}

// DryRunRestore 执行只读恢复演练。
// @Summary      执行只读恢复演练（dry-run）
// @Description  需 ops.backup.execute 权限；加密备份需提供 password，只读校验并写入任务历史
// @Tags         backup
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body  RestoreDryRunReq  true  "恢复演练参数"
// @Success      200  {object}  response.Response{data=DryRunResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/restore/dry-run [post]
func (h *Handler) DryRunRestore(c *gin.Context) {
	var req RestoreDryRunReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.DryRunRestore(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

// Artifact 获取导出产物的短期下载地址。
// @Summary      获取导出产物短期下载地址
// @Description  需 ops.backup.read 权限；返回 15 分钟有效的产物签名地址
// @Tags         backup
// @Security     BearerAuth
// @Produce      json
// @Param        id    path   int     true   "任务 ID"
// @Param        part  query  string  false  "产物部分 manifest/data"
// @Success      200  {object}  response.Response{data=ArtifactResp}
// @Failure      400  {object}  response.Response
// @Failure      401  {object}  response.Response
// @Failure      403  {object}  response.Response
// @Failure      404  {object}  response.Response
// @Failure      500  {object}  response.Response
// @Router       /backup/jobs/{id}/artifact [get]
func (h *Handler) Artifact(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	resp, err := h.svc.ArtifactURL(c.Request.Context(), id, c.Query("part"), 15*time.Minute)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrJobNotFound):
		response.Fail(c, appErrors.New(appErrors.CodeNotFound, err.Error()))
	case errors.Is(err, ErrInvalidModule), errors.Is(err, ErrInvalidRequest), errors.Is(err, ErrManifestInvalid):
		response.Fail(c, appErrors.New(appErrors.CodeParamErr, err.Error()))
	default:
		response.Fail(c, appErrors.Wrap(appErrors.CodeSystemErr, "备份服务错误", err))
	}
}
