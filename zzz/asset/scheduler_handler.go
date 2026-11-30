package asset

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	centralscheduler "github.com/Allinost/go-backend-core/internal/services/scheduler"
)

const assetSnapshotTaskName = "asset_daily_snapshot"

type dailySnapshotHandler struct {
	svc *Service
}

func (h *dailySnapshotHandler) Name() string { return assetSnapshotTaskName }

func (h *dailySnapshotHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	_, err := h.svc.GenerateSnapshot(ctx, time.Now().Format("2006-01-02"))
	return err
}

// registerSchedulerTask 在 centralized scheduler 中注册每日资产快照任务。
func (m *Module) registerSchedulerTask() {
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
	centralscheduler.RegisterHandler(&dailySnapshotHandler{svc: m.svc})

	tasks, err := s.ListTasks()
	if err == nil {
		for _, t := range tasks {
			if t.Name == assetSnapshotTaskName {
				// 旧版本使用 24h interval；升级为每天 00:05。
				if t.Type != centralscheduler.TaskTypeCron || t.Expression != "0 5 0 * * *" {
					t.Type = centralscheduler.TaskTypeCron
					t.Expression = "0 5 0 * * *"
					t.Status = centralscheduler.TaskStatusActive
					if err := s.UpdateTask(&t); err != nil {
						logger.Warn().Err(err).Msg("asset: 更新每日快照任务失败")
					}
				}
				return
			}
		}
	}
	if err := s.AddTask(&centralscheduler.Task{
		Name:       assetSnapshotTaskName,
		Type:       centralscheduler.TaskTypeCron,
		Expression: "0 5 0 * * *",
		Handler:    assetSnapshotTaskName,
		Status:     centralscheduler.TaskStatusActive,
		Timeout:    60,
	}); err != nil {
		logger.Warn().Err(err).Msg("asset: 注册每日快照任务失败")
	}
}
