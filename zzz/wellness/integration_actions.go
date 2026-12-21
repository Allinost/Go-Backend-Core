package wellness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将个人健康管理能力注册为 MCP/OpenClaw 集成动作。
// 作用域校验、幂等与调用审计由 integration 网关统一处理。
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
			Name:        "wellness.profiles.list",
			Description: "查询个人健康档案列表（支持 subject_id/keyword 分页过滤）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ProfileListReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListProfiles(ctx, &params, actionScope(req))
			},
		},
		{
			Name:        "wellness.profile.get",
			Description: "查看单个个人健康档案",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetProfile(ctx, params.ID, actionScope(req))
			},
		},
		{
			Name:        "wellness.profile.create",
			Description: "创建个人健康档案（仅最小化规划信息，不保存病历/影像原文）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateProfileReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateProfile(ctx, &params, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.profile.update",
			Description: "更新个人健康档案字段",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateProfileReq
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.UpdateProfile(ctx, params.ID, &params.UpdateProfileReq, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.profile.delete",
			Description: "删除个人健康档案（软删除并级联软删除预算/情景）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.DeleteProfile(ctx, params.ID, wellnessActionActor(req), actionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
		{
			Name:        "wellness.budgets.list",
			Description: "查询医疗/长期照护预算列表（支持 profile_id/subject_id 分页过滤）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BudgetListReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListBudgets(ctx, &params, actionScope(req))
			},
		},
		{
			Name:        "wellness.budget.create",
			Description: "创建医疗/长期照护预算假设（金额固定 4 位小数）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateBudgetReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateBudget(ctx, &params, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.budget.update",
			Description: "更新健康预算字段与数据质量/来源",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateBudgetReq
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.UpdateBudget(ctx, params.ID, &params.UpdateBudgetReq, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.budget.delete",
			Description: "删除健康预算（软删除）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.DeleteBudget(ctx, params.ID, wellnessActionActor(req), actionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
		{
			Name:        "wellness.scenarios.list",
			Description: "查询健康寿命情景列表（默认情景优先）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ScenarioListReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListScenarios(ctx, &params, actionScope(req))
			},
		},
		{
			Name:        "wellness.scenario.create",
			Description: "创建健康寿命情景（健康寿命年限/照护持续年数/启用/默认）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateScenarioReq
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateScenario(ctx, &params, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.scenario.update",
			Description: "更新健康寿命情景字段",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateScenarioReq
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.UpdateScenario(ctx, params.ID, &params.UpdateScenarioReq, wellnessActionActor(req), actionScope(req))
			},
		},
		{
			Name:        "wellness.scenario.delete",
			Description: "删除健康寿命情景（软删除）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.DeleteScenario(ctx, params.ID, wellnessActionActor(req), actionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
		{
			Name:        "wellness.retirement_suggestions",
			Description: "只读生成健康预算/情景对应的医疗与长期照护退休现金流事件建议（不自动写入退休方案）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID         int64  `json:"id"`
					StartMonth string `json:"start_month"`
				}
				if err := decodeWellnessActionParams(req, &params); err != nil {
					return nil, err
				}
				return svc.RetirementSuggestions(ctx, params.ID, params.StartMonth, actionScope(req))
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("wellness: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeWellnessActionParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return newErrDetail(ErrInvalidParams, "参数解析失败: %v", err)
	}
	return nil
}

func wellnessActionActor(req action.Request) string {
	if v := strings.TrimSpace(req.Actor); v != "" {
		return v
	}
	return "openclaw"
}
