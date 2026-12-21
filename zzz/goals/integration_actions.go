package goals

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将理财目标能力注册为 MCP/OpenClaw 集成动作。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	actionScope := func(req action.Request) AccessScope {
		if req.Admin {
			return AccessScope{All: true, UserID: req.UserID}
		}
		return AccessScope{UserID: req.UserID}
	}
	definitions := []action.Definition{
		{
			Name:        "goals.list",
			Description: "查询理财目标列表、账户份额估值与汇总进度",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListGoalsReq
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListGoals(ctx, &params, actionScope(req))
			},
		},
		{
			Name:        "goals.get",
			Description: "查看单个理财目标详情（账户份额估值明细）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetGoal(ctx, params.ID, actionScope(req))
			},
		},
		{
			Name:        "goals.projection",
			Description: "计算理财目标三情景储蓄投影、所需月投与里程碑",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID     int64  `json:"id"`
					AsOf   string `json:"as_of"`
					Months int    `json:"months"`
				}
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetGoalProjection(ctx, params.ID, actionScope(req), params.AsOf, params.Months)
			},
		},
		{
			Name:        "goals.create",
			Description: "创建理财目标（目标金额/日期/月投/三情景收益率）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateGoalReq
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateGoal(ctx, &params, goalActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "goals.update",
			Description: "更新理财目标字段",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateGoalReq
				}
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.UpdateGoal(ctx, params.ID, &params.UpdateGoalReq, goalActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "goals.shares.replace",
			Description: "全量替换理财目标关联的账户份额",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					ReplaceSharesReq
				}
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ReplaceGoalShares(ctx, params.ID, &params.ReplaceSharesReq, actionScope(req))
			},
		},
		{
			Name:        "goals.delete",
			Description: "删除理财目标（软删除）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeGoalActionParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.DeleteGoal(ctx, params.ID, goalActionActor(req), actionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("goals: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeGoalActionParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return newErrDetail(ErrInvalidParams, "参数解析失败: %v", err)
	}
	return nil
}

func goalActionActor(req action.Request) string {
	if v := strings.TrimSpace(req.Actor); v != "" {
		return v
	}
	return "openclaw"
}
