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
