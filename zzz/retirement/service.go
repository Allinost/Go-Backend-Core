package retirement

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/audit"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

type Service struct {
	repo       *Repository
	wealth     WealthProvider
	spending   SpendingProvider
	insurance  InsuranceProvider
	investment InvestmentProvider
	goals      GoalsProvider
	accounts   AccountValueProvider
	health     HealthRetirementRiskProvider
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) SetProviders(wealth WealthProvider, spending SpendingProvider, insurance InsuranceProvider,
	investment InvestmentProvider, goals GoalsProvider, accounts AccountValueProvider, health HealthRetirementRiskProvider) {
	s.wealth = wealth
	s.spending = spending
	s.insurance = insurance
	s.investment = investment
	s.goals = goals
	s.accounts = accounts
	s.health = health
}

func todayStr() string { return time.Now().Format("2006-01-02") }

func normalizeDate(date string) (string, bool) {
	date = strings.TrimSpace(date)
	if date == "" {
		return "", false
	}
	if t, err := time.ParseInLocation("2006-01-02", date, time.Local); err == nil {
		return t.Format("2006-01-02"), true
	}
	if t, err := time.ParseInLocation("2006-01", date, time.Local); err == nil {
		return t.Format("2006-01-02"), true
	}
	return date, false
}

func normalizeMonth(date string) string {
	d, ok := normalizeDate(date)
	if !ok {
		return strings.TrimSpace(date)
	}
	return d[:7]
}

func parseDate(date string) (time.Time, error) {
	d := strings.TrimSpace(date)
	if t, err := time.ParseInLocation("2006-01-02", d, time.Local); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01", d, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, newErr(ErrInvalidDate, "日期格式应为 YYYY-MM 或 YYYY-MM-DD", d)
}

func applyPlanDefaults(p *Plan) {
	if strings.TrimSpace(p.BaseDate) == "" {
		p.BaseDate = todayStr()
	}
	if p.LifeExpectancyAge == 0 {
		p.LifeExpectancyAge = engine.DefaultLifeExpectancyAge
	}
	if strings.TrimSpace(p.BaseCurrency) == "" {
		p.BaseCurrency = "CNY"
	}
	p.BaseCurrency = strings.ToUpper(strings.TrimSpace(p.BaseCurrency))
	if strings.TrimSpace(p.TargetMode) == "" {
		p.TargetMode = engine.TargetModeFullFI
	}
	p.TargetMode = strings.ToLower(strings.TrimSpace(p.TargetMode))
	if p.SafeWithdrawalRate == 0 {
		p.SafeWithdrawalRate = engine.DefaultSWR
	}
	if p.CashBufferMonths == 0 {
		p.CashBufferMonths = engine.DefaultCashBufferMonths
	}
	if p.BaseInflationRate == 0 {
		p.BaseInflationRate = engine.DefaultInflation
	}
	if strings.TrimSpace(p.HousingMode) == "" {
		p.HousingMode = "rent"
	}
	if strings.TrimSpace(p.ChildPlan) == "" {
		p.ChildPlan = "none"
	}
	if p.MCSuccessThreshold == 0 {
		p.MCSuccessThreshold = engine.DefaultMCSuccessThreshold
	}
	if strings.TrimSpace(p.WithdrawalStrategy) == "" {
		p.WithdrawalStrategy = engine.WithdrawalFixedReal
	}
	if strings.TrimSpace(p.RebalanceStrategy) == "" {
		p.RebalanceStrategy = engine.RebalanceAnnual
	}
	if p.RebalanceThreshold == 0 {
		p.RebalanceThreshold = engine.DefaultRebalanceThreshold
	}
	if strings.TrimSpace(p.Status) == "" {
		p.Status = StatusActive
	}
	p.Status = strings.ToLower(strings.TrimSpace(p.Status))
	if strings.TrimSpace(p.AssumptionVersion) == "" {
		p.AssumptionVersion = engine.AssumptionVersion
	}
	if strings.TrimSpace(p.EngineVersion) == "" {
		p.EngineVersion = engine.EngineVersion
	}
}

func validatePlan(p *Plan) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return newErr(ErrInvalidParams, "方案名称不能为空", "")
	}
	if len([]rune(p.Name)) > 120 {
		return newErr(ErrInvalidParams, "方案名称不能超过 120 字", "")
	}
	baseDate, err := parseDate(p.BaseDate)
	if err != nil {
		return newErr(ErrInvalidDate, "base_date 应为 YYYY-MM 或 YYYY-MM-DD", p.BaseDate)
	}
	if strings.TrimSpace(p.BirthDate) == "" {
		return newErr(ErrInvalidDate, "birth_date 不能为空", "请使用 YYYY-MM 表示出生年月")
	}
	birthDate, err := parseDate(p.BirthDate)
	if err != nil {
		return newErr(ErrInvalidDate, "birth_date 应为 YYYY-MM 或 YYYY-MM-DD", p.BirthDate)
	}
	if !birthDate.Before(baseDate) {
		return newErr(ErrInvalidDate, "birth_date 必须早于 base_date", "")
	}
	p.BaseDate = baseDate.Format("2006-01-02")
	p.BirthDate = birthDate.Format("2006-01-02")
	if p.LifeExpectancyAge < 40 || p.LifeExpectancyAge > 120 {
		return newErr(ErrInvalidRate, "life_expectancy_age 应在 40–120 之间", "")
	}
	if p.BaseCurrency != "CNY" {
		return newErr(ErrInvalidRate, "base_currency 当前仅支持 CNY", p.BaseCurrency)
	}
	switch p.TargetMode {
	case engine.TargetModeCareer, engine.TargetModeSemi, engine.TargetModeFullFI:
	default:
		return newErr(ErrInvalidRate, "target_mode 非法", p.TargetMode)
	}
	if p.SafeWithdrawalRate < 0.001 || p.SafeWithdrawalRate > 0.20 {
		return newErr(ErrInvalidRate, "safe_withdrawal_rate 应在 0.001–0.20 之间（小数）", fmt.Sprintf("%v", p.SafeWithdrawalRate))
	}
	if p.CashBufferMonths < 0 || p.CashBufferMonths > 120 {
		return newErr(ErrInvalidRate, "cash_buffer_months 应在 0–120 之间", "")
	}
	if p.BaseInflationRate < -0.05 || p.BaseInflationRate > 0.20 {
		return newErr(ErrInvalidRate, "base_inflation_rate 应在 -0.05–0.20 之间（小数）", "")
	}
	if p.MCSuccessThreshold < 0.5 || p.MCSuccessThreshold > 1 {
		return newErr(ErrInvalidRate, "mc_success_threshold 应在 0.5–1 之间", "")
	}
	switch p.WithdrawalStrategy {
	case engine.WithdrawalFixedReal, engine.WithdrawalGuardrail:
	default:
		return newErr(ErrInvalidRate, "withdrawal_strategy 非法", p.WithdrawalStrategy)
	}
	switch p.RebalanceStrategy {
	case engine.RebalanceNone, engine.RebalanceAnnual, engine.RebalanceThreshold:
	default:
		return newErr(ErrInvalidRate, "rebalance_strategy 非法", p.RebalanceStrategy)
	}
	if p.RebalanceThreshold < 0.005 || p.RebalanceThreshold > 0.5 {
		return newErr(ErrInvalidRate, "rebalance_threshold 应在 0.005–0.5 之间", "")
	}
	if !validPlanStatuses[p.Status] {
		return newErr(ErrInvalidParams, "status 非法（draft/active/archived）", p.Status)
	}
	if strings.TrimSpace(p.PlannedTransitionDate) != "" {
		d, ok := normalizeDate(p.PlannedTransitionDate)
		if !ok {
			return newErr(ErrInvalidDate, "planned_transition_date 日期格式错误", p.PlannedTransitionDate)
		}
		p.PlannedTransitionDate = d
	}
	if strings.TrimSpace(p.PlannedFullRetirementDate) != "" {
		d, ok := normalizeDate(p.PlannedFullRetirementDate)
		if !ok {
			return newErr(ErrInvalidDate, "planned_full_retirement_date 日期格式错误", p.PlannedFullRetirementDate)
		}
		p.PlannedFullRetirementDate = d
	}
	if p.PlannedTransitionDate != "" && p.PlannedFullRetirementDate != "" && p.PlannedTransitionDate > p.PlannedFullRetirementDate {
		return newErr(ErrInvalidDate, "planned_transition_date 不能晚于 planned_full_retirement_date", "")
	}
	if len([]rune(p.Description)) > 2000 || len([]rune(p.Note)) > 4000 {
		return newErr(ErrInvalidParams, "description/note 过长", "")
	}
	return nil
}

