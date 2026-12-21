package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/modules/webhook"
	"github.com/Allinost/go-backend-core/zzz/financehealth"
)

type Service struct {
	repo *Repository
	now  func() time.Time
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo, now: time.Now}
}

func (s *Service) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Service) healthService() *financehealth.Service {
	mod := modules.Get("zzz-asset")
	if mod == nil {
		return nil
	}
	provider, ok := mod.(interface{ GetFinanceHealthService() *financehealth.Service })
	if !ok {
		return nil
	}
	return provider.GetFinanceHealthService()
}

func (s *Service) webhookService() *webhook.Service {
	mod := modules.Get("webhook")
	if mod == nil {
		return nil
	}
	provider, ok := mod.(interface{ GetService() *webhook.Service })
	if !ok {
		return nil
	}
	return provider.GetService()
}

func (s *Service) BuildSnapshot(ctx context.Context) (*Snapshot, error) {
	now := s.currentTime()
	since := now.Add(-24 * time.Hour)
	snap := &Snapshot{
		GeneratedAt: now.Format(time.RFC3339), Status: "ok",
		Warnings: make([]string, 0),
	}
	if svc := s.healthService(); svc != nil {
		resp, err := svc.Run(ctx, "", financehealth.AccessScope{All: true})
		if err != nil {
			snap.Warnings = append(snap.Warnings, "财务健康检查失败: "+err.Error())
		} else if resp != nil {
			snap.FinanceHealth.Available = true
			snap.FinanceHealth.Categories = resp.Categories
			snap.FinanceHealth.Summary = FinanceHealthSummary{
				Critical: resp.Summary.Critical, Error: resp.Summary.Error,
				Warning: resp.Summary.Warning, Info: resp.Summary.Info,
				Total: resp.Summary.Total, Open: resp.Summary.Open, Dismissed: resp.Summary.Dismissed,
			}
		}
	} else {
		snap.Warnings = append(snap.Warnings, "财务健康服务未初始化")
	}

	taskCounts, logCounts, err := s.repo.SchedulerStats(ctx, since)
	if err != nil {
		return nil, err
	}
	snap.Scheduler = SchedulerSnapshot{
		TasksActive: taskCounts["active"], TasksPaused: taskCounts["paused"],
		LogsSuccess: logCounts["success"], LogsFailed: logCounts["failed"],
		LogsTimeout: logCounts["timeout"], LogsRunning: logCounts["running"],
	}
	backupCounts, failedJobs, err := s.repo.BackupStats(ctx, since)
	if err != nil {
		return nil, err
	}
	snap.Backups = BackupSnapshot{
		Pending: backupCounts["pending"], Running: backupCounts["running"],
		Success: backupCounts["success"], Failed: backupCounts["failed"],
		RecentFailed: failedJobs,
	}
	pending, batches, err := s.repo.ImportReviewStats(ctx)
	if err != nil {
		return nil, err
	}
	snap.ImportReview = ImportReviewSnapshot{NeedsReviewRows: pending, Batches: batches}
	tracked, sent, lastSent, err := s.repo.AlertStats(ctx, since)
	if err != nil {
		return nil, err
	}
	snap.Alerts = AlertSnapshot{TrackedKeys: tracked, Sent24h: sent, LastSentAt: lastSent}
	if isSnapshotDegraded(snap) {
		snap.Status = "degraded"
	}
	return snap, nil
}

func isSnapshotDegraded(snap *Snapshot) bool {
	if snap == nil {
		return false
	}
	h := snap.FinanceHealth.Summary
	if snap.FinanceHealth.Available && (h.Critical > 0 || h.Error > 0) {
		return true
	}
	if len(snap.Backups.RecentFailed) > 0 {
		return true
	}
	return snap.Scheduler.LogsFailed+snap.Scheduler.LogsTimeout > 0
}

