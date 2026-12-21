package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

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
		{
			Name:        "ia.import.review.batches",
			Description: "查询导入待复核批次列表，参数 {status?, account_id?, page?, page_size?}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListImportBatchesReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListImportBatches(ctx, &params)
			},
		},
		{
			Name:        "ia.import.review.rows",
			Description: "查询导入待复核行列表，参数 {batch_id?, status?: needs_review|all|..., account_id?, page?, page_size?}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListImportReviewRowsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListImportReviewRows(ctx, &params)
			},
		},
		{
			Name:        "ia.import.review.row.get",
			Description: "查询单个导入待复核行详情，参数 {id}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GetImportReviewRow(ctx, params.ID)
			},
		},
		{
			Name:        "ia.import.review.confirm",
			Description: "确认导入单个待复核行，参数 {id, note?}；重复交易不新增流水",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID   int64  `json:"id"`
					Note string `json:"note"`
				}
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ConfirmImportRow(ctx, params.ID, params.Note, iaActionActor(req))
			},
		},
		{
			Name:        "ia.import.review.ignore",
			Description: "忽略单个导入待复核行，参数 {id, note?}",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID   int64  `json:"id"`
					Note string `json:"note"`
				}
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.IgnoreImportRow(ctx, params.ID, params.Note, iaActionActor(req))
			},
		},
		{
			Name:        "ia.import.review.reimport",
			Description: "提交修正后的交易数据重新导入，参数 {id, ...ImportTransactionItem}",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					ImportTransactionItem
				}
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ReimportImportRow(ctx, params.ID, &params.ImportTransactionItem, iaActionActor(req))
			},
		},
		{
			Name:        "ia.import.review.batch",
			Description: "批量确认/忽略待复核行，参数 {ids:[], action:'confirm'|'ignore', note?}，单次最多 200 行，返回逐行结果",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BatchImportReviewReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				return svc.BatchReviewImportRows(ctx, &params, iaActionActor(req))
			},
		},
		{
			Name:        "ia.import.review.export",
			Description: "按筛选导出导入复核行 CSV（最多 5000 行），参数 {batch_id?, status?, account_id?}，返回 {content_type, csv}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListImportReviewRowsReq
				if err := decodeIAParams(req, &params); err != nil {
					return nil, err
				}
				data, err := svc.ExportImportReviewCSV(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"content_type": "text/csv; charset=utf-8", "csv": string(data)}, nil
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

func iaActionActor(req action.Request) string {
	if actor := strings.TrimSpace(req.Actor); actor != "" {
		return actor
	}
	return "openclaw"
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
