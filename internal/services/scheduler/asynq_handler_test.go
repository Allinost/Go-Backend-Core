package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/require"
)

// TestAsynqConfigConsumesTaskQueue 验证 asynq worker 消费 scheduler:tasks 队列，
// 否则 enqueueTask 写入的任务永远不会被执行。
func TestAsynqConfigConsumesTaskQueue(t *testing.T) {
	cfg := asynqConfig(4)
	require.Equal(t, 4, cfg.Concurrency)
	require.Equal(t, 1, cfg.Queues[taskQueue], "worker 必须消费 scheduler:tasks 队列")
}

type captureAlertNotifier struct {
	failures []TaskFailure
}

func (n *captureAlertNotifier) NotifyTaskFailure(ctx context.Context, failure TaskFailure) error {
	n.failures = append(n.failures, failure)
	return nil
}

type failingTaskHandler struct {
	name string
	err  error
}

func (h *failingTaskHandler) Name() string { return h.name }
func (h *failingTaskHandler) Execute(ctx context.Context, payload json.RawMessage) error {
	return h.err
}

// TestAsynqHandlerFailureRecordsLogAndReturnsError 验证失败任务记录 failed 日志并返回错误，
// 让 asynq 按 MaxRetries 自动重试；成功路径记录 success。
func TestAsynqHandlerFailureRecordsLogAndReturnsError(t *testing.T) {
	store := NewInMemoryStore()
	h := &failingTaskHandler{name: "test_fail_handler", err: errors.New("boom")}
	RegisterHandler(h)
	payload, err := json.Marshal(asynqPayload{TaskID: 99, HandlerName: h.Name()})
	require.NoError(t, err)

	handler := NewAsynqHandler(store, nil)
	processErr := handler.ProcessTask(context.Background(), asynq.NewTask("scheduler:execute", payload))
	require.ErrorContains(t, processErr, "boom")

	logs, err := store.TaskLogs(99)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	require.Equal(t, TaskLogFailed, logs[0].Status)
	require.Contains(t, logs[0].Error, "boom")
	require.NotNil(t, logs[0].EndedAt)

	// 成功路径
	okHandler := &failingTaskHandler{name: "test_ok_handler", err: nil}
	RegisterHandler(okHandler)
	okPayload, err := json.Marshal(asynqPayload{TaskID: 100, HandlerName: okHandler.Name()})
	require.NoError(t, err)
	require.NoError(t, handler.ProcessTask(context.Background(), asynq.NewTask("scheduler:execute", okPayload)))
	okLogs, err := store.TaskLogs(100)
	require.NoError(t, err)
	require.Len(t, okLogs, 1)
	require.Equal(t, TaskLogSuccess, okLogs[0].Status)
	require.NotNil(t, okLogs[0].EndedAt)
}

// TestAsynqHandlerSendsFinalFailureAlert 验证最终失败会触发告警通知器，并携带任务、错误与尝试信息。
func TestAsynqHandlerSendsFinalFailureAlert(t *testing.T) {
	store := NewInMemoryStore()
	h := &failingTaskHandler{name: "test_alert_handler", err: errors.New("disk full")}
	RegisterHandler(h)
	payload, err := json.Marshal(asynqPayload{
		TaskID: 101, TaskName: "备份任务", HandlerName: h.Name(), MaxRetries: 0,
	})
	require.NoError(t, err)

	notifier := &captureAlertNotifier{}
	handler := NewAsynqHandler(store, nil)
	handler.SetAlertNotifier(notifier)
	require.ErrorContains(t, handler.ProcessTask(context.Background(), asynq.NewTask("scheduler:execute", payload)), "disk full")
	require.Len(t, notifier.failures, 1)
	f := notifier.failures[0]
	require.Equal(t, uint(101), f.TaskID)
	require.Equal(t, "备份任务", f.TaskName)
	require.Equal(t, h.Name(), f.Handler)
	require.Equal(t, "disk full", f.Error)
	require.Equal(t, 1, f.Attempt)
	require.Equal(t, 0, f.MaxRetries)
	require.True(t, f.Final)
	require.NotZero(t, f.LogID)
	content := FormatTaskFailureMarkdown(f)
	require.Contains(t, content, "备份任务")
	require.Contains(t, content, "disk full")
	require.Contains(t, content, "1 / 1")

	// 成功路径不应触发失败告警。
	notifier.failures = nil
	okHandler := &failingTaskHandler{name: "test_alert_ok_handler"}
	RegisterHandler(okHandler)
	okPayload, err := json.Marshal(asynqPayload{TaskID: 102, TaskName: "正常任务", HandlerName: okHandler.Name()})
	require.NoError(t, err)
	require.NoError(t, handler.ProcessTask(context.Background(), asynq.NewTask("scheduler:execute", okPayload)))
	require.Empty(t, notifier.failures)
}

// TestWebhookAlertNotifierWithoutWebhookModuleNoops 验证未注册 Webhook 模块时告警静默跳过，不影响任务重试/日志。
func TestWebhookAlertNotifierWithoutWebhookModuleNoops(t *testing.T) {
	n := NewWebhookAlertNotifier()
	err := n.NotifyTaskFailure(context.Background(), TaskFailure{
		TaskID: 1, TaskName: "t", Handler: "h", Error: "e", Attempt: 1, MaxRetries: 0, Final: true,
	})
	require.NoError(t, err)
}
