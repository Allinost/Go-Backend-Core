package observability

import (
	"context"
	"encoding/json"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	centralscheduler "github.com/Allinost/go-backend-core/internal/services/scheduler"
)

const alertScanTaskName = "observability_alert_scan"

type alertScanHandler struct {
	svc *Service
}

func (h *alertScanHandler) Name() string { return alertScanTaskName }

func (h *alertScanHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	_, err := h.svc.RunAlertScan(ctx)
	return err
}

func RegisterSchedulerTask(svc *Service) {
	if svc == nil {
		return
	}
	schedMod := modules.Get("scheduler")
	if schedMod == nil {
		return
	}
	sm, ok := schedMod.(*centralscheduler.Module)
	if !ok {
		return
	}
	s := sm.GetScheduler()
	if s == nil {
		return
	}
	centralscheduler.RegisterHandler(&alertScanHandler{svc: svc})
	tasks, err := s.ListTasks()
	if err == nil {
		for _, t := range tasks {
			if t.Name == alertScanTaskName {
				return
			}
		}
	}
	if err := s.AddTask(&centralscheduler.Task{
		Name:       alertScanTaskName,
		Type:       centralscheduler.TaskTypeInterval,
		Expression: "15m",
		Handler:    alertScanTaskName,
		Status:     centralscheduler.TaskStatusActive,
		Timeout:    120,
	}); err != nil {
		logger.Warn().Err(err).Str("task", alertScanTaskName).Msg("observability: 注册告警扫描任务失败")
	}
}
