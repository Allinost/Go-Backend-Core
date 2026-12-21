package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将备份模块目录、导出任务与只读恢复演练能力注册为 MCP/OpenClaw 集成动作。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	definitions := []action.Definition{
		{
			Name:        "backup.modules.list",
			Description: "列出可模块化备份导出/恢复校验的模块与表清单",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.ModuleCatalog(ctx)
			},
		},
		{
			Name:        "backup.jobs.list",
			Description: "查询备份导出/恢复演练任务列表",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var filter JobFilter
				if err := decodeBackupParams(req, &filter); err != nil {
					return nil, err
				}
				return svc.ListJobs(ctx, &filter)
			},
		},
		{
			Name:        "backup.job.get",
			Description: "查看单个备份导出/恢复演练任务详情",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeBackupParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetJob(ctx, params.ID)
			},
		},
		{
			Name:        "backup.export.create",
			Description: "创建模块化备份导出任务（异步执行并生成 manifest/校验和/产物）",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ExportReq
				if err := decodeBackupParams(req, &params); err != nil {
					return nil, err
				}
				return svc.StartExportJob(ctx, &params, backupActionActor(req))
			},
		},
		{
			Name:        "backup.restore.dry_run",
			Description: "执行只读恢复 dry-run 校验并生成报告（不改业务数据）",
			Scopes:      []string{authz.ScopeIntegrationManage},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params RestoreDryRunReq
				if err := decodeBackupParams(req, &params); err != nil {
					return nil, err
				}
				return svc.DryRunRestore(ctx, &params, backupActionActor(req))
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("backup: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeBackupParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return fmt.Errorf("backup: 参数解析失败: %w", err)
	}
	return nil
}

func backupActionActor(req action.Request) string {
	if v := strings.TrimSpace(req.Actor); v != "" {
		return v
	}
	return "openclaw"
}
