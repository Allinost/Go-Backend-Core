package asset

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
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
				items, hasMore, total, err := svc.ListLedgerScoped(ctx, &params, assetActionScope(req))
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "asset.ledger.create",
			Description: "写入分类账单流水（OpenClaw 记账用），默认 source=openclaw；同步回写账户余额",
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
				return svc.CreateLedgerScoped(ctx, &params, assetActionScope(req))
			},
		},
		{
			Name:        "asset.ledger.batch_create",
			Description: "批量写入分类账单流水（按 source+external_id 幂等，单次最多 10000 条），逐条回写账户余额",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BatchCreateLedgerReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if params.Source == "" {
					params.Source = "openclaw"
				}
				return svc.CreateLedgerBatchScoped(ctx, &params, assetActionScope(req))
			},
		},
		{
			Name:        "asset.ledger.update",
			Description: "修改分类账单流水，自动回写账户余额差额",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID       int64 `json:"id"`
					LedgerID int64 `json:"ledger_id"`
					UpdateLedgerReq
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.LedgerID
				}
				return svc.UpdateLedgerScoped(ctx, id, &params.UpdateLedgerReq, assetActionScope(req))
			},
		},
		{
			Name:        "asset.ledger.delete",
			Description: "删除分类账单流水，回滚对应账户余额",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID       int64 `json:"id"`
					LedgerID int64 `json:"ledger_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.LedgerID
				}
				if err := svc.DeleteLedgerScoped(ctx, id, assetActionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "id": id}, nil
			},
		},
		{
			Name:        "asset.category.update",
			Description: "修改资产分类",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID         int64 `json:"id"`
					CategoryID int64 `json:"category_id"`
					UpdateCategoryReq
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.CategoryID
				}
				return svc.UpdateCategory(ctx, id, &params.UpdateCategoryReq)
			},
		},
		{
			Name:        "asset.category.delete",
			Description: "删除资产分类（被引用时拒绝）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID         int64 `json:"id"`
					CategoryID int64 `json:"category_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.CategoryID
				}
				if err := svc.DeleteCategory(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "id": id}, nil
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
			Name:        "asset.account.update",
			Description: "修改资产账户",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID        int64 `json:"id"`
					AccountID int64 `json:"account_id"`
					UpdateAccountReq
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.AccountID
				}
				return svc.UpdateAccount(ctx, id, &params.UpdateAccountReq, "openclaw")
			},
		},
		{
			Name:        "asset.account.delete",
			Description: "删除资产账户（存在条目/流水引用时拒绝）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID        int64 `json:"id"`
					AccountID int64 `json:"account_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.AccountID
				}
				if err := svc.DeleteAccount(ctx, id); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "id": id}, nil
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
			Name:        "asset.fx.status",
			Description: "汇率新鲜度：最新日期、年龄、是否超过 36 小时",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.FxRateStatuses(ctx)
			},
		},
		{
			Name:        "asset.fx.sync",
			Description: "立即同步公开汇率源",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.SyncFxRates(ctx, nil)
			},
		},
		{
			Name:        "asset.retirement.plan.get",
			Description: "读取退休规划方案详情（参数化阶段/福利/事件/资产关联/负债/情景；金额单位元字符串，收益率小数如 0.03=3%，日期 YYYY-MM 或 YYYY-MM-DD）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID     int64 `json:"id"`
					PlanID int64 `json:"plan_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.PlanID
				}
				if id <= 0 {
					return nil, newErrDetail(ErrParam, "id/plan_id 必填")
				}
				if svc.retireSvc == nil {
					return nil, newErrDetail(ErrParam, "退休规划服务未初始化")
				}
				return svc.retireSvc.GetPlan(ctx, id, ret.AccessScope{All: true})
			},
		},
		{
			Name:        "asset.retirement.plan.create",
			Description: "创建退休规划方案（写操作，需 owner:write 且带 request_id 幂等；base_date/birth_date 支持 YYYY-MM-DD 或 YYYY-MM，收益率小数，金额单位元）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ret.CreatePlanReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if svc.retireSvc == nil {
					return nil, newErrDetail(ErrParam, "退休规划服务未初始化")
				}
				actor := "openclaw"
				if req.Actor != "" {
					actor = req.Actor
				}
				return svc.retireSvc.CreatePlan(ctx, &params, actor, ret.AccessScope{All: true})
			},
		},
		{
			Name:        "asset.retirement.baseline.derive",
			Description: "派生退休基线建议（只返回建议不写入）：财富流动本金、账本 1-24 个月支出基线、保险保费、IA 配置、Goals 与可选健康预算；金额元，收益率小数",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID     int64 `json:"id"`
					PlanID int64 `json:"plan_id"`
					Months int   `json:"months"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				id := params.ID
				if id == 0 {
					id = params.PlanID
				}
				if id <= 0 {
					return nil, newErrDetail(ErrParam, "id/plan_id 必填")
				}
				if svc.retireSvc == nil {
					return nil, newErrDetail(ErrParam, "退休规划服务未初始化")
				}
				return svc.retireSvc.DeriveBaseline(ctx, id, params.Months, ret.AccessScope{All: true})
			},
		},
		{
			Name:        "asset.retirement.simulate",
			Description: "按新契约模拟退休方案（不落库）：monthly 确定性多情景 + 蒙特卡洛 10000 paths 默认 + 敏感性 + 风险门禁；plan_id 必填（旧参数已删除）；金额元，收益率小数如 0.03=3%，日期 YYYY-MM",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					PlanID int64 `json:"plan_id"`
					ID     int64 `json:"id"`
					ret.SimulateReq
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				planID := params.PlanID
				if planID == 0 {
					planID = params.ID
				}
				if planID <= 0 {
					return nil, newErrDetail(ErrParam, "plan_id 必填（旧退休模拟参数已删除）")
				}
				if params.SaveRun {
					return nil, newErrDetail(ErrParam, "只读 action 不允许 save_run=true，请使用 HTTP API 并具备 asset.retirement.update 权限")
				}
				if svc.retireSvc == nil {
					return nil, newErrDetail(ErrParam, "退休规划服务未初始化")
				}
				res, _, err := svc.retireSvc.Simulate(ctx, planID, &params.SimulateReq, "openclaw", ret.AccessScope{All: true})
				return res, err
			},
		},
		{
			Name:        "asset.retirement.compare",
			Description: "对比退休方案多情景结果（保守/基准/乐观/压力，可过滤 scenario_codes）；金额元，收益率小数，日期 YYYY-MM",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					PlanID int64 `json:"plan_id"`
					ID     int64 `json:"id"`
					ret.CompareReq
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				planID := params.PlanID
				if planID == 0 {
					planID = params.ID
				}
				if planID <= 0 {
					return nil, newErrDetail(ErrParam, "plan_id 必填")
				}
				if svc.retireSvc == nil {
					return nil, newErrDetail(ErrParam, "退休规划服务未初始化")
				}
				return svc.retireSvc.Compare(ctx, planID, &params.CompareReq, ret.AccessScope{All: true})
			},
		},
		// ---------- 复式记账 ----------
		{
			Name:        "asset.journal.list",
			Description: "复式凭证列表，支持主体/类型/时间过滤",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListJournalsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListJournalsScoped(ctx, &params, assetActionScope(req))
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "asset.journal.create",
			Description: "创建复式凭证（OpenClaw 记账），默认 source=openclaw",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateJournalReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if params.Source == "" {
					params.Source = "openclaw"
				}
				return svc.CreateJournalScoped(ctx, &params, "openclaw", assetActionScope(req))
			},
		},
		{
			Name:        "asset.journal.transfer",
			Description: "账户互转，支持跨币种",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateTransferReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if params.Source == "" {
					params.Source = "openclaw"
				}
				return svc.CreateTransferScoped(ctx, &params, "openclaw", assetActionScope(req))
			},
		},
		{
			Name:        "asset.journal.refund",
			Description: "按原凭证生成退款冲销凭证",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					JournalID  int64  `json:"journal_id"`
					OccurredAt string `json:"occurred_at"`
					Note       string `json:"note"`
					ExternalID string `json:"external_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateRefundScoped(ctx, params.JournalID, &RefundReq{
					OccurredAt: params.OccurredAt, Note: params.Note, Source: "openclaw", ExternalID: params.ExternalID,
				}, "openclaw", assetActionScope(req))
			},
		},
		{
			Name:        "asset.journal.trash",
			Description: "将凭证移入回收站，保留 30 天",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					JournalID int64  `json:"journal_id"`
					Reason    string `json:"reason"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				if err := svc.TrashJournalScoped(ctx, params.JournalID, "openclaw", params.Reason, assetActionScope(req)); err != nil {
					return nil, err
				}
				return map[string]any{"ok": true}, nil
			},
		},
		// ---------- 预算 / 规则 ----------
		{
			Name:        "asset.budget.list",
			Description: "预算列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListBudgetsReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListBudgets(ctx, &params)
			},
		},
		{
			Name:        "asset.budget.create",
			Description: "创建预算",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateBudgetReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateBudget(ctx, &params, "openclaw")
			},
		},
		{
			Name:        "asset.budget.progress",
			Description: "预算执行进度",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params BudgetProgressReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.BudgetProgress(ctx, &params)
			},
		},
		{
			Name:        "asset.rule.list",
			Description: "分类规则列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListCategoryRulesReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListCategoryRules(ctx, &params)
			},
		},
		{
			Name:        "asset.rule.create",
			Description: "创建分类规则（dry_run/auto）",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateCategoryRuleReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateCategoryRule(ctx, &params)
			},
		},
		{
			Name:        "asset.rule.dry_run",
			Description: "试跑分类规则，返回命中规则",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params RuleMatchInput
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.DryRunCategoryRules(ctx, &params)
			},
		},
		// ---------- 提醒 / 保险 ----------
		{
			Name:        "asset.reminder.list",
			Description: "财务提醒列表（信用卡/预算/保费）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListRemindersReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListReminders(ctx, &params)
			},
		},
		{
			Name:        "asset.reminder.scan",
			Description: "扫描并生成财务提醒",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, _ action.Request) (any, error) {
				return svc.ScanReminders(ctx)
			},
		},
		{
			Name:        "asset.insurance.policy.list",
			Description: "保险保单列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListInsurancePoliciesReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListInsurancePolicies(ctx, &params)
			},
		},
		{
			Name:        "asset.insurance.policy.create",
			Description: "创建保险保单",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateInsurancePolicyReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateInsurancePolicy(ctx, &params, "openclaw")
			},
		},
		{
			Name:        "asset.insurance.premium.generate",
			Description: "生成保单缴费计划",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					PolicyID  int64  `json:"policy_id"`
					Count     int    `json:"count"`
					StartDate string `json:"start_date"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.GeneratePremiums(ctx, params.PolicyID, &GeneratePremiumsReq{
					Count: params.Count, StartDate: params.StartDate,
				})
			},
		},
		{
			Name:        "asset.insurance.premium.pay",
			Description: "缴纳保费并生成复式凭证",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					PremiumID        int64  `json:"premium_id"`
					AccountID        int64  `json:"account_id"`
					ExpenseAccountID int64  `json:"expense_account_id"`
					PaidDate         string `json:"paid_date"`
					Note             string `json:"note"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.PayPremium(ctx, params.PremiumID, &PayPremiumReq{
					AccountID: params.AccountID, ExpenseAccountID: params.ExpenseAccountID,
					PaidDate: params.PaidDate, Note: params.Note,
				}, "openclaw")
			},
		},
		// ---------- 报表 ----------
		{
			Name:        "asset.report.annual",
			Description: "年度报表：收入/支出/净额/月度/分类",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params AnnualReportReq
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.AnnualReport(ctx, params.Year, params.SubjectID)
			},
		},
		{
			Name:        "asset.report.archives",
			Description: "年度报表归档列表",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					Year      int    `json:"year"`
					SubjectID *int64 `json:"subject_id"`
				}
				if err := decodeAssetParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListArchives(ctx, params.Year, params.SubjectID)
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

// assetActionScope MCP 管理员保持 All 范围；普通调用者按归属用户隔离。
func assetActionScope(req action.Request) AccessScope {
	return AccessScope{UserID: req.UserID, All: req.Admin}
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
