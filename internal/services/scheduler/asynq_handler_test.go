package scheduler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAsynqConfigConsumesTaskQueue 验证 asynq worker 消费 scheduler:tasks 队列，
// 否则 enqueueTask 写入的任务永远不会被执行。
func TestAsynqConfigConsumesTaskQueue(t *testing.T) {
	cfg := asynqConfig(4)
	require.Equal(t, 4, cfg.Concurrency)
	require.Equal(t, 1, cfg.Queues[taskQueue], "worker 必须消费 scheduler:tasks 队列")
}
