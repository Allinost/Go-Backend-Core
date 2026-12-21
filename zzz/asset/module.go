// Package asset 资产管理模块：账户/条目/估值/收支流水/资产总览/账单。
// 投资交易与持仓真值仍在 zzz/ia，本模块只做资产总账与报表。
package asset

import (
	"context"
	"fmt"
	"time"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/internal/services/configcenter"
	"github.com/Allinost/go-backend-core/internal/services/outbox"
	"github.com/Allinost/go-backend-core/zzz/financehealth"
	"github.com/Allinost/go-backend-core/zzz/goals"
	"github.com/Allinost/go-backend-core/zzz/rebalance"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/wealth"
	"github.com/Allinost/go-backend-core/zzz/wellness"
	"github.com/gin-gonic/gin"
)

type Module struct {
	repo         *Repository
	svc          *Service
	h            *Handler
	retireSvc    *ret.Service
	retireH      *ret.Handler
	goalsSvc     *goals.Service
	goalsH       *goals.Handler
	wealthSvc    *wealth.Service
	wealthH      *wealth.Handler
	rebalanceSvc *rebalance.Service
	rebalanceH   *rebalance.Handler
	financeSvc   *financehealth.Service
	financeH     *financehealth.Handler
	authMW       gin.HandlerFunc
	rbac         *svcAuth.RBACService
}

// GetFinanceHealthService 暴露财务健康服务，供可观测性等宿主动态读取。
func (m *Module) GetFinanceHealthService() *financehealth.Service { return m.financeSvc }

func NewModule() *Module { return &Module{} }

// RefreshFxRates 供财务健康中心等模块触发公开汇率源同步。
func (m *Module) RefreshFxRates(ctx context.Context, currencies []string) error {
	if m.svc == nil {
		return fmt.Errorf("asset: 服务未初始化")
	}
	_, err := m.svc.SyncFxRates(ctx, currencies)
	return err
}

func (m *Module) Name() string { return "zzz-asset" }

