package financehealth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 将财务健康中心能力注册为 MCP/OpenClaw 集成动作。
// API Key 作用域与动作作用域校验、调用审计由 integration 网关统一处理。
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
			Name:        "finance.health.findings",
			Description: "执行财务健康检查并返回 findings 与汇总，可按 category 过滤",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					Category string `json:"category"`
				}
				if err := decodeHealthParams(req, &params); err != nil {
					return nil, err
				}
				return svc.Run(ctx, params.Category, actionScope(req))
			},
		},
		{
			Name:        "finance.health.dismissals",
			Description: "列出已忽略的财务健康 finding 及其失效绑定哈希",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				return svc.ListDismissals(ctx, actionScope(req))
			},
		},
		{
			Name:        "finance.health.dismiss",
			Description: "忽略指定 finding（绑定 key + data_hash，数据变化后自动重新出现）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params DismissReq
				if err := decodeHealthParams(req, &params); err != nil {
					return nil, err
				}
				return svc.Dismiss(ctx, &params, actionActor(req), actionScope(req))
			},
		},
		{
			Name:        "finance.health.fix",
			Description: "执行财务健康 finding 的安全自动修复动作并写入修复日志",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params FixReq
				if err := decodeHealthParams(req, &params); err != nil {
					return nil, err
				}
				return svc.Fix(ctx, &params, actionActor(req), actionScope(req))
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("financehealth: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeHealthParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return NewHealthError(ErrInvalidRequest, "参数解析失败: "+err.Error())
	}
	return nil
}

func actionActor(req action.Request) string {
	if v := strings.TrimSpace(req.Actor); v != "" {
		return v
	}
	return "openclaw"
}