func (s *Service) checkSubject(ctx context.Context, subjectID *int64, scope AccessScope) error {
	if subjectID == nil || *subjectID <= 0 {
		return nil
	}
	ok, err := s.repo.SubjectAccessible(ctx, *subjectID, scope)
	if err != nil {
		return err
	}
	if !ok {
		return newErr(ErrSubjectNotFound, "财务主体不存在或无权限", strconv.FormatInt(*subjectID, 10))
	}
	return nil
}

func (s *Service) requirePlan(ctx context.Context, id int64, scope AccessScope) (*Plan, error) {
	p, err := s.repo.GetPlan(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrPlanNotFound, "退休方案不存在", strconv.FormatInt(id, 10))
		}
		return nil, err
	}
	ok, err := s.repo.PlanAccessible(ctx, p, scope)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, newErr(ErrPlanForbidden, "无权访问该退休方案", "")
	}
	return p, nil
}

func (s *Service) GetPlan(ctx context.Context, id int64, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	return s.loadDetail(ctx, p)
}

func (s *Service) loadDetail(ctx context.Context, p *Plan) (*PlanDetail, error) {
	d := &PlanDetail{Plan: *p}
	var err error
	if d.Stages, err = s.repo.ListStages(ctx, p.ID); err != nil {
		return nil, err
	}
	if d.Benefits, err = s.repo.ListBenefits(ctx, p.ID); err != nil {
		return nil, err
	}
	if d.Events, err = s.repo.ListEvents(ctx, p.ID); err != nil {
		return nil, err
	}
	if d.AssetLinks, err = s.repo.ListAssetLinks(ctx, p.ID); err != nil {
		return nil, err
	}
	if d.Liabilities, err = s.repo.ListLiabilities(ctx, p.ID); err != nil {
		return nil, err
	}
	if d.Scenarios, err = s.repo.ListScenarios(ctx, p.ID); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) ListPlans(ctx context.Context, scope AccessScope, subjectID *int64, status string) ([]Plan, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" && !validPlanStatuses[status] {
		return nil, newErr(ErrInvalidParams, "status 非法（draft/active/archived）", status)
	}
	return s.repo.ListPlans(ctx, scope, subjectID, status)
}

func (s *Service) CreatePlan(ctx context.Context, req *CreatePlanReq, actor string, scope AccessScope) (*PlanDetail, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空", "")
	}
	if err := s.checkSubject(ctx, req.SubjectID, scope); err != nil {
		return nil, err
	}
	p := &Plan{
		SubjectID: req.SubjectID, OwnerUserID: scope.UserID, Name: req.Name, Description: req.Description,
		BaseDate: req.BaseDate, BirthDate: req.BirthDate, LifeExpectancyAge: req.LifeExpectancyAge,
		BaseCurrency: req.BaseCurrency, TargetMode: req.TargetMode,
		PlannedTransitionDate: req.PlannedTransitionDate, PlannedFullRetirementDate: req.PlannedFullRetirementDate,
		HousingMode: req.HousingMode, ChildPlan: req.ChildPlan,
		WithdrawalStrategy: req.WithdrawalStrategy, RebalanceStrategy: req.RebalanceStrategy,
		Status: req.Status, Note: req.Note, CreatedBy: actor, UpdatedBy: actor,
	}
	if req.SafeWithdrawalRate != nil {
		p.SafeWithdrawalRate = *req.SafeWithdrawalRate
	}
	if req.CashBufferMonths != nil {
		p.CashBufferMonths = *req.CashBufferMonths
	}
	if req.BaseInflationRate != nil {
		p.BaseInflationRate = *req.BaseInflationRate
	}
	if req.MCSuccessThreshold != nil {
		p.MCSuccessThreshold = *req.MCSuccessThreshold
	}
	if req.RebalanceThreshold != nil {
		p.RebalanceThreshold = *req.RebalanceThreshold
	}
	if req.ExpenseIncludesInsurance != nil {
		p.ExpenseIncludesInsurance = *req.ExpenseIncludesInsurance
	}
	applyPlanDefaults(p)
	if err := validatePlan(p); err != nil {
		return nil, err
	}
	// 预校验子资源
	if err := s.validateSubresources(ctx, p, req.Stages, req.Benefits, req.Events, req.AssetLinks, req.Liabilities, req.Scenarios, 0); err != nil {
		return nil, err
	}
	created, err := s.repo.CreatePlan(ctx, p)
	if err != nil {
		return nil, err
	}
	if len(req.Stages) > 0 {
		if err := s.repo.ReplaceStages(ctx, created.ID, req.Stages); err != nil {
			return nil, err
		}
	}
	if len(req.Benefits) > 0 {
		if err := s.repo.ReplaceBenefits(ctx, created.ID, req.Benefits); err != nil {
			return nil, err
		}
	}
	if len(req.Events) > 0 {
		if err := s.repo.ReplaceEvents(ctx, created.ID, req.Events); err != nil {
			return nil, err
		}
	}
	if len(req.AssetLinks) > 0 {
		if err := s.repo.ReplaceAssetLinks(ctx, created.ID, req.AssetLinks); err != nil {
			return nil, err
		}
	}
	if len(req.Liabilities) > 0 {
		if err := s.repo.ReplaceLiabilities(ctx, created.ID, req.Liabilities); err != nil {
			return nil, err
		}
	}
	scenarios := req.Scenarios
	if len(scenarios) == 0 {
		scenarios = engine.DefaultScenarios(p.BaseInflationRate)
	}
	if err := s.repo.ReplaceScenarios(ctx, created.ID, scenarios); err != nil {
		return nil, err
	}
	_ = audit.RecordCreate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_plan", fmt.Sprintf("id=%d name=%s", created.ID, created.Name))
	return s.GetPlan(ctx, created.ID, scope)
}

