package asset

import (
	"context"
	"math"
	"strings"
)

// ---------- 图表偏好 ----------

func (s *Service) ListChartPreferences(ctx context.Context, userID int64) ([]ChartPreference, error) {
	return s.repo.ListChartPrefs(ctx, userID)
}

func (s *Service) UpsertChartPreference(ctx context.Context, userID int64, req *UpsertChartPrefReq) error {
	key := strings.TrimSpace(req.ChartKey)
	if key == "" {
		return newErrDetail(ErrParam, "chart_key 不能为空")
	}
	if req.Config == nil {
		req.Config = map[string]any{}
	}
	return s.repo.UpsertChartPref(ctx, userID, key, req.Config)
}

func (s *Service) DeleteChartPreference(ctx context.Context, userID int64, key string) error {
	if err := s.repo.DeleteChartPref(ctx, userID, key); err != nil {
		if isNotFound(err) {
			return newErrDetail(ErrParam, "图表偏好不存在")
		}
		return err
	}
	return nil
}

// ---------- 退休方案 ----------

func (s *Service) ListRetirementPlans(ctx context.Context) ([]RetirementPlan, error) {
	return s.repo.ListRetirementPlans(ctx)
}

func (s *Service) GetRetirementPlan(ctx context.Context, id int64) (*RetirementPlan, error) {
	p, err := s.repo.GetRetirementPlan(ctx, id)
	if isNotFound(err) {
		return nil, newErrDetail(ErrParam, "退休方案不存在")
	}
	return p, err
}

func (s *Service) CreateRetirementPlan(ctx context.Context, req *CreateRetirementPlanReq) (*RetirementPlan, error) {
	p := &RetirementPlan{
		Name: req.Name, CurrentAge: req.CurrentAge, RetireAge: req.RetireAge, NetWorth: req.NetWorth,
		MonthlyExpense: req.MonthlyExpense, MonthlySaving: req.MonthlySaving,
		ExpectedReturn: req.ExpectedReturn, Inflation: req.Inflation, Pension: req.Pension,
		Scenario: req.Scenario, Note: req.Note,
	}
	normalizeRetirementPlan(p)
	if err := validateRetirementPlan(p); err != nil {
		return nil, err
	}
	return s.repo.CreateRetirementPlan(ctx, p)
}

func (s *Service) UpdateRetirementPlan(ctx context.Context, id int64, req *UpdateRetirementPlanReq) (*RetirementPlan, error) {
	p, err := s.GetRetirementPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.CurrentAge != nil {
		p.CurrentAge = *req.CurrentAge
	}
	if req.RetireAge != nil {
		p.RetireAge = *req.RetireAge
	}
	if req.NetWorth != nil {
		p.NetWorth = *req.NetWorth
	}
	if req.MonthlyExpense != nil {
		p.MonthlyExpense = *req.MonthlyExpense
	}
	if req.MonthlySaving != nil {
		p.MonthlySaving = *req.MonthlySaving
	}
	if req.ExpectedReturn != nil {
		p.ExpectedReturn = *req.ExpectedReturn
	}
	if req.Inflation != nil {
		p.Inflation = *req.Inflation
	}
	if req.Pension != nil {
		p.Pension = *req.Pension
	}
	if req.Scenario != nil {
		p.Scenario = *req.Scenario
	}
	if req.Note != nil {
		p.Note = *req.Note
	}
	normalizeRetirementPlan(p)
	if err := validateRetirementPlan(p); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateRetirementPlan(ctx, p); err != nil {
		return nil, err
	}
	return s.GetRetirementPlan(ctx, id)
}

func (s *Service) DeleteRetirementPlan(ctx context.Context, id int64) error {
	if err := s.repo.DeleteRetirementPlan(ctx, id); err != nil {
		if isNotFound(err) {
			return newErrDetail(ErrParam, "退休方案不存在")
		}
		return err
	}
	return nil
}

func (s *Service) SimulateRetirementPlan(ctx context.Context, id int64, req *SimulateRetirementReq) (*RetirementSimulation, error) {
	p, err := s.GetRetirementPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	sim := SimulateRetirement(*p, req)
	sim.PlanID = p.ID
	sim.Name = p.Name
	return sim, nil
}

func (s *Service) SimulateRetirement(ctx context.Context, req *SimulateRetirementReq) (*RetirementSimulation, error) {
	p := RetirementPlan{
		Name: "临时模拟", CurrentAge: req.CurrentAge, RetireAge: req.RetireAge, NetWorth: req.NetWorth,
		MonthlyExpense: req.MonthlyExpense, MonthlySaving: req.MonthlySaving,
		ExpectedReturn: req.ExpectedReturn, Inflation: req.Inflation, Pension: req.Pension,
	}
	normalizeRetirementPlan(&p)
	if err := validateRetirementPlan(&p); err != nil {
		return nil, err
	}
	return SimulateRetirement(p, req), nil
}

