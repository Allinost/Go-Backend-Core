package asset

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	centralscheduler "github.com/Allinost/go-backend-core/internal/services/scheduler"
)

const (
	assetSnapshotTaskName     = "asset_daily_snapshot"
	assetFxSyncTaskName       = "asset_fx_sync"
	assetJournalPurgeTaskName = "asset_journal_purge"
	assetReminderTaskName     = "asset_reminder_scan"
)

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

type fxSyncHandler struct {
	svc *Service
}

func (h *fxSyncHandler) Name() string { return assetFxSyncTaskName }

func (h *fxSyncHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	results, err := h.svc.SyncFxRates(ctx, nil)
	if err != nil {
		return err
	}
	logger.Info().Int("count", len(results)).Msg("asset: 汇率同步完成")
	return nil
}

type journalPurgeHandler struct {
	svc *Service
}

func (h *journalPurgeHandler) Name() string { return assetJournalPurgeTaskName }

func (h *journalPurgeHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	n, err := h.svc.PurgeTrash(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		logger.Info().Int64("purged", n).Msg("asset: 清理过期凭证回收站")
	}
	return nil
}

type reminderScanHandler struct {
	svc *Service
}

func (h *reminderScanHandler) Name() string { return assetReminderTaskName }

func (h *reminderScanHandler) Execute(ctx context.Context, _ json.RawMessage) error {
	if h.svc == nil {
		return nil
	}
	result, err := h.svc.ScanReminders(ctx)
	if err != nil {
		return err
	}
	if result.Created > 0 {
		logger.Info().Int("created", result.Created).Msg("asset: 生成财务提醒")
	}
	return nil
}

// registerSchedulerTask 注册资产快照、汇率同步、回收站清理与提醒任务。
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
	centralscheduler.RegisterHandler(&fxSyncHandler{svc: m.svc})
	centralscheduler.RegisterHandler(&journalPurgeHandler{svc: m.svc})
	centralscheduler.RegisterHandler(&reminderScanHandler{svc: m.svc})

	ensureCronTask(s, assetSnapshotTaskName, "0 5 0 * * *", 60)
	// 汇率源通常在 UTC 00:00 后更新，留出缓冲；服务时区为 UTC+8，对应北京时间 08:20。
	ensureCronTask(s, assetFxSyncTaskName, "0 20 8 * * *", 60)
	ensureCronTask(s, assetJournalPurgeTaskName, "0 40 0 * * *", 60)
	ensureCronTask(s, assetReminderTaskName, "0 50 0 * * *", 60)
}

func ensureCronTask(s *centralscheduler.Scheduler, name, expression string, timeout int) {
	tasks, err := s.ListTasks()
	if err == nil {
		for _, t := range tasks {
			if t.Name != name {
				continue
			}
			if t.Type != centralscheduler.TaskTypeCron || t.Expression != expression || t.Status != centralscheduler.TaskStatusActive {
				t.Type = centralscheduler.TaskTypeCron
				t.Expression = expression
				t.Status = centralscheduler.TaskStatusActive
				if err := s.UpdateTask(&t); err != nil {
					logger.Warn().Err(err).Str("task", name).Msg("asset: 更新调度任务失败")
				}
			}
			return
		}
	}
	if err := s.AddTask(&centralscheduler.Task{
		Name:       name,
		Type:       centralscheduler.TaskTypeCron,
		Expression: expression,
		Handler:    name,
		Status:     centralscheduler.TaskStatusActive,
		Timeout:    timeout,
	}); err != nil {
		logger.Warn().Err(err).Str("task", name).Msg("asset: 注册调度任务失败")
	}
}