func (s *Service) UpdatePlan(ctx context.Context, id int64, req *UpdatePlanReq, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		if err := s.checkSubject(ctx, req.SubjectID, scope); err != nil {
			return nil, err
		}
		p.SubjectID = req.SubjectID
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Description != nil {
		p.Description = *req.Description
	}
	if req.BaseDate != nil {
		p.BaseDate = *req.BaseDate
	}
	if req.BirthDate != nil {
		p.BirthDate = *req.BirthDate
	}
	if req.LifeExpectancyAge != nil {
		p.LifeExpectancyAge = *req.LifeExpectancyAge
	}
	if req.BaseCurrency != nil {
		p.BaseCurrency = *req.BaseCurrency
	}
	if req.TargetMode != nil {
		p.TargetMode = *req.TargetMode
	}
	if req.PlannedTransitionDate != nil {
		p.PlannedTransitionDate = *req.PlannedTransitionDate
	}
	if req.PlannedFullRetirementDate != nil {
		p.PlannedFullRetirementDate = *req.PlannedFullRetirementDate
	}
	if req.SafeWithdrawalRate != nil {
		p.SafeWithdrawalRate = *req.SafeWithdrawalRate
	}
	if req.CashBufferMonths != nil {
		p.CashBufferMonths = *req.CashBufferMonths
	}
	if req.BaseInflationRate != nil {
		p.BaseInflationRate = *req.BaseInflationRate
	}
	if req.HousingMode != nil {
		p.HousingMode = *req.HousingMode
	}
	if req.ChildPlan != nil {
		p.ChildPlan = *req.ChildPlan
	}
	if req.ExpenseIncludesInsurance != nil {
		p.ExpenseIncludesInsurance = *req.ExpenseIncludesInsurance
	}
	if req.MCSuccessThreshold != nil {
		p.MCSuccessThreshold = *req.MCSuccessThreshold
	}
	if req.WithdrawalStrategy != nil {
		p.WithdrawalStrategy = *req.WithdrawalStrategy
	}
	if req.RebalanceStrategy != nil {
		p.RebalanceStrategy = *req.RebalanceStrategy
	}
	if req.RebalanceThreshold != nil {
		p.RebalanceThreshold = *req.RebalanceThreshold
	}
	if req.Status != nil {
		p.Status = *req.Status
	}
	if req.Note != nil {
		p.Note = *req.Note
	}
	p.UpdatedBy = actor
	applyPlanDefaults(p)
	if err := validatePlan(p); err != nil {
		return nil, err
	}
	if err := s.repo.UpdatePlan(ctx, p); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrPlanNotFound, "退休方案不存在", "")
		}
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_plan", fmt.Sprintf("id=%d", id))
	return s.GetPlan(ctx, id, scope)
}

func (s *Service) DeletePlan(ctx context.Context, id int64, actor string, scope AccessScope) error {
	if _, err := s.requirePlan(ctx, id, scope); err != nil {
		return err
	}
	if err := s.repo.SoftDeletePlan(ctx, id, actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return newErr(ErrPlanNotFound, "退休方案不存在", "")
		}
		return err
	}
	_ = audit.RecordDelete(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_plan", fmt.Sprintf("id=%d", id))
	return nil
}

