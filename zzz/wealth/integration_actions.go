package wealth

import (
	"context"
	"encoding/json"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将统一财富总览注册为 MCP/OpenClaw 只读集成动作。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	return registry.Register(action.Definition{
		Name:        "wealth.overview",
		Description: "统一财富总览：资产账户/独立条目与投资分析账户统一 CNY 聚合、去重对账与指标质量",
		Scopes:      []string{authz.ScopeOwnerRead},
		Handler: func(ctx context.Context, req action.Request) (any, error) {
			var params struct {
				SubjectID *int64 `json:"subject_id"`
			}
			if len(req.Params) > 0 {
				if err := json.Unmarshal(req.Params, &params); err != nil {
					return nil, newErrDetail(ErrInvalidParams, "参数解析失败: %v", err)
				}
			}
			return svc.Overview(ctx, params.SubjectID)
		},
	})
}
