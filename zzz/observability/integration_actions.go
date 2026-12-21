package observability

import (
	"context"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将可观测性状态与告警扫描注册为 MCP/OpenClaw 集成动作。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	definitions := []action.Definition{
		{
			Name:        "observability.status",
			Description: "统一可观测性状态：财务健康摘要、调度近 24h 日志、备份失败/任务计数、导入待复核与告警统计",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.BuildSnapshot(ctx)
			},
		},
		{
			Name:        "observability.alerts.scan",
			Description: "扫描财务健康 critical/error findings 与近 24h 失败备份任务并发送 Webhook 告警（12h 冷却去重）",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Mutating:    true,
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.RunAlertScan(ctx)
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("observability: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}
