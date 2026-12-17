package ia

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 把投资分析只读查询与对账单导入注册为 MCP/集成动作。
// OpenClaw 可通过 MCP 工具把同花顺/券商数据推入 IA，无需直接访问数据库。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	definitions := []action.Definition{
		{
			Name:        "ia.account.list",
			Description: "列出投资分析账户，可按主体/类型/状态过滤",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListAccountsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListAccounts(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "ia.overview",
			Description: "投资组合总览：各账户成本、市值、盈亏、现金",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.Overview(ctx)
			},
		},
		{
			Name:        "ia.position.list",
			Description: "投资持仓列表，可按账户/资产类型/状态过滤",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListPositionsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListPositions(ctx, &params)
			},
		},
		{
			Name:        "ia.transaction.list",
			Description: "投资交易列表，可按账户/标的/类型/时间过滤",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListTransactionsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				params.Normalize()
				items, hasMore, total, err := svc.ListTransactions(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "ia.import.transactions_json",
			Description: "导入标准化 JSON 交易列表（OpenClaw/券商只读适配），按元组查重",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ImportTxJSONReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ImportTransactionsJSON(ctx, &params)
			},
		},
		{
			Name:        "ia.import.transactions_csv",
			Description: "导入券商对账单 CSV/文本（OpenClaw 可先导出再调用）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ImportTxReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ImportTransactions(ctx, &params)
			},
		},
		{
			Name:        "ia.position.opening.list",
			Description: "查询期初持仓（重放基线）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					AccountID string `json:"account_id"`
				}
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListOpeningPositions(ctx, params.AccountID)
			},
		},
		{
			Name:        "ia.position.opening.import",
			Description: "批量导入期初持仓（只建立重放基线，不生成交易）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ImportOpeningPositionsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				params.Actor = req.Actor
				return svc.ImportOpeningPositions(ctx, &params)
			},
		},
		{
			Name:        "ia.position.snapshot.import",
			Description: "导入持仓时点快照（只存快照，不生成交易也不改持仓）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ImportPositionSnapshotsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				params.Actor = req.Actor
				return svc.ImportPositionSnapshots(ctx, &params)
			},
		},
		{
			Name:        "ia.position.snapshot.list",
			Description: "查询持仓时点快照",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListPositionSnapshotsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListPositionSnapshots(ctx, &params)
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("ia: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeIAParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return NewIAError(ErrInvalidParams, "参数解析失败: %v", err)
	}
	return nil
}
