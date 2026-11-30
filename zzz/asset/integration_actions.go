package asset

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 把资产管理能力注册为 MCP/集成动作。
// OpenClaw 使用 owner:read 查询、owner:write 写账单。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	definitions := []action.Definition{
		{
			Name:        "asset.overview",
			Description: "资产总览：总资产、总负债、净资产、流动性/币种统计",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.Overview(ctx)
			},
		},
		{
			Name:        "asset.category.list",
			Description: "列出资产分类（储值/续费/收入/支出）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListCategoriesReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListCategories(ctx, &params)
			},
		},
		{
			Name:        "asset.account.list",
			Description: "列出资产账户（银行卡/信用卡/投资/储值等）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListAccountsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListAccounts(ctx, &params)
			},
		},
		{
			Name:        "asset.item.list",
			Description: "列出储值/续费/固定资产条目",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListItemsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListItems(ctx, &params)
			},
		},
		{
			Name:        "asset.ledger.list",
			Description: "查询收支/转账流水，支持时间/分类/账户/来源筛选",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListLedgerReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListLedger(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "asset.ledger.create",
			Description: "写入分类账单流水（OpenClaw 记账用），默认 source=openclaw",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateLedgerReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if params.Source == "" {
					params.Source = "openclaw"
				}
				return svc.CreateLedger(ctx, &params)
			},
		},
		{
			Name:        "asset.account.create",
			Description: "创建资产账户（银行卡/信用卡/投资/储值等）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateAccountReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateAccount(ctx, &params, "openclaw")
			},
		},
		{
			Name:        "asset.item.create",
			Description: "创建储值/续费/固定资产条目",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateItemReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateItem(ctx, &params, "openclaw")
			},
		},
		{
			Name:        "asset.fx.upsert",
			Description: "写入汇率（1 单位币种 = N CNY），供资产折算使用",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params UpsertFxRateReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.UpsertFxRate(ctx, &params); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
		{
			Name:        "asset.snapshot.create",
			Description: "生成指定日期（或今天）的资产快照",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					SnapDate string `json:"snap_date"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GenerateSnapshot(ctx, params.SnapDate)
			},
		},
		{
			Name:        "asset.bill.monthly",
			Description: "月度账单：收入、支出、结余、分类/来源统计",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BillsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.MonthlyBill(ctx, params.Year, params.Month)
			},
		},
		{
			Name:        "asset.bill.yearly",
			Description: "年度账单：收入、支出、结余、分类/来源统计",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BillsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.YearlyBill(ctx, params.Year)
			},
		},
		{
			Name:        "asset.fx.list",
			Description: "列出最新汇率（1 单位币种 = N CNY）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.ListFxRates(ctx)
			},
		},
		{
			Name:        "asset.retirement.simulate",
			Description: "按参数模拟提前退休曲线",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params SimulateRetirementReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.SimulateRetirement(ctx, &params)
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("asset: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeAssetParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return newErrDetail(ErrParam, "参数解析失败: "+err.Error())
	}
	return nil
}
