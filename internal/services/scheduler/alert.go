package scheduler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/modules/webhook"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/hibiken/asynq"
)

// TaskFailure 调度任务失败告警信息。
type TaskFailure struct {
	TaskID     uint
	TaskName   string
	Handler    string
	Error      string
	Attempt    int
	MaxRetries int
	Final      bool
	LogID      uint
	OccurredAt time.Time
}

// AlertNotifier 调度失败告警通知器接口，便于测试与替换实现。
type AlertNotifier interface {
	NotifyTaskFailure(ctx context.Context, failure TaskFailure) error
}

// webhookAlertNotifier 通过公共 Webhook 模块发送调度任务最终失败告警。
// 默认匹配标签 scheduler 的活跃 Webhook；未配置时不报错、不阻塞任务重试。
type webhookAlertNotifier struct {
	tags []string
}

// NewWebhookAlertNotifier 创建基于 Webhook 模块的告警通知器。
func NewWebhookAlertNotifier() AlertNotifier {
	return &webhookAlertNotifier{tags: []string{webhook.TagScheduler}}
}

func (n *webhookAlertNotifier) NotifyTaskFailure(ctx context.Context, failure TaskFailure) error {
	if !failure.Final {
		return nil
	}
	mod := modules.Get("webhook")
	if mod == nil {
		return nil
	}
	provider, ok := mod.(interface{ GetService() *webhook.Service })
	if !ok {
		return nil
	}
	svc := provider.GetService()
	if svc == nil {
		return nil
	}

	title := fmt.Sprintf("⚠️ 调度任务最终失败 - %s", failure.TaskName)
	if strings.TrimSpace(failure.TaskName) == "" {
		title = fmt.Sprintf("⚠️ 调度任务最终失败 - %s", failure.Handler)
	}
	result, err := svc.Send(ctx, &webhook.SendReq{
		Tags:    n.tags,
		Source:  "scheduler",
		Title:   title,
		Content: FormatTaskFailureMarkdown(failure),
		MsgType: "markdown",
		Data: map[string]any{
			"task_id":     failure.TaskID,
			"task_name":   failure.TaskName,
			"handler":     failure.Handler,
			"error":       failure.Error,
			"attempt":     failure.Attempt,
			"max_retries": failure.MaxRetries,
			"log_id":      failure.LogID,
		},
	})
	if err != nil {
		var whErr *webhook.WebhookError
		if errors.As(err, &whErr) && whErr.Code == webhook.ErrNoWebhookTarget {
			return nil
		}
		logger.Warn().Err(err).Uint("task_id", failure.TaskID).Str("task_name", failure.TaskName).Msg("scheduler: 失败告警发送失败")
		return err
	}
	if result == nil || result.Success == 0 {
		logger.Warn().
			Uint("task_id", failure.TaskID).
			Str("task_name", failure.TaskName).
			Msg("scheduler: 失败告警未成功送达任何 Webhook")
	}
	return nil
}

// FormatTaskFailureMarkdown 生成告警正文，供 Webhook 发送和审计排查。
func FormatTaskFailureMarkdown(failure TaskFailure) string {
	errText := strings.TrimSpace(failure.Error)
	if errText == "" {
		errText = "未知错误"
	}
	errText = strings.ReplaceAll(errText, "|", "\\|")
	errText = strings.ReplaceAll(errText, "\n", " ")
	if len(errText) > 500 {
		errText = errText[:500] + "…"
	}
	totalAttempts := failure.MaxRetries + 1
	if totalAttempts < 1 {
		totalAttempts = 1
	}
	occurred := failure.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now()
	}
	return fmt.Sprintf(
		"| 字段 | 值 |\n|---|---|\n| 任务 ID | %d |\n| 任务名称 | %s |\n| 处理器 | %s |\n| 尝试次数 | %d / %d |\n| 任务日志 ID | %d |\n| 发生时间 | %s |\n| 错误信息 | %s |\n\n"+
			"任务已重试耗尽并最终失败，请检查服务日志与任务配置。",
		failure.TaskID, failure.TaskName, failure.Handler, failure.Attempt, totalAttempts,
		failure.LogID, occurred.Format("2006-01-02 15:04:05"), errText,
	)
}

func notifyTaskFailure(notifier AlertNotifier, failure TaskFailure) {
	if notifier == nil || !failure.Final {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := notifier.NotifyTaskFailure(ctx, failure); err != nil {
		logger.Warn().Err(err).Uint("task_id", failure.TaskID).Str("task_name", failure.TaskName).Msg("scheduler: 失败告警通知异常")
	}
}

func taskFailureFromAsynq(ctx context.Context, payload asynqPayload, err error, logID uint, occurredAt time.Time) TaskFailure {
	retryCount, hasRetry := asynq.GetRetryCount(ctx)
	maxRetry, hasMax := asynq.GetMaxRetry(ctx)
	if !hasMax {
		maxRetry = payload.MaxRetries
	}
	taskName := payload.TaskName
	if strings.TrimSpace(taskName) == "" {
		taskName = payload.HandlerName
	}
	final := !hasRetry || retryCount >= maxRetry
	return TaskFailure{
		TaskID:     payload.TaskID,
		TaskName:   taskName,
		Handler:    payload.HandlerName,
		Error:      err.Error(),
		Attempt:    retryCount + 1,
		MaxRetries: maxRetry,
		Final:      final,
		LogID:      logID,
		OccurredAt: occurredAt,
	}
}