func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("asset: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	m.h = NewHandler(m.svc)
	// FX Provider 启用/优先级持久化到配置中心 system_config；不可用时降级为进程内配置。
	cfgCtx, cancelCfg := context.WithTimeout(context.Background(), 3*time.Second)
	fxStore := configcenter.NewSQLStore(pg.SQLDB)
	if err := fxStore.Init(cfgCtx); err != nil {
		logger.Warn().Err(err).Msg("asset: system_config 不可用，FX Provider 配置仅生效于当前进程")
	} else {
		m.svc.SetFxProviderStore(fxStore)
		if err := m.svc.LoadFxProviderConfig(cfgCtx); err != nil {
			logger.Warn().Err(err).Msg("asset: 加载 FX Provider 配置失败，使用默认优先级/启用状态")
		}
	}
	cancelCfg()
	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("asset: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("asset: auth 模块类型异常")
	}
	m.authMW = am.AuthMiddleware()
	m.rbac = am.RBAC()
	m.h.rbac = m.rbac
	// 资产管理宿主：统一承载目标/财富/再平衡/财务健康/退休规划等子域。
	retRepo := ret.NewRepository(pg.SQLDB)
	m.retireSvc = ret.NewService(retRepo)
	m.wealthSvc = wealth.NewService(wealth.NewRepository(pg.SQLDB))
	m.goalsSvc = goals.NewService(goals.NewRepository(pg.SQLDB))
	m.rebalanceSvc = rebalance.NewService(rebalance.NewRepository(pg.SQLDB))
	m.financeSvc = financehealth.NewService(financehealth.NewRepository(pg.SQLDB))
	m.financeSvc.SetFxRefresher(m)
	providers := newAssetRetirementProviders(m.repo, m.svc, m.wealthSvc, m.goalsSvc)
	wellnessSvc := wellness.NewService(wellness.NewRepository(pg.SQLDB))
	healthProvider := newWellnessHealthProvider(wellnessSvc)
	m.retireSvc.SetProviders(providers, providers, providers, providers, providers, providers, healthProvider)
	m.svc.SetRetirementService(m.retireSvc)
	m.retireH = ret.NewHandler(m.retireSvc, m.rbac)
	m.goalsH = goals.NewHandler(m.goalsSvc, m.rbac)
	m.wealthH = wealth.NewHandler(m.wealthSvc, m.rbac)
	m.rebalanceH = rebalance.NewHandler(m.rebalanceSvc, m.rbac)
	m.financeH = financehealth.NewHandler(m.financeSvc, m.rbac)
	if foodMod := modules.Get("zzz-food"); foodMod != nil {
		if bridge, ok := foodMod.(interface {
			AddStoredValueTxnByID(ctx context.Context, cardID int64, txnType string, amount float64, note string) error
		}); ok {
			m.svc.SetFoodBridge(bridge)
		}
	}
	if err := SeedPermissions(m.rbac); err != nil {
		return err
	}
	if err := goals.SeedPermissions(m.rbac); err != nil {
		return err
	}
	if err := wealth.SeedPermissions(m.rbac); err != nil {
		return err
	}
	if err := rebalance.SeedPermissions(m.rbac); err != nil {
		return err
	}
	if err := financehealth.SeedPermissions(m.rbac); err != nil {
		return err
	}

	if integration := modules.Get("integration"); integration != nil {
		if provider, ok := integration.(interface{ Outbox() *outbox.Service }); ok {
			if svc := provider.Outbox(); svc != nil {
				m.svc.SetEventEmitter(svc)
			}
		}
	}

	type actionProvider interface {
		Actions() *action.Registry
	}
	if provider, ok := modules.Get("integration").(actionProvider); ok {
		if registry := provider.Actions(); registry != nil {
			if err := RegisterActions(registry, m.svc); err != nil {
				logger.Error().Err(err).Msg("asset: 注册集成动作失败")
			}
			if err := goals.RegisterActions(registry, m.goalsSvc); err != nil {
				logger.Error().Err(err).Msg("asset: 注册理财目标动作失败")
			}
			if err := wealth.RegisterActions(registry, m.wealthSvc); err != nil {
				logger.Error().Err(err).Msg("asset: 注册统一财富动作失败")
			}
			if err := rebalance.RegisterActions(registry, m.rebalanceSvc); err != nil {
				logger.Error().Err(err).Msg("asset: 注册再平衡动作失败")
			}
			if err := financehealth.RegisterActions(registry, m.financeSvc); err != nil {
				logger.Error().Err(err).Msg("asset: 注册财务健康动作失败")
			}
		}
	}
	m.registerSchedulerTask()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := m.svc.EnsureFxRatesFresh(ctx); err != nil {
			logger.Warn().Err(err).Msg("asset: 启动时检查汇率失败")
		}
	}()
	logger.Info().Msg("asset: 资产管理模块初始化完成")
	return nil
}

func (m *Module) Close() error { return nil }