func hashString(parts ...string) string {
	h := sha256.New()
	h.Write([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(h.Sum(nil))
}

func formatFinanceHealthAlertTitle(f financehealth.Finding) string {
	name := f.EntityName
	if strings.TrimSpace(name) == "" {
		name = f.Code
	}
	return "财务健康告警[" + strings.ToUpper(f.Severity) + "] - " + name
}

func formatFinanceHealthAlertContent(f financehealth.Finding) string {
	msg := strings.TrimSpace(f.Message)
	detail := strings.TrimSpace(f.Detail)
	entity := f.EntityType
	if f.EntityID != "" {
		entity += ":" + f.EntityID
	}
	var b strings.Builder
	b.WriteString("| 字段 | 值 |\n|---|---|\n")
	b.WriteString("| 级别 | " + f.Severity + " |\n")
	b.WriteString("| 分类 | " + f.Category + " |\n")
	b.WriteString("| 编码 | " + f.Code + " |\n")
	b.WriteString("| 实体 | " + entity + " |\n")
	b.WriteString("| 消息 | " + msg + " |\n")
	if detail != "" {
		b.WriteString("| 详情 | " + detail + " |\n")
	}
	if f.NavigateTo != "" {
		b.WriteString("| 处理入口 | " + f.NavigateTo + " |\n")
	}
	b.WriteString("\n数据哈希: " + f.DataHash + "\n")
	return b.String()
}

func formatBackupFailedAlertTitle(job FailedBackupJob) string {
	return fmt.Sprintf("备份任务失败告警 - %s #%d", job.Type, job.ID)
}

func formatBackupFailedAlertContent(job FailedBackupJob) string {
	finished := "未知"
	if job.FinishedAt != nil {
		finished = job.FinishedAt.Format("2006-01-02 15:04:05")
	}
	errText := strings.TrimSpace(job.Error)
	if errText == "" {
		errText = "未知错误"
	}
	return fmt.Sprintf("| 字段 | 值 |\n|---|---|\n| 任务 ID | %d |\n| 任务类型 | %s |\n| 完成时间 | %s |\n| 错误信息 | %s |\n\n请检查备份任务日志与对象存储/数据库连接。",
		job.ID, job.Type, finished, errText)
}

type alertPayload struct {
	key      string
	dataHash string
	severity string
	title    string
	content  string
	data     map[string]any
}

// RunAlertScan 扫描财务健康 critical/error findings 与近 24 小时失败备份任务，按 12 小时冷却去重发送 Webhook。
func (s *Service) RunAlertScan(ctx context.Context) (*AlertScanResult, error) {
	now := s.currentTime()
	cooldownSince := now.Add(-12 * time.Hour)
	result := &AlertScanResult{Errors: make([]string, 0)}
	whSvc := s.webhookService()

	process := func(alert alertPayload) {
		result.Scanned++
		sentBefore, err := s.repo.AlertStateSentSince(ctx, alert.key, alert.dataHash, cooldownSince)
		if err != nil {
			result.Errors = append(result.Errors, "读取告警状态失败: "+err.Error())
			result.Failed++
			return
		}
		if sentBefore {
			result.Skipped++
			return
		}
		state := &AlertState{
			AlertKey: alert.key, DataHash: alert.dataHash,
			Severity: alert.severity, Title: alert.title, Message: alert.content,
		}
		if whSvc == nil {
			result.NoWebhookTarget = true
			result.Skipped++
			return
		}
		sendRes, sendErr := whSvc.Send(ctx, &webhook.SendReq{
			Tags: []string{webhook.TagObservability}, Source: "observability",
			Title: alert.title, Content: alert.content, MsgType: "markdown", Data: alert.data,
		})
		if sendErr != nil {
			var whErr *webhook.WebhookError
			if errors.As(sendErr, &whErr) && whErr.Code == webhook.ErrNoWebhookTarget {
				result.NoWebhookTarget = true
				result.Skipped++
				return
			}
			result.Failed++
			result.Errors = append(result.Errors, sendErr.Error())
			_ = s.repo.SaveAlertState(ctx, state, false, sendErr.Error())
			return
		}
		if sendRes == nil || sendRes.Success == 0 {
			msg := "未成功送达任何 Webhook"
			result.Failed++
			result.Errors = append(result.Errors, alert.title+": "+msg)
			_ = s.repo.SaveAlertState(ctx, state, false, msg)
			return
		}
		if err := s.repo.SaveAlertState(ctx, state, true, ""); err != nil {
			result.Errors = append(result.Errors, "保存告警状态失败: "+err.Error())
		}
		result.AlertsSent++
	}

	if svc := s.healthService(); svc != nil {
		resp, err := svc.Run(ctx, "", financehealth.AccessScope{All: true})
		if err != nil {
			result.Errors = append(result.Errors, "财务健康检查失败: "+err.Error())
		} else if resp != nil {
			for _, f := range resp.Findings {
				if f.Dismissed || (f.Severity != financehealth.SeverityCritical && f.Severity != financehealth.SeverityError) {
					continue
				}
				process(alertPayload{
					key:      "finance_health:" + f.Code + ":" + f.EntityType + ":" + f.EntityID,
					dataHash: f.DataHash, severity: f.Severity,
					title:   formatFinanceHealthAlertTitle(f),
					content: formatFinanceHealthAlertContent(f),
					data: map[string]any{
						"code": f.Code, "severity": f.Severity, "category": f.Category,
						"entity_type": f.EntityType, "entity_id": f.EntityID, "navigate_to": f.NavigateTo,
					},
				})
			}
		}
	}

	since := now.Add(-24 * time.Hour)
	_, failedJobs, err := s.repo.BackupStats(ctx, since)
	if err != nil {
		result.Errors = append(result.Errors, "读取备份任务失败: "+err.Error())
	} else {
		for _, job := range failedJobs {
			hash := hashString(
				fmt.Sprintf("%d", job.ID), job.Type, job.Error,
				func() string {
					if job.FinishedAt != nil {
						return job.FinishedAt.UTC().Format(time.RFC3339)
					}
					return ""
				}(),
			)
			process(alertPayload{
				key:      fmt.Sprintf("backup_failed:%d", job.ID),
				dataHash: hash, severity: "error",
				title:   formatBackupFailedAlertTitle(job),
				content: formatBackupFailedAlertContent(job),
				data: map[string]any{
					"job_id": job.ID, "type": job.Type, "error": job.Error,
				},
			})
		}
	}
	return result, nil
}

func (s *Service) ListAlertStates(ctx context.Context, limit int) ([]AlertState, error) {
	return s.repo.ListAlertStates(ctx, limit)
}