func (s *Service) ReplaceStages(ctx context.Context, planID int64, items []engine.Stage, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, newErr(ErrInvalidParams, "stages 不能为空", "至少保留一个阶段")
	}
	if err := s.validateSubresources(ctx, p, items, nil, nil, nil, nil, nil, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceStages(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_stages", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

func (s *Service) ReplaceBenefits(ctx context.Context, planID int64, items []engine.Benefit, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.validateSubresources(ctx, p, nil, items, nil, nil, nil, nil, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceBenefits(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_benefits", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

func (s *Service) ReplaceEvents(ctx context.Context, planID int64, items []engine.CashflowEvent, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.validateSubresources(ctx, p, nil, nil, items, nil, nil, nil, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceEvents(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_events", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

func (s *Service) ReplaceAssetLinks(ctx context.Context, planID int64, items []engine.AssetLink, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.validateSubresources(ctx, p, nil, nil, nil, items, nil, nil, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceAssetLinks(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_asset_links", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

func (s *Service) ReplaceLiabilities(ctx context.Context, planID int64, items []engine.Liability, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.validateSubresources(ctx, p, nil, nil, nil, nil, items, nil, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceLiabilities(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_liabilities", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

func (s *Service) ReplaceScenarios(ctx context.Context, planID int64, items []engine.Scenario, actor string, scope AccessScope) (*PlanDetail, error) {
	p, err := s.requirePlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.validateSubresources(ctx, p, nil, nil, nil, nil, nil, items, planID); err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceScenarios(ctx, planID, items); err != nil {
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "retirement_scenarios", fmt.Sprintf("plan_id=%d", planID))
	return s.GetPlan(ctx, planID, scope)
}

// validateSubresources 复用 engine 归一化校验，同时校验资产关联份额和账户引用。
func (s *Service) validateSubresources(ctx context.Context, p *Plan, stages []engine.Stage, benefits []engine.Benefit,
	events []engine.CashflowEvent, links []engine.AssetLink, liabilities []engine.Liability,
	scenarios []engine.Scenario, planID int64) error {
	detail, err := s.loadDetail(ctx, p)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if detail == nil {
		detail = &PlanDetail{Plan: *p}
	}
	val := *detail
	if stages != nil {
		val.Stages = stages
	}
	if benefits != nil {
		val.Benefits = benefits
	}
	if events != nil {
		val.Events = events
	}
	if links != nil {
		val.AssetLinks = links
	}
	if liabilities != nil {
		val.Liabilities = liabilities
	}
	if scenarios != nil {
		val.Scenarios = scenarios
	}
	if err := s.validateLinks(ctx, planID, val.AssetLinks); err != nil {
		return err
	}
	if err := validateScenariosUnique(val.Scenarios); err != nil {
		return err
	}
	// 构造临时输入调用 engine 归一化（阶段为空时仅校验子资源本身）
	in := SimulationInputForPlan(&val.Plan, val.Stages, val.Benefits, val.Events, val.Scenarios)
	if len(in.Stages) == 0 {
		in.Stages = []engine.Stage{{
			StageType: engine.StageCurrentJob, Name: "占位", StartDate: normalizeMonth(p.BaseDate),
			WorkRequired: true, ExpenseGrowthMode: "inflation",
		}}
	}
	if _, err := engine.NormalizeInput(in); err != nil {
		return err
	}
	return nil
}

func (s *Service) validateLinks(ctx context.Context, planID int64, links []engine.AssetLink) error {
	type key struct{ kind, id string }
	perAccount := map[key]float64{}
	seen := map[string]bool{}
	for i := range links {
		l := &links[i]
		l.AccountKind = strings.ToLower(strings.TrimSpace(l.AccountKind))
		if l.AccountKind == "" {
			l.AccountKind = "manual"
		}
		if !validAccountKinds[l.AccountKind] {
			return newErr(ErrInvalidAccount, "账户类型非法（asset/ia/manual）", l.AccountKind)
		}
		l.AccountID = strings.TrimSpace(l.AccountID)
		if l.AccountID == "" {
			return newErr(ErrInvalidAccount, "account_id 不能为空", "")
		}
		if l.SharePercent == 0 {
			l.SharePercent = 1
		}
		if l.SharePercent < 0 || l.SharePercent > 1 {
			return newErr(ErrInvalidRate, "share_percent 应在 (0,1] 小数范围", l.AccountID)
		}
		l.LiquidityClass = strings.ToLower(strings.TrimSpace(l.LiquidityClass))
		if l.LiquidityClass == "" {
			l.LiquidityClass = "liquid"
		}
		if !validLiquidity[l.LiquidityClass] {
			return newErr(ErrInvalidRate, "liquidity_class 非法", l.LiquidityClass)
		}
		l.AssetClass = strings.ToLower(strings.TrimSpace(l.AssetClass))
		if l.AssetClass == "" {
			l.AssetClass = engine.AssetCash
		}
		if !validAssetClasses[l.AssetClass] {
			return newErr(ErrInvalidRate, "asset_class 非法", l.AssetClass)
		}
		l.Currency = strings.ToUpper(strings.TrimSpace(l.Currency))
		if l.Currency == "" {
			l.Currency = "CNY"
		}
		if l.AccountKind == "manual" && l.OverrideValue == nil {
			return newErr(ErrInvalidAmount, "manual 账户必须提供 override_value", l.AccountID)
		}
		if l.OverrideValue != nil && *l.OverrideValue < 0 {
			return newErr(ErrInvalidAmount, "override_value 不能为负数", l.AccountID)
		}
		dupKey := l.AccountKind + "|" + l.AccountID + "|" + l.AssetClass
		if seen[dupKey] {
			return newErr(ErrDuplicateShare, "同一方案同一账户同一资产类别只能配置一次", l.AccountID)
		}
		seen[dupKey] = true
		perAccount[key{l.AccountKind, l.AccountID}] += l.SharePercent
	}
	for k, share := range perAccount {
		if share > 1+1e-6 {
			return newErr(ErrShareExceeded, "同一账户在退休方案内份额合计超过 100%", k.id)
		}
		if k.kind == "manual" {
			continue
		}
		usage, err := s.repo.AccountShareUsage(ctx, planID, k.kind, k.id)
		if err != nil {
			return err
		}
		if usage+share > 1+1e-6 {
			return newErr(ErrShareExceeded, "账户份额已被 Goals 或其他退休方案占用，合计不能超过 100%", fmt.Sprintf("%s %s usage=%.2f%% + %.2f%%", k.kind, k.id, usage*100, share*100))
		}
	}
	return nil
}

func validateScenariosUnique(items []engine.Scenario) error {
	seen := map[string]bool{}
	for _, sc := range items {
		code := strings.ToLower(strings.TrimSpace(sc.Code))
		if code == "" {
			return newErr(ErrInvalidParams, "scenario code 不能为空", "")
		}
		if seen[code] {
			return newErr(ErrInvalidParams, "scenario code 重复", code)
		}
		seen[code] = true
	}
	return nil
}

// SimulationInputForPlan 从方案配置生成纯引擎输入骨架（未注入外部数据源）。
func SimulationInputForPlan(p *Plan, stages []engine.Stage, benefits []engine.Benefit,
	events []engine.CashflowEvent, scenarios []engine.Scenario) engine.SimulationInput {
	return engine.SimulationInput{
		BaseDate: p.BaseDate, BirthDate: p.BirthDate, LifeExpectancyAge: p.LifeExpectancyAge,
		BaseCurrency: p.BaseCurrency, TargetMode: p.TargetMode,
		PlannedTransitionDate: p.PlannedTransitionDate, PlannedFullRetirementDate: p.PlannedFullRetirementDate,
		SafeWithdrawalRate: p.SafeWithdrawalRate, CashBufferMonths: p.CashBufferMonths,
		BaseInflationRate: p.BaseInflationRate, HousingMode: p.HousingMode, ChildPlan: p.ChildPlan,
		ExpenseIncludesInsurance: p.ExpenseIncludesInsurance, MCSuccessThreshold: p.MCSuccessThreshold,
		WithdrawalStrategy: p.WithdrawalStrategy, RebalanceStrategy: p.RebalanceStrategy,
		RebalanceThreshold: p.RebalanceThreshold, Stages: stages, Benefits: benefits, Events: events,
		Scenarios: scenarios,
	}
}

// BuildSimulationInput 汇总方案配置 + 跨模块数据源（带来源/质量/缺口）。
func (s *Service) BuildSimulationInput(ctx context.Context, detail *PlanDetail, scope AccessScope) (engine.SimulationInput, []string, error) {
	p := &detail.Plan
	in := SimulationInputForPlan(p, detail.Stages, detail.Benefits, detail.Events, detail.Scenarios)
	if in.Scenarios == nil || len(in.Scenarios) == 0 {
		in.Scenarios = engine.DefaultScenarios(p.BaseInflationRate)
	}
	var warnings []string
	var sources []engine.DataSourceStatus
	var gaps []engine.DataGap
	subjectID := p.SubjectID

	// 1) 资产桶：优先按 asset_link + AccountValueProvider；没有 link 时降级使用 Wealth 快照并明确告警。
	var buckets []engine.AssetBucket
	if len(detail.AssetLinks) > 0 {
		if s.accounts != nil {
			resolved, rGaps, rWarnings, err := s.accounts.ResolveAccounts(ctx, detail.AssetLinks, subjectID, scope)
			if err != nil {
				return in, nil, err
			}
			gaps = append(gaps, rGaps...)
			warnings = append(warnings, rWarnings...)
			resByKey := map[string]ResolvedAccount{}
			for _, a := range resolved {
				resByKey[a.AccountKind+"|"+a.AccountID] = a
			}
			for _, l := range detail.AssetLinks {
				var value engine.Money
				assetClass := l.AssetClass
				liquidity := l.LiquidityClass
				if l.OverrideValue != nil {
					value = *l.OverrideValue
					if l.Currency != "" && l.Currency != "CNY" {
						warnings = append(warnings, fmt.Sprintf("手动覆盖值（账户 %s）按基准币 CNY 处理，原币 %s 未做二次折算", l.AccountID, l.Currency))
					}
				} else if a, ok := resByKey[l.AccountKind+"|"+l.AccountID]; ok {
					if !a.Exists {
						gaps = append(gaps, engine.DataGap{Code: "linked_account_missing", Severity: engine.SeverityCritical, Message: fmt.Sprintf("退休方案引用账户不存在：%s %s", l.AccountKind, l.AccountID)})
						continue
					}
					if a.MissingFX {
						gaps = append(gaps, engine.DataGap{Code: "missing_fx", Severity: engine.SeverityCritical, Message: fmt.Sprintf("账户 %s 缺少汇率，无法折算 CNY", a.Name)})
					}
					value = a.ValueCNY
					if assetClass == "" {
						assetClass = a.AssetClass
					}
					if liquidity == "" {
						liquidity = a.LiquidityClass
					}
					if a.Note != "" {
						warnings = append(warnings, a.Note)
					}
				} else {
					gaps = append(gaps, engine.DataGap{Code: "account_resolver_missing", Severity: engine.SeverityCritical, Message: fmt.Sprintf("无法解析关联账户 %s %s", l.AccountKind, l.AccountID)})
					continue
				}
				amount := value.MulRate(l.SharePercent)
				liquid := l.IncludeInRetirementPrincipal && liquidity != "fixed" && liquidity != "locked" && liquidity != "liability" && assetClass != engine.AssetRealEstate
				if l.IncludeInRetirementPrincipal && assetClass == engine.AssetRealEstate {
					warnings = append(warnings, fmt.Sprintf("房产类资产 %s 按锁定资产处理，不计入流动 FI 本金", l.AccountID))
				}
				buckets = append(buckets, engine.AssetBucket{
					AssetClass: assetClass, LiquidityClass: liquidity, Amount: amount, Liquid: liquid,
				})
			}
			sources = append(sources, engine.DataSourceStatus{
				Source: "asset_links", AsOf: todayStr(), DataQuality: qualityForGaps(gaps), ItemCount: len(detail.AssetLinks),
				Warnings: append([]string(nil), warnings...), Details: map[string]string{"method": "account_provider_resolved_links"},
			})
		} else {
			// 无账户解析器时只允许 manual 覆盖
			for _, l := range detail.AssetLinks {
				if l.OverrideValue == nil {
					gaps = append(gaps, engine.DataGap{Code: "account_provider_unavailable", Severity: engine.SeverityCritical, Message: fmt.Sprintf("账户估值器不可用，无法解析 %s %s", l.AccountKind, l.AccountID)})
					continue
				}
				amount := l.OverrideValue.MulRate(l.SharePercent)
				liquid := l.IncludeInRetirementPrincipal && l.LiquidityClass != "fixed" && l.LiquidityClass != "locked" && l.AssetClass != engine.AssetRealEstate
				buckets = append(buckets, engine.AssetBucket{AssetClass: l.AssetClass, LiquidityClass: l.LiquidityClass, Amount: amount, Liquid: liquid})
			}
		}
	} else if s.wealth != nil {
		ws, err := s.wealth.WealthSnapshot(ctx, subjectID, scope)
		if err != nil {
			return in, nil, err
		}
		if ws != nil {
			sources = append(sources, engine.DataSourceStatus{
				Source: "wealth", AsOf: ws.AsOf, DataQuality: ws.DataQuality, ItemCount: len(ws.Accounts),
				Warnings: ws.Warnings, Details: map[string]string{"method": ws.Method, "total_net_worth": ws.TotalNetWorth.String(), "liquid_assets": ws.LiquidAssets.String()},
			})
			warnings = append(warnings, ws.Warnings...)
			if ws.DataQuality == engine.DataQualityMissing || len(ws.MissingFX) > 0 {
				gaps = append(gaps, engine.DataGap{Code: "missing_fx", Severity: engine.SeverityCritical, Message: "财富数据存在缺失汇率：" + strings.Join(ws.MissingFX, ",")})
			} else if ws.DataQuality == engine.DataQualityPartial {
				gaps = append(gaps, engine.DataGap{Code: "wealth_partial", Severity: engine.SeverityWarning, Message: "财富数据质量为 partial"})
			}
			if ws.LiquidAssets > 0 {
				buckets = append(buckets, engine.AssetBucket{AssetClass: engine.AssetCash, LiquidityClass: "liquid", Amount: ws.LiquidAssets, Liquid: true})
				warnings = append(warnings, "未配置资产关联（asset_links），已使用财富总览的流动/可动用资产汇总作为现金桶（来源 wealth，可在方案中配置具体账户份额覆盖）")
			} else {
				warnings = append(warnings, "方案未配置资产关联且财富快照流动本金为 0，请配置资产关联或补充数据")
			}
			if ws.LockedAssets > 0 && len(buckets) > 0 {
				// 锁定资产不参与流动本金，仅以 1 个锁定 cash 桶跟踪展示？保持明确告知用户未纳入自动桶
				warnings = append(warnings, fmt.Sprintf("财富快照锁定资产 %s 未自动纳入资产桶，请通过 asset_links 明确纳入并标注为锁定/非流动", ws.LockedAssets.String()))
			}
		}
	} else {
		warnings = append(warnings, "方案未配置资产关联且财富数据源不可用，模拟仅包含收入/支出/福利现金流")
		gaps = append(gaps, engine.DataGap{Code: "no_asset_source", Severity: engine.SeverityWarning, Message: "未配置资产关联且财富数据源不可用"})
	}

	// 2) 保险：注入保费事件（避免月支出已包含保费时重复计算）
	if s.insurance != nil {
		ins, err := s.insurance.InsuranceSnapshot(ctx, subjectID, scope)
		if err != nil {
			warnings = append(warnings, "读取保险数据失败："+err.Error())
			gaps = append(gaps, engine.DataGap{Code: "insurance_unavailable", Severity: engine.SeverityWarning, Message: "保险数据源读取失败，未纳入保费现金流"})
		} else if ins != nil {
			src := engine.DataSourceStatus{
				Source: "insurance", AsOf: ins.AsOf, DataQuality: ins.DataQuality, ItemCount: ins.PolicyCount,
				Warnings: ins.Warnings, Details: map[string]string{"annual_premiums": ins.AnnualPremiums.String()},
			}
			if p.ExpenseIncludesInsurance {
				src.Warnings = append(src.Warnings, "expense_includes_insurance=true：保险保费已包含在阶段月支出中，跳过自动注入，避免重复计算")
				warnings = append(warnings, src.Warnings...)
			} else {
				injected := insuranceToEvents(ins, p.BaseDate)
				in.Events = append(in.Events, injected...)
				if len(injected) == 0 && ins.AnnualPremiums > 0 {
					warnings = append(warnings, "保险数据存在年缴保费但缺少缴费日期，未能注入现金流，请在方案事件中手工补充")
					gaps = append(gaps, engine.DataGap{Code: "insurance_premium_missing_date", Severity: engine.SeverityWarning, Message: "保险保费缺少缴费日期"})
				}
				src.Details["injected_events"] = strconv.Itoa(len(injected))
				warnings = append(warnings, ins.Warnings...)
			}
			sources = append(sources, src)
		}
	}

	// 3) 投资：资产配置权重/集中度/缺行情警告
	allocSet := false
	if s.investment != nil {
		inv, err := s.investment.InvestmentSnapshot(ctx, subjectID, scope)
		if err != nil {
			warnings = append(warnings, "读取投资分析数据失败："+err.Error())
		} else if inv != nil {
			sources = append(sources, engine.DataSourceStatus{
				Source: "ia", AsOf: inv.AsOf, DataQuality: inv.DataQuality, ItemCount: len(inv.Allocation),
				Warnings: inv.Warnings, Details: map[string]string{"concentration": fmt.Sprintf("%.2f", inv.Concentration), "missing_quotes": strconv.Itoa(inv.MissingQuotes)},
			})
			warnings = append(warnings, inv.Warnings...)
			if inv.MissingQuotes > 0 {
				gaps = append(gaps, engine.DataGap{Code: "missing_quotes", Severity: engine.SeverityCritical, Message: fmt.Sprintf("投资持仓有 %d 项缺行情，资产分值不可靠", inv.MissingQuotes)})
			}
			if inv.Concentration > 0.5 {
				gaps = append(gaps, engine.DataGap{Code: "concentration", Severity: engine.SeverityWarning, Message: fmt.Sprintf("投资集中度较高（top1=%.1f%%）", inv.Concentration*100)})
			}
			if len(inv.Allocation) > 0 {
				allocSet = true
				applyTargetWeights(buckets, inv.Allocation)
			}
		}
	}
	if !allocSet {
		// 初始权重回退：由 engine 按初始桶金额分布计算
	}

	// 4) Goals：展示与独立资金警告
	if s.goals != nil {
		gs, err := s.goals.GoalsSnapshot(ctx, subjectID, scope)
		if err != nil {
			warnings = append(warnings, "读取 Goals 数据失败："+err.Error())
		} else if gs != nil {
			sources = append(sources, engine.DataSourceStatus{
				Source: "goals", AsOf: gs.AsOf, DataQuality: engine.DataQualityGood, ItemCount: len(gs.Goals),
				Warnings: gs.Warnings,
			})
			warnings = append(warnings, gs.Warnings...)
			for _, ev := range in.Events {
				if ev.FundingSource == engine.FundingSeparateGoal && ev.LinkedGoalID != nil {
					found := false
					for _, g := range gs.Goals {
						if g.ID == *ev.LinkedGoalID {
							found = true
							break
						}
					}
					if !found {
						warnings = append(warnings, fmt.Sprintf("事件「%s」链接的 Goal #%d 不存在或已删除", ev.Name, *ev.LinkedGoalID))
					}
				}
			}
		}
	}

	// 5) 可选健康风险提供器（不自动诊断或修改寿命）
	if s.health != nil {
		hp, err := s.health.RetirementHealthRisk(ctx, subjectID, scope)
		if err != nil {
			warnings = append(warnings, "读取健康管理数据失败："+err.Error())
		} else if hp != nil {
			sources = append(sources, engine.DataSourceStatus{
				Source: "health_management", AsOf: hp.AsOf, DataQuality: hp.DataQuality, ItemCount: 1,
				Warnings: hp.Warnings, Details: map[string]string{
					"medical_expense_monthly": hp.MedicalExpenseMonthly.String(),
					"long_term_care_monthly":  hp.LongTermCareMonthly.String(),
				},
			})
			warnings = append(warnings, hp.Warnings...)
			if hp.MedicalExpenseMonthly > 0 || hp.LongTermCareMonthly > 0 {
				warnings = append(warnings, fmt.Sprintf("健康风险提供器建议医疗/照护月度预算 %s/%s（健康寿命情景 %d 年），不会自动改写阶段支出；请在方案事件中确认后采用",
					hp.MedicalExpenseMonthly.String(), hp.LongTermCareMonthly.String(), hp.HealthSpanYears))
			}
		}
	}

	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].Liquid != buckets[j].Liquid {
			return buckets[i].Liquid
		}
		if buckets[i].AssetClass == buckets[j].AssetClass {
			return buckets[i].LiquidityClass < buckets[j].LiquidityClass
		}
		return buckets[i].AssetClass < buckets[j].AssetClass
	})
	in.AssetBuckets = buckets
	in.DataSources = sources
	in.DataGaps = gaps
	// 简化收益模型标记：若场景均未显式覆盖 return_assumptions，则默认收益视为简化模型
	simplified := true
	for _, sc := range in.Scenarios {
		if len(sc.ReturnAssumptions) > 0 {
			simplified = false
			break
		}
	}
	in.SimplifiedReturnModel = simplified
	if simplified {
		warnings = append(warnings, "未配置按资产类别的收益假设，使用默认/简化收益模型")
	}
	return in, dedupeStrings(warnings), nil
}

func applyTargetWeights(buckets []engine.AssetBucket, alloc map[string]float64) {
	// 将投资分析资产配置比例映射到资产类别；仅在流动桶上设置目标权重
	total := 0.0
	normalized := map[string]float64{}
	for k, v := range alloc {
		if v <= 0 {
			continue
		}
		if !validAssetClasses[strings.ToLower(k)] {
			continue
		}
		normalized[strings.ToLower(k)] = v
		total += v
	}
	if total <= 0 {
		return
	}
	// 为每个流动桶按类别累计目标权重；同类别多个桶均分
	perClassCount := map[string]int{}
	for _, b := range buckets {
		if b.Liquid {
			perClassCount[b.AssetClass]++
		}
	}
	for i := range buckets {
		if !buckets[i].Liquid {
			continue
		}
		w := normalized[buckets[i].AssetClass] / total
		if c := perClassCount[buckets[i].AssetClass]; c > 0 {
			buckets[i].TargetWeight = w / float64(c)
		}
	}
}

func qualityForGaps(gaps []engine.DataGap) string {
	for _, g := range gaps {
		if g.Severity == engine.SeverityCritical {
			return engine.DataQualityMissing
		}
	}
	for _, g := range gaps {
		if g.Severity == engine.SeverityWarning {
			return engine.DataQualityPartial
		}
	}
	return engine.DataQualityGood
}

func insuranceToEvents(ins *InsuranceSnapshot, baseDate string) []engine.CashflowEvent {
	out := make([]engine.CashflowEvent, 0)
	for _, pr := range ins.Premiums {
		if pr.Amount <= 0 {
			continue
		}
		start := normalizeMonth(pr.StartDate)
		if start == "" {
			start = normalizeMonth(baseDate)
		}
		end := normalizeMonth(pr.EndDate)
		ev := engine.CashflowEvent{
			EventType: "insurance_premium", Name: pr.PolicyName + " 保费", Direction: engine.DirectionExpense,
			FundingSource: engine.FundingCashflow, Essential: true, GrowthRate: 0,
			Amount: pr.Amount,
		}
		switch strings.ToLower(pr.Frequency) {
		case "monthly":
			ev.Frequency = engine.FreqMonthly
			ev.StartDate, ev.EndDate = start, end
			out = append(out, ev)
		case "yearly", "annual":
			ev.Frequency = engine.FreqYearly
			ev.StartDate, ev.EndDate = start, end
			out = append(out, ev)
		case "once":
			ev.Frequency = engine.FreqOnce
			ev.StartDate = start
			out = append(out, ev)
		case "quarterly":
			// 四季度拆分为 4 个周年事件，避免 annual 只扣一次
			for q := 0; q < 4; q++ {
				cp := ev
				cp.Frequency = engine.FreqYearly
				cp.Name = fmt.Sprintf("%s 保费(季度%d)", pr.PolicyName, q+1)
				cp.StartDate = shiftMonth(start, q*3)
				if end != "" {
					cp.EndDate = end
				} else {
					cp.EndDate = ""
				}
				out = append(out, cp)
			}
		default:
			ev.Frequency = engine.FreqYearly
			ev.StartDate, ev.EndDate = start, end
			out = append(out, ev)
		}
	}
	return out
}

func shiftMonth(ym string, months int) string {
	if ym == "" {
		return ""
	}
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return t.AddDate(0, months, 0).Format("2006-01")
}

func dedupeStrings(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, s := range items {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func (s *Service) buildMonteCarloConfig(in engine.SimulationInput, req *SimulateMonteCarloReq) engine.MonteCarloConfig {
	cfg := engine.DefaultMonteCarloConfig()
	cfg.SuccessThreshold = in.MCSuccessThreshold
	if req == nil {
		return cfg
	}
	if req.Enabled != nil {
		cfg.Enabled = *req.Enabled
	}
	if req.Paths > 0 {
		cfg.Paths = req.Paths
	}
	if req.Seed != 0 {
		cfg.Seed = req.Seed
	}
	if req.SuccessThreshold != nil {
		cfg.SuccessThreshold = *req.SuccessThreshold
	}
	return cfg
}

func boolOrDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// Simulate 计算方案（默认只读计算；save 为 true 时由 handler 校验写权限并落库 run）。
func (s *Service) Simulate(ctx context.Context, planID int64, req *SimulateReq, actor string, scope AccessScope) (*engine.SimulationResult, *RunView, error) {
	if req == nil {
		req = &SimulateReq{}
	}
	detail, err := s.GetPlan(ctx, planID, scope)
	if err != nil {
		return nil, nil, err
	}
	in, warnings, err := s.BuildSimulationInput(ctx, detail, scope)
	if err != nil {
		return nil, nil, err
	}
	mcCfg := s.buildMonteCarloConfig(in, req.MonteCarlo)
	in.MonteCarlo = mcCfg
	includeMC := boolOrDefault(req.IncludeMonteCarlo, true) && mcCfg.Enabled
	opts := engine.Options{
		IncludeCurve:    boolOrDefault(req.IncludeCurve, true),
		IncludeMC:       includeMC,
		MCConfig:        &mcCfg,
		SkipSensitivity: !boolOrDefault(req.IncludeSensitivity, true),
	}
	res, err := engine.SimulatePlan(ctx, in, opts)
	if err != nil {
		return nil, nil, err
	}
	if err := applyCurveOptions(res, req.CurveOptions); err != nil {
		return nil, nil, err
	}
	if len(warnings) > 0 {
		res.Warnings = dedupeStrings(append(res.Warnings, warnings...))
	}
	var saved *RunView
	if req.SaveRun {
		run, err := s.saveRun(ctx, detail, in, res, actor)
		if err != nil {
			return nil, nil, err
		}
		saved = run
	}
	return res, saved, nil
}

func (s *Service) Compare(ctx context.Context, planID int64, req *CompareReq, scope AccessScope) (*engine.SimulationResult, error) {
	if req == nil {
		req = &CompareReq{}
	}
	detail, err := s.GetPlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	in, warnings, err := s.BuildSimulationInput(ctx, detail, scope)
	if err != nil {
		return nil, err
	}
	mcCfg := s.buildMonteCarloConfig(in, req.MonteCarlo)
	in.MonteCarlo = mcCfg
	includeMC := boolOrDefault(req.IncludeMonteCarlo, true) && mcCfg.Enabled
	opts := engine.Options{
		IncludeCurve:    boolOrDefault(req.IncludeCurve, false),
		IncludeMC:       includeMC,
		MCConfig:        &mcCfg,
		SkipSensitivity: true,
	}
	res, err := engine.SimulatePlan(ctx, in, opts)
	if err != nil {
		return nil, err
	}
	if len(warnings) > 0 {
		res.Warnings = dedupeStrings(append(res.Warnings, warnings...))
	}
	if len(req.ScenarioCodes) > 0 {
		want := map[string]bool{}
		for _, c := range req.ScenarioCodes {
			want[strings.ToLower(strings.TrimSpace(c))] = true
		}
		filtered := make([]engine.ScenarioResult, 0, len(res.ScenarioComparison))
		for _, sc := range res.ScenarioComparison {
			if want[sc.ScenarioCode] {
				filtered = append(filtered, sc)
			}
		}
		res.ScenarioComparison = filtered
	}
	if err := applyCurveOptions(res, req.CurveOptions); err != nil {
		return nil, err
	}
	return res, nil
}

// applyCurveOptions 对基础月曲线与各情景月曲线执行采样/分页；未传选项时保持原样以兼容旧调用。
func applyCurveOptions(res *engine.SimulationResult, opts CurveOptions) error {
	if res == nil {
		return nil
	}
	sampling := strings.ToLower(strings.TrimSpace(opts.CurveSampling))
	if sampling == "" {
		sampling = "monthly"
	}
	if sampling != "monthly" && sampling != "yearly" {
		return newErr(ErrInvalidParams, "curve_sampling 仅支持 monthly 或 yearly", opts.CurveSampling)
	}
	if opts.CurvePage < 0 || opts.CurvePageSize < 0 {
		return newErr(ErrInvalidParams, "curve_page/curve_page_size 不能为负数", "")
	}
	if opts.CurvePageSize > 1200 {
		return newErr(ErrInvalidParams, "curve_page_size 不能超过 1200", strconv.Itoa(opts.CurvePageSize))
	}
	paginating := opts.CurvePage > 0 || opts.CurvePageSize > 0
	requested := sampling != "monthly" || paginating
	if !requested {
		return nil
	}
	page := opts.CurvePage
	if page == 0 {
		page = 1
	}
	pageSize := opts.CurvePageSize
	if paginating && pageSize == 0 {
		pageSize = 240
	}
	transform := func(curve []engine.MonthPoint) ([]engine.MonthPoint, engine.CurveMeta) {
		meta := engine.CurveMeta{Sampling: sampling, OriginalMonths: len(curve), Page: page, PageSize: pageSize}
		if len(curve) == 0 {
			meta.Page = 1
			return curve, meta
		}
		sampled := curve
		if sampling == "yearly" {
			filtered := make([]engine.MonthPoint, 0, len(curve)/12+2)
			for i, p := range curve {
				if i%12 == 0 || i == len(curve)-1 {
					filtered = append(filtered, p)
				}
			}
			sampled = filtered
		}
		meta.SampledMonths = len(sampled)
		if !paginating {
			meta.Page = 1
			meta.PageSize = len(sampled)
			meta.ReturnedMonths = len(sampled)
			return sampled, meta
		}
		start := (page - 1) * pageSize
		if start >= len(sampled) {
			meta.ReturnedMonths = 0
			meta.HasMore = false
			return []engine.MonthPoint{}, meta
		}
		end := start + pageSize
		if end > len(sampled) {
			end = len(sampled)
		}
		out := sampled[start:end]
		meta.ReturnedMonths = len(out)
		meta.HasMore = end < len(sampled)
		return out, meta
	}
	curve, meta := transform(res.MonthlyCurve)
	res.MonthlyCurve = curve
	res.CurveMeta = &meta
	for i := range res.ScenarioComparison {
		if len(res.ScenarioComparison[i].MonthlyCurve) == 0 {
			continue
		}
		scCurve, _ := transform(res.ScenarioComparison[i].MonthlyCurve)
		res.ScenarioComparison[i].MonthlyCurve = scCurve
	}
	return nil
}

func (s *Service) saveRun(ctx context.Context, detail *PlanDetail, in engine.SimulationInput, res *engine.SimulationResult, actor string) (*RunView, error) {
	inputRaw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	sourceRaw, err := json.Marshal(map[string]any{"data_sources": in.DataSources, "data_gaps": in.DataGaps})
	if err != nil {
		return nil, err
	}
	compact := *res
	compact.MonthlyCurve = nil
	compact.CurveMeta = nil
	compact.ScenarioComparison = nil
	for _, sc := range res.ScenarioComparison {
		cp := sc
		cp.MonthlyCurve = nil
		cp.MonteCarlo = nil
		compact.ScenarioComparison = append(compact.ScenarioComparison, cp)
	}
	resultRaw, err := json.Marshal(compact)
	if err != nil {
		return nil, err
	}
	var scenarioID *int64
	for _, sc := range detail.Scenarios {
		if sc.Code == res.ScenarioCode {
			id := sc.ID
			scenarioID = &id
			break
		}
	}
	run := &RunView{
		PlanID: detail.ID, ScenarioID: scenarioID, ScenarioCode: res.ScenarioCode,
		EngineVersion: res.EngineVersion, InputHash: res.InputHash, AssumptionHash: res.AssumptionHash,
		InputSnapshot: inputRaw, SourceSnapshot: sourceRaw, ResultSummary: resultRaw, CreatedBy: actor,
	}
	id, err := s.repo.InsertRun(ctx, run)
	if err != nil {
		return nil, err
	}
	run.ID = id
	run.CreatedAt = time.Now()
	return run, nil
}

func (s *Service) ListRuns(ctx context.Context, planID int64, limit int, scope AccessScope) ([]RunView, error) {
	if _, err := s.requirePlan(ctx, planID, scope); err != nil {
		return nil, err
	}
	runs, err := s.repo.ListRuns(ctx, planID, limit)
	if err != nil {
		return nil, err
	}
	// 计算当前 input hash 判断 stale
	if detail, err := s.GetPlan(ctx, planID, scope); err == nil {
		if in, _, err := s.BuildSimulationInput(ctx, detail, scope); err == nil {
			current := engine.InputHash(in)
			for i := range runs {
				runs[i].CurrentInputHash = current
				runs[i].Stale = runs[i].InputHash != current
			}
		}
	}
	return runs, nil
}

func (s *Service) GetRun(ctx context.Context, planID, runID int64, scope AccessScope) (*RunView, error) {
	if _, err := s.requirePlan(ctx, planID, scope); err != nil {
		return nil, err
	}
	run, err := s.repo.GetRun(ctx, planID, runID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrRunNotFound, "模拟快照不存在", "")
		}
		return nil, err
	}
	if detail, err := s.GetPlan(ctx, planID, scope); err == nil {
		if in, _, err := s.BuildSimulationInput(ctx, detail, scope); err == nil {
			current := engine.InputHash(in)
			run.CurrentInputHash = current
			run.Stale = run.InputHash != current
		}
	}
	return run, nil
}

func (s *Service) DeriveBaseline(ctx context.Context, planID int64, months int, scope AccessScope) (*BaselineResp, error) {
	detail, err := s.GetPlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	if months == 0 {
		months = 12
	}
	if months < 1 || months > 24 {
		return nil, newErr(ErrInvalidRate, "baseline months 应在 1–24", "")
	}
	p := &detail.Plan
	subjectID := p.SubjectID
	resp := &BaselineResp{
		PlanID: planID, AsOf: todayStr(),
		Warnings:           []string{},
		DataSources:        []engine.DataSourceStatus{},
		SuggestedScenarios: engine.DefaultScenarios(p.BaseInflationRate),
		Note:               "派生结果仅为建议，不自动写入方案；请用户确认后通过子资源接口采用。",
	}
	addSource := func(src, asOf, quality string, count int, warnings []string, details map[string]string) {
		resp.DataSources = append(resp.DataSources, engine.DataSourceStatus{
			Source: src, AsOf: asOf, DataQuality: quality, ItemCount: count, Warnings: warnings, Details: details,
		})
		resp.Warnings = append(resp.Warnings, warnings...)
	}
	if s.wealth != nil {
		ws, err := s.wealth.WealthSnapshot(ctx, subjectID, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取财富总览失败："+err.Error())
		} else if ws != nil {
			resp.Wealth = ws
			addSource("wealth", ws.AsOf, ws.DataQuality, len(ws.Accounts), ws.Warnings, map[string]string{
				"total_net_worth": ws.TotalNetWorth.String(), "liquid_assets": ws.LiquidAssets.String(),
				"locked_assets": ws.LockedAssets.String(), "liabilities": ws.Liabilities.String(),
			})
			for _, a := range ws.Accounts {
				if a.SuggestedInclude && (a.AccountKind == "asset" || a.AccountKind == "ia") {
					resp.SuggestedAssetLinks = append(resp.SuggestedAssetLinks, engine.AssetLink{
						AccountKind: a.AccountKind, AccountID: a.AccountID, SharePercent: 1,
						LiquidityClass: a.LiquidityClass, IncludeInRetirementPrincipal: a.SuggestedInclude,
						AssetClass: a.AssetClass, Currency: a.Currency,
					})
				}
			}
		}
	}
	if s.spending != nil {
		sp, err := s.spending.SpendingBaseline(ctx, subjectID, months, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取账本支出基线失败："+err.Error())
		} else if sp != nil {
			resp.Spending = sp
			quality := engine.DataQualityGood
			if sp.CoveredMonths < sp.Months {
				quality = engine.DataQualityPartial
			}
			if sp.CoveredMonths == 0 {
				quality = engine.DataQualityMissing
			}
			addSource("ledger", sp.ToMonth, quality, sp.Months, sp.Warnings, map[string]string{
				"monthly_average": sp.MonthlyAverage.String(), "monthly_median": sp.MonthlyMedian.String(),
				"monthly_p75": sp.MonthlyP75.String(), "covered_months": strconv.Itoa(sp.CoveredMonths),
			})
			if sp.MonthlyMedian > 0 {
				resp.SuggestedExpense = &engine.CashflowEvent{
					EventType: "living", Name: "按账本基线估算生活支出", Direction: engine.DirectionExpense,
					Frequency: engine.FreqMonthly, StartDate: normalizeMonth(p.BaseDate),
					Amount: sp.MonthlyMedian, GrowthRate: 0, Essential: true, FundingSource: engine.FundingCashflow,
					Note: fmt.Sprintf("来源 ledger %d 个月中位数（月均 %s，P75 %s），仅建议不自动写入", sp.CoveredMonths, sp.MonthlyAverage.String(), sp.MonthlyP75.String()),
				}
			}
		}
	}
	if s.insurance != nil {
		ins, err := s.insurance.InsuranceSnapshot(ctx, subjectID, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取保险数据失败："+err.Error())
		} else if ins != nil {
			resp.Insurance = ins
			addSource("insurance", ins.AsOf, ins.DataQuality, ins.PolicyCount, ins.Warnings, map[string]string{
				"annual_premiums": ins.AnnualPremiums.String(), "expense_includes_insurance": strconv.FormatBool(p.ExpenseIncludesInsurance),
			})
		}
	}
	if s.investment != nil {
		inv, err := s.investment.InvestmentSnapshot(ctx, subjectID, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取投资分析数据失败："+err.Error())
		} else if inv != nil {
			resp.Investment = inv
			addSource("ia", inv.AsOf, inv.DataQuality, len(inv.Allocation), inv.Warnings, map[string]string{
				"concentration": fmt.Sprintf("%.2f", inv.Concentration), "missing_quotes": strconv.Itoa(inv.MissingQuotes),
			})
		}
	}
	if s.goals != nil {
		gs, err := s.goals.GoalsSnapshot(ctx, subjectID, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取 Goals 数据失败："+err.Error())
		} else if gs != nil {
			resp.Goals = gs
			addSource("goals", gs.AsOf, engine.DataQualityGood, len(gs.Goals), gs.Warnings, nil)
		}
	}
	if s.health != nil {
		hp, err := s.health.RetirementHealthRisk(ctx, subjectID, scope)
		if err != nil {
			resp.Warnings = append(resp.Warnings, "读取健康管理数据失败："+err.Error())
		} else if hp != nil {
			resp.HealthRisk = hp
			addSource("health_management", hp.AsOf, hp.DataQuality, 1, hp.Warnings, map[string]string{
				"medical_expense_monthly": hp.MedicalExpenseMonthly.String(),
				"long_term_care_monthly":  hp.LongTermCareMonthly.String(),
				"health_span_years":       strconv.Itoa(hp.HealthSpanYears),
			})
		}
	}
	resp.Warnings = dedupeStrings(resp.Warnings)
	resp.DataQuality = engine.DataQualityGood
	for _, src := range resp.DataSources {
		if src.DataQuality == engine.DataQualityMissing {
			resp.DataQuality = engine.DataQualityMissing
			break
		}
		if src.DataQuality == engine.DataQualityPartial {
			resp.DataQuality = engine.DataQualityPartial
		}
	}
	return resp, nil
}

type ExportJSONResp struct {
	ExportedAt        string                   `json:"exported_at"`
	EngineVersion     string                   `json:"engine_version"`
	AssumptionVersion string                   `json:"assumption_version"`
	Plan              *PlanDetail              `json:"plan"`
	Simulation        *engine.SimulationResult `json:"simulation"`
}

// simulateForExport 复用与默认 simulate 一致的模拟选项（含默认蒙特卡洛），
// 避免导出跳过 MC 导致 risk_gate 恒失败，并保持导出与模拟的风控语义一致。
func (s *Service) simulateForExport(ctx context.Context, detail *PlanDetail, scope AccessScope) (*engine.SimulationResult, error) {
	in, warnings, err := s.BuildSimulationInput(ctx, detail, scope)
	if err != nil {
		return nil, err
	}
	mcCfg := s.buildMonteCarloConfig(in, nil)
	in.MonteCarlo = mcCfg
	opts := engine.Options{IncludeCurve: true, IncludeMC: mcCfg.Enabled, MCConfig: &mcCfg, SkipSensitivity: true}
	res, err := engine.SimulatePlan(ctx, in, opts)
	if err != nil {
		return nil, err
	}
	if len(warnings) > 0 {
		res.Warnings = dedupeStrings(append(res.Warnings, warnings...))
	}
	return res, nil
}

func (s *Service) ExportJSON(ctx context.Context, planID int64, scope AccessScope) (*ExportJSONResp, error) {
	detail, err := s.GetPlan(ctx, planID, scope)
	if err != nil {
		return nil, err
	}
	res, err := s.simulateForExport(ctx, detail, scope)
	if err != nil {
		return nil, err
	}
	return &ExportJSONResp{
		ExportedAt: todayStr(), EngineVersion: engine.EngineVersion,
		AssumptionVersion: engine.AssumptionVersion, Plan: detail, Simulation: res,
	}, nil
}

func (s *Service) ExportCSV(ctx context.Context, planID int64, scope AccessScope) ([]byte, string, error) {
	detail, err := s.GetPlan(ctx, planID, scope)
	if err != nil {
		return nil, "", err
	}
	res, err := s.simulateForExport(ctx, detail, scope)
	if err != nil {
		return nil, "", err
	}
	buf := &bytes.Buffer{}
	w := csv.NewWriter(buf)
	_ = w.Write([]string{"engine_version", "assumption_version", "scenario", "month", "age_years",
		"liquid_assets", "liquid_assets_real", "locked_assets", "total_assets", "fi_target", "income", "expense", "withdrawal", "depleted"})
	var base *engine.ScenarioResult
	for i := range res.ScenarioComparison {
		if res.ScenarioComparison[i].ScenarioCode == res.ScenarioCode {
			base = &res.ScenarioComparison[i]
			break
		}
	}
	if base == nil {
		base = &engine.ScenarioResult{ScenarioCode: res.ScenarioCode, MonthlyCurve: res.MonthlyCurve}
	}
	for _, pt := range base.MonthlyCurve {
		_ = w.Write([]string{
			res.EngineVersion, res.AssumptionVersion, base.ScenarioCode, pt.Month,
			fmt.Sprintf("%.4f", pt.AgeYears), pt.LiquidAssets.String(), pt.LiquidAssetsReal.String(),
			pt.LockedAssets.String(), pt.TotalAssets.String(), pt.FiTarget.String(),
			pt.Income.String(), pt.Expense.String(), pt.Withdrawal.String(), strconv.FormatBool(pt.Depleted),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("retirement-%d-%s.csv", detail.ID, todayStr())
	return buf.Bytes(), filename, nil
}
