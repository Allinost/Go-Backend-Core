package rebalance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将配置模型、工作表与草案能力注册为 MCP/OpenClaw 集成动作。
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
			Name:        "rebalance.profiles.list",
			Description: "查询资产配置模型与目标权重列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListProfilesReq
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListProfiles(ctx, &params, actionScope(req))
			},
		},
		{
			Name:        "rebalance.profile.get",
			Description: "查看单个资产配置模型详情",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetProfile(ctx, params.ID, actionScope(req))
			},
		},
		{
			Name:        "rebalance.profile.create",
			Description: "创建资产配置模型",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateProfileReq
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateProfile(ctx, &params, rebalanceActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "rebalance.profile.update",
			Description: "更新资产配置模型",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateProfileReq
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.UpdateProfile(ctx, params.ID, &params.UpdateProfileReq, rebalanceActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "rebalance.targets.replace",
			Description: "全量替换配置模型目标权重（合计需为 100%）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					ReplaceTargetsReq
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ReplaceTargets(ctx, params.ID, &params.ReplaceTargetsReq, actionScope(req))
			},
		},
		{
			Name:        "rebalance.worksheet",
			Description: "计算再平衡工作表：当前配置、目标、偏离、触发阈值与买卖建议",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID   int64  `json:"id"`
					AsOf string `json:"as_of"`
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.Worksheet(ctx, params.ID, actionScope(req), params.AsOf)
			},
		},
		{
			Name:        "rebalance.draft.create",
			Description: "保存再平衡工作表草案快照",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					CreateDraftReq
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateDraft(ctx, params.ID, &params.CreateDraftReq, rebalanceActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "rebalance.drafts.list",
			Description: "查询配置模型的再平衡草案列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeRebalanceActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListDrafts(ctx, params.ID, actionScope(req))
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("rebalance: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeRebalanceActionParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return newErrDetail(ErrInvalidParams, "参数解析失败: %v", err)
	}
	return nil
}

func rebalanceActionActor(req action.Request) string {
	if v := strings.TrimSpace(req.Actor); v != "" {
		return v
	}
	return "openclaw"
}
