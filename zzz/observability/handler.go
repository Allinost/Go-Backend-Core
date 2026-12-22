package observability

import (
	"errors"
	"strconv"
	"strings"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/internal/services/monitor"
	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
)

type Handler struct {
	svc        *Service
	rbac       *svcAuth.RBACService
	metrics    *monitor.MetricsRegistry
	findings   *prometheus.GaugeVec
	backupJobs *prometheus.GaugeVec
	scheduler  *prometheus.GaugeVec
	importRows *prometheus.GaugeVec
	alertsSent *prometheus.GaugeVec
}

func NewHandler(svc *Service, rbac *svcAuth.RBACService, metrics *monitor.MetricsRegistry) *Handler {
	h := &Handler{svc: svc, rbac: rbac, metrics: metrics}
	if metrics != nil {
		h.findings = metrics.NewGauge("finance_health_findings", "当前财务健康 findings 数量", "severity")
		h.backupJobs = metrics.NewGauge("backup_jobs", "近 24 小时备份任务数量", "status")
		h.scheduler = metrics.NewGauge("scheduler_task_logs_24h", "近 24 小时调度任务执行日志数量", "status")
		h.importRows = metrics.NewGauge("import_review_pending_rows", "IA 导入待复核行数")
		h.alertsSent = metrics.NewGauge("alerts_sent_24h", "近 24 小时成功发送告警数")
	}
	return h
}

// Status /ops/observability/status
// @Summary      Status
// @Tags         ops-observability
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /ops/observability/status [get]
func (h *Handler) Status(c *gin.Context) {
	snap, err := h.svc.BuildSnapshot(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, snap)
}

// Alerts /ops/observability/alerts
// @Summary      Alerts
// @Tags         ops-observability
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /ops/observability/alerts [get]
func (h *Handler) Alerts(c *gin.Context) {
	limit := 50
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			response.ParamErr(c, "limit 取值范围为 1-200")
			return
		}
		limit = v
	}
	items, err := h.svc.ListAlertStates(c.Request.Context(), limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{"items": items})
}

// ScanAlerts /ops/observability/alerts/scan
// @Summary      ScanAlerts
// @Tags         ops-observability
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /ops/observability/alerts/scan [post]
func (h *Handler) ScanAlerts(c *gin.Context) {
	res, err := h.svc.RunAlertScan(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, res)
}

// Metrics /ops/observability/metrics
// @Summary      Metrics
// @Tags         ops-observability
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  response.Response
// @Router       /ops/observability/metrics [get]
func (h *Handler) Metrics(c *gin.Context) {
	snap, err := h.svc.BuildSnapshot(c.Request.Context())
	if err != nil {
		response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "采集可观测性指标失败", err))
		return
	}
	if h.findings != nil {
		h.findings.Reset()
		s := snap.FinanceHealth.Summary
		h.findings.WithLabelValues("critical").Set(float64(s.Critical))
		h.findings.WithLabelValues("error").Set(float64(s.Error))
		h.findings.WithLabelValues("warning").Set(float64(s.Warning))
		h.findings.WithLabelValues("info").Set(float64(s.Info))
	}
	if h.backupJobs != nil {
		h.backupJobs.Reset()
		h.backupJobs.WithLabelValues("pending").Set(float64(snap.Backups.Pending))
		h.backupJobs.WithLabelValues("running").Set(float64(snap.Backups.Running))
		h.backupJobs.WithLabelValues("success").Set(float64(snap.Backups.Success))
		h.backupJobs.WithLabelValues("failed").Set(float64(snap.Backups.Failed))
	}
	if h.scheduler != nil {
		h.scheduler.Reset()
		h.scheduler.WithLabelValues("success").Set(float64(snap.Scheduler.LogsSuccess))
		h.scheduler.WithLabelValues("failed").Set(float64(snap.Scheduler.LogsFailed))
		h.scheduler.WithLabelValues("timeout").Set(float64(snap.Scheduler.LogsTimeout))
		h.scheduler.WithLabelValues("running").Set(float64(snap.Scheduler.LogsRunning))
	}
	if h.importRows != nil {
		h.importRows.WithLabelValues().Set(float64(snap.ImportReview.NeedsReviewRows))
	}
	if h.alertsSent != nil {
		h.alertsSent.WithLabelValues().Set(float64(snap.Alerts.Sent24h))
	}
	if h.metrics != nil {
		h.metrics.Handler().ServeHTTP(c.Writer, c.Request)
		return
	}
	c.String(200, "")
}

func (h *Handler) fail(c *gin.Context, err error) {
	var oe *ObservabilityError
	if errors.As(err, &oe) {
		response.Fail(c, appErr.New(appErr.CodeParamErr, oe.Message))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "可观测性服务错误", err))
}