func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}

	// 分类
	r.GET("/categories", need("asset.category", "read"), m.h.ListCategories)
	r.POST("/categories", need("asset.category", "create"), m.h.CreateCategory)
	r.PUT("/categories/:id", need("asset.category", "update"), m.h.UpdateCategory)
	r.DELETE("/categories/:id", need("asset.category", "delete"), m.h.DeleteCategory)

	// 财务主体
	r.GET("/subjects", need("asset.subject", "read"), m.h.ListSubjects)
	r.POST("/subjects", need("asset.subject", "create"), m.h.CreateSubject)
	r.GET("/subjects/:id", need("asset.subject", "read"), m.h.GetSubject)
	r.PUT("/subjects/:id", need("asset.subject", "update"), m.h.UpdateSubject)
	r.DELETE("/subjects/:id", need("asset.subject", "delete"), m.h.DeleteSubject)
	r.GET("/subjects/:id/members", need("asset.subject", "read"), m.h.ListSubjectMembers)
	r.POST("/subjects/:id/members", need("asset.subject", "update"), m.h.AddSubjectMember)
	r.DELETE("/subjects/:id/members/:user_id", need("asset.subject", "update"), m.h.RemoveSubjectMember)

	// 账户
	r.GET("/accounts", need("asset.account", "read"), m.h.ListAccounts)
	r.POST("/accounts", need("asset.account", "create"), m.h.CreateAccount)
	r.GET("/accounts/:id", need("asset.account", "read"), m.accountAccess(false), m.h.GetAccount)
	r.GET("/accounts/:id/ia-valuation", need("asset.account", "read"), m.accountAccess(false), m.h.GetIAAccountValuation)
	r.GET("/accounts/:id/shares", need("asset.share", "read"), m.accountAccess(false), m.h.ListAccountShares)
	r.POST("/accounts/:id/shares", need("asset.share", "create"), m.accountAccess(true), m.h.AddAccountShare)
	r.DELETE("/accounts/:id/shares/:subject_id", need("asset.share", "delete"), m.accountAccess(true), m.h.RemoveAccountShare)
	r.PUT("/accounts/:id", need("asset.account", "update"), m.accountAccess(true), m.h.UpdateAccount)
	r.DELETE("/accounts/:id", need("asset.account", "delete"), m.accountAccess(true), m.h.DeleteAccount)

	// 条目
	r.GET("/items", need("asset.item", "read"), m.h.ListItems)
	r.POST("/items", need("asset.item", "create"), m.h.CreateItem)
	r.GET("/items/:id", need("asset.item", "read"), m.h.GetItem)
	r.PUT("/items/:id", need("asset.item", "update"), m.h.UpdateItem)
	r.POST("/items/:id/stored-value-txn", need("asset.item", "update"), m.h.AddItemStoredValueTxn)
	r.DELETE("/items/:id", need("asset.item", "delete"), m.h.DeleteItem)

	// 估值
	r.GET("/valuations", need("asset.valuation", "read"), m.h.ListValuations)
	r.POST("/valuations", need("asset.valuation", "create"), m.h.CreateValuation)

	// 流水
	r.GET("/ledger", need("asset.ledger", "read"), m.h.ListLedger)
	r.GET("/ledger/export", need("asset.ledger", "read"), m.h.ExportLedger)
	r.POST("/ledger", need("asset.ledger", "create"), m.h.CreateLedger)
	r.POST("/ledger/batch", need("asset.ledger", "create"), m.h.BatchCreateLedger)
	r.GET("/ledger/:id", need("asset.ledger", "read"), m.h.GetLedger)
	r.PUT("/ledger/:id", need("asset.ledger", "update"), m.h.UpdateLedger)
	r.DELETE("/ledger/:id", need("asset.ledger", "delete"), m.h.DeleteLedger)

	// 复式记账凭证
	r.GET("/journals", need("asset.journal", "read"), m.h.ListJournals)
	r.POST("/journals", need("asset.journal", "create"), m.h.CreateJournal)
	r.GET("/journals/reconciliation", need("asset.journal", "read"), m.h.JournalReconciliation)
	r.GET("/journals/bills/monthly", need("asset.journal", "read"), m.h.MonthlyJournalBill)
	r.POST("/journals/transfer", need("asset.journal", "create"), m.h.CreateTransfer)
	r.GET("/journals/trash", need("asset.trash", "read"), m.h.ListTrash)
	r.POST("/journals/trash/purge", need("asset.trash", "delete"), m.h.PurgeTrash)
	r.POST("/journals/trash/:id/restore", need("asset.trash", "delete"), m.h.RestoreJournal)
	r.GET("/journals/:id", need("asset.journal", "read"), m.h.GetJournal)
	r.DELETE("/journals/:id", need("asset.journal", "delete"), m.h.TrashJournal)
	r.POST("/journals/:id/refund", need("asset.journal", "create"), m.h.CreateRefund)
	r.POST("/journals/:id/apply-rules", need("asset.rule", "update"), m.h.ApplyRulesToJournal)

	// 预算
	r.GET("/budgets", need("asset.budget", "read"), m.h.ListBudgets)
	r.POST("/budgets", need("asset.budget", "create"), m.h.CreateBudget)
	r.GET("/budgets/progress", need("asset.budget", "read"), m.h.BudgetProgress)
	r.GET("/budgets/:id", need("asset.budget", "read"), m.h.GetBudget)
	r.PUT("/budgets/:id", need("asset.budget", "update"), m.h.UpdateBudget)
	r.DELETE("/budgets/:id", need("asset.budget", "delete"), m.h.DeleteBudget)

	// 预算组/默认月度计划/单月覆盖/结转/复制与支出洞察
	r.GET("/budget-groups", need("asset.budget", "read"), m.h.ListBudgetGroups)
	r.POST("/budget-groups", need("asset.budget", "create"), m.h.CreateBudgetGroup)
	r.GET("/budget-groups/:id", need("asset.budget", "read"), m.h.GetBudgetGroup)
	r.PUT("/budget-groups/:id", need("asset.budget", "update"), m.h.UpdateBudgetGroup)
	r.DELETE("/budget-groups/:id", need("asset.budget", "delete"), m.h.DeleteBudgetGroup)
	r.GET("/budget-groups/:id/items", need("asset.budget", "read"), m.h.GetBudgetGroupItems)
	r.PUT("/budget-groups/:id/items", need("asset.budget", "update"), m.h.ReplaceBudgetGroupItems)
	r.GET("/budget-groups/:id/plan", need("asset.budget", "read"), m.h.GetBudgetGroupPlan)
	r.PUT("/budget-groups/:id/overrides/:period_key", need("asset.budget", "update"), m.h.ReplaceBudgetMonthOverrides)
	r.DELETE("/budget-groups/:id/overrides/:period_key", need("asset.budget", "update"), m.h.DeleteBudgetMonthOverrides)
	r.POST("/budget-groups/:id/copy", need("asset.budget", "update"), m.h.CopyBudgetMonth)
	r.GET("/spending-insights", need("asset.budget", "read"), m.h.SpendingInsights)

	// 分类规则
	r.GET("/rules", need("asset.rule", "read"), m.h.ListCategoryRules)
	r.POST("/rules", need("asset.rule", "create"), m.h.CreateCategoryRule)
	r.POST("/rules/dry-run", need("asset.rule", "read"), m.h.DryRunCategoryRules)
	r.GET("/rules/:id", need("asset.rule", "read"), m.h.GetCategoryRule)
	r.PUT("/rules/:id", need("asset.rule", "update"), m.h.UpdateCategoryRule)
	r.DELETE("/rules/:id", need("asset.rule", "delete"), m.h.DeleteCategoryRule)

	// 提醒
	r.GET("/reminders", need("asset.reminder", "read"), m.h.ListReminders)
	r.POST("/reminders/scan", need("asset.reminder", "update"), m.h.ScanReminders)
	r.POST("/reminders/:id/read", need("asset.reminder", "update"), m.h.MarkReminderRead)

	// 保险
	r.GET("/insurance/policies", need("asset.insurance", "read"), m.h.ListInsurancePolicies)
	r.POST("/insurance/policies", need("asset.insurance", "create"), m.h.CreateInsurancePolicy)
	r.GET("/insurance/policies/:id", need("asset.insurance", "read"), m.h.GetInsurancePolicy)
	r.PUT("/insurance/policies/:id", need("asset.insurance", "update"), m.h.UpdateInsurancePolicy)
	r.DELETE("/insurance/policies/:id", need("asset.insurance", "delete"), m.h.DeleteInsurancePolicy)
	r.GET("/insurance/policies/:id/insureds", need("asset.insurance", "read"), m.h.ListInsured)
	r.POST("/insurance/policies/:id/insureds", need("asset.insurance", "update"), m.h.AddInsured)
	r.DELETE("/insurance/policies/:id/insureds/:insured_id", need("asset.insurance", "update"), m.h.RemoveInsured)
	r.POST("/insurance/policies/:id/premiums", need("asset.insurance", "update"), m.h.GeneratePremiums)
	r.GET("/insurance/premiums", need("asset.insurance", "read"), m.h.ListPremiums)
	r.POST("/insurance/premiums/:id/pay", need("asset.insurance", "update"), m.h.PayPremium)

	// 年度报表 / 税务归档
	r.GET("/reports/annual", need("asset.report", "read"), m.h.AnnualReport)
	r.GET("/reports/tax/export", need("asset.report", "read"), m.h.TaxExport)
	r.POST("/reports/archive", need("asset.report", "update"), m.h.ArchiveAnnualReport)
	r.GET("/reports/archives", need("asset.report", "read"), m.h.ListArchives)

	// 报表 / 汇率
	r.GET("/overview", need("asset.report", "read"), m.h.Overview)
	r.GET("/reconciliation", need("asset.report", "read"), m.h.Reconciliation)
	r.GET("/bills/monthly", need("asset.report", "read"), m.h.MonthlyBill)
	r.GET("/bills/yearly", need("asset.report", "read"), m.h.YearlyBill)
	r.GET("/charts/composition", need("asset.report", "read"), m.h.ChartComposition)
	r.GET("/charts/trend", need("asset.report", "read"), m.h.ChartTrend)
	r.GET("/snapshots", need("asset.report", "read"), m.h.ListSnapshots)
	r.POST("/snapshots", need("asset.report", "update"), m.h.GenerateSnapshot)
	r.GET("/fx-rates", need("asset.fx", "read"), m.h.ListFxRates)
	r.GET("/fx-rates/status", need("asset.fx", "read"), m.h.FxRateStatus)
	r.GET("/fx-rates/providers", need("asset.fx", "read"), m.h.FxProviders)
	r.GET("/fx-rates/resolve", need("asset.fx", "read"), m.h.ResolveFxRate)
	r.PUT("/fx-rates", need("asset.fx", "update"), m.h.UpsertFxRate)
	r.PUT("/fx-rates/providers/:name", need("asset.fx", "update"), m.h.UpdateFxProvider)
	r.POST("/fx-rates/sync", need("asset.fx", "update"), m.h.SyncFxRates)

	// 图表偏好
	r.GET("/chart-preferences", need("asset.chart", "read"), m.h.ListChartPreferences)
	r.PUT("/chart-preferences", need("asset.chart", "update"), m.h.UpsertChartPreference)
	r.DELETE("/chart-preferences/:key", need("asset.chart", "update"), m.h.DeleteChartPreference)

	// 退休规划（独立领域包 zzz/retirement，新契约，无旧模拟器）
	rh := m.retireH
	r.GET("/retirement/plans", need("asset.retirement", "read"), rh.ListPlans)
	r.POST("/retirement/plans", need("asset.retirement", "create"), rh.CreatePlan)
	r.GET("/retirement/plans/:id", need("asset.retirement", "read"), rh.GetPlan)
	r.PUT("/retirement/plans/:id", need("asset.retirement", "update"), rh.UpdatePlan)
	r.DELETE("/retirement/plans/:id", need("asset.retirement", "delete"), rh.DeletePlan)
	r.POST("/retirement/plans/:id/derive-baseline", need("asset.retirement", "read"), rh.DeriveBaseline)
	r.POST("/retirement/plans/:id/simulate", need("asset.retirement", "read"), rh.SimulatePlan)
	r.POST("/retirement/plans/:id/compare", need("asset.retirement", "read"), rh.ComparePlans)
	r.GET("/retirement/plans/:id/runs", need("asset.retirement", "read"), rh.ListRuns)
	r.GET("/retirement/plans/:id/runs/:run_id", need("asset.retirement", "read"), rh.GetRun)
	r.GET("/retirement/plans/:id/export.csv", need("asset.retirement", "read"), rh.ExportCSV)
	r.GET("/retirement/plans/:id/export.json", need("asset.retirement", "read"), rh.ExportJSON)
	r.PUT("/retirement/plans/:id/stages", need("asset.retirement", "update"), rh.ReplaceStages)
	r.PUT("/retirement/plans/:id/benefits", need("asset.retirement", "update"), rh.ReplaceBenefits)
	r.PUT("/retirement/plans/:id/events", need("asset.retirement", "update"), rh.ReplaceEvents)
	r.PUT("/retirement/plans/:id/asset-links", need("asset.retirement", "update"), rh.ReplaceAssetLinks)
	r.PUT("/retirement/plans/:id/liabilities", need("asset.retirement", "update"), rh.ReplaceLiabilities)
	r.PUT("/retirement/plans/:id/scenarios", need("asset.retirement", "update"), rh.ReplaceScenarios)

	// 资产宿主的规划/分析子域：目标、统一财富、再平衡、财务健康
	goals.RegisterRoutes(r.Group("/goals"), m.goalsH, m.rbac)
	wealth.RegisterRoutes(r.Group("/wealth"), m.wealthH, m.rbac)
	rebalance.RegisterRoutes(r.Group("/rebalance"), m.rebalanceH, m.rbac)
	financehealth.RegisterRoutes(r.Group("/financehealth"), m.financeH, m.rbac)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
