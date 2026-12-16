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
func (h *Handler) ListModules(c *gin.Context) {
	items, err := h.svc.ModuleCatalog(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"modules": items})
}

// CreateExport 创建异步模块化导出任务。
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