// SimulateRetirement 纯函数：生成退休曲线。
func SimulateRetirement(p RetirementPlan, req *SimulateRetirementReq) *RetirementSimulation {
	normalizeRetirementPlan(&p)
	life := 90
	if req != nil && req.LifeExpectancy > p.RetireAge {
		life = req.LifeExpectancy
	}
	safe := 0.04
	if req != nil && req.SafeWithdrawal > 0 {
		safe = req.SafeWithdrawal
	}
	assets := p.NetWorth
	annualExpenseNow := p.MonthlyExpense * 12
	annualPension := p.Pension * 12
	yearsToRetire := maxInt(0, p.RetireAge-p.CurrentAge)
	expenseAtRetire := annualExpenseNow * math.Pow(1+p.Inflation, float64(yearsToRetire))
	target := expenseAtRetire / safe
	curve := make([]RetirementPoint, 0, life-p.CurrentAge+1)
	sustainableYears := 0
	depleted := false
	for age := p.CurrentAge; age <= life; age++ {
		yearsFromNow := age - p.CurrentAge
		expense := annualExpenseNow * math.Pow(1+p.Inflation, float64(yearsFromNow))
		withdrawal := 0.0
		if age >= p.RetireAge {
			withdrawal = math.Max(0, expense-annualPension)
			assets = assets*(1+p.ExpectedReturn) - withdrawal
			if assets > 0 {
				sustainableYears++
			} else if !depleted {
				depleted = true
			}
		} else {
			assets = assets*(1+p.ExpectedReturn) + p.MonthlySaving*12
		}
		point := RetirementPoint{
			Age: age, Assets: round4(assets), AnnualExpense: round4(expense),
			AnnualPension: round4(annualPension), NetWithdrawal: round4(withdrawal),
			Sustainable: assets > 0,
		}
		curve = append(curve, point)
		if depleted {
			assets = 0
		}
	}
	assetsAtRetire := p.NetWorth
	// 重新计算退休时点资产，避免曲线被退休后消耗影响。
	for age := p.CurrentAge; age < p.RetireAge; age++ {
		assetsAtRetire = assetsAtRetire*(1+p.ExpectedReturn) + p.MonthlySaving*12
	}
	sim := &RetirementSimulation{
		Name: p.Name, CurrentAge: p.CurrentAge, RetireAge: p.RetireAge, LifeExpectancy: life,
		TargetAmount: round4(target), AssetsAtRetirement: round4(assetsAtRetire),
		Gap: round4(assetsAtRetire - target), SustainableYears: sustainableYears, Curve: curve,
	}
	if sim.Gap < 0 {
		sim.Warnings = append(sim.Warnings, "按当前参数，退休时资产低于 4% 安全提取目标")
	}
	if depleted {
		sim.Warnings = append(sim.Warnings, "资产在预期寿命前耗尽")
	} else {
		sim.SustainableYears = life - p.RetireAge
	}
	return sim
}

func normalizeRetirementPlan(p *RetirementPlan) {
	if p.CurrentAge <= 0 {
		p.CurrentAge = 30
	}
	if p.RetireAge <= p.CurrentAge {
		p.RetireAge = p.CurrentAge + 30
	}
	if p.ExpectedReturn == 0 {
		p.ExpectedReturn = 0.05
	}
	if p.Inflation == 0 {
		p.Inflation = 0.03
	}
	if p.Scenario == "" {
		p.Scenario = "base"
	}
}

func validateRetirementPlan(p *RetirementPlan) error {
	if strings.TrimSpace(p.Name) == "" {
		return newErrDetail(ErrParam, "方案名称不能为空")
	}
	if p.CurrentAge < 0 || p.CurrentAge > 100 {
		return newErrDetail(ErrParam, "当前年龄不合法")
	}
	if p.RetireAge <= p.CurrentAge || p.RetireAge > 100 {
		return newErrDetail(ErrParam, "退休年龄必须大于当前年龄且不超过 100")
	}
	if p.NetWorth < 0 || p.MonthlyExpense < 0 || p.MonthlySaving < 0 || p.Pension < 0 {
		return newErr(ErrInvalidAmount)
	}
	if p.ExpectedReturn < -0.5 || p.ExpectedReturn > 1 {
		return newErrDetail(ErrParam, "预期收益率应在 -0.5 到 1 之间")
	}
	if p.Inflation < -0.2 || p.Inflation > 0.5 {
		return newErrDetail(ErrParam, "通胀率应在 -0.2 到 0.5 之间")
	}
	return nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
