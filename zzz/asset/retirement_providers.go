package asset

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/zzz/goals"
	ia "github.com/Allinost/go-backend-core/zzz/ia"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
	"github.com/Allinost/go-backend-core/zzz/wealth"
)

// assetRetirementProviders 实现 retirement 领域定义的 Provider 接口，桥接资产/IA/Goals/保险数据。
// 跨模块访问只通过公开 Service 接口，不直接读写其它模块私有表。
type assetRetirementProviders struct {
	repo      *Repository
	svc       *Service
	wealthSvc *wealth.Service
	goalsSvc  *goals.Service
}

func newAssetRetirementProviders(repo *Repository, svc *Service, wealthSvc *wealth.Service, goalsSvc *goals.Service) *assetRetirementProviders {
	return &assetRetirementProviders{repo: repo, svc: svc, wealthSvc: wealthSvc, goalsSvc: goalsSvc}
}

func (p *assetRetirementProviders) toCNY(ctx context.Context, amount float64, currency string, asOf string) (engine.Money, bool, string) {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" || cur == "CNY" {
		return engine.MoneyFromFloat(amount), false, ""
	}
	if p.svc == nil {
		return 0, true, "资产服务不可用，无法换算 " + cur
	}
	resolved, err := p.svc.ResolveFxRate(ctx, cur, "CNY", asOf, 7)
	if err != nil {
		return 0, true, fmt.Sprintf("%s 缺少汇率：%v", cur, err)
	}
	return engine.MoneyFromFloat(amount * resolved.Rate), false, ""
}

func normalizeAssetClassForRetirement(class, accountType string) string {
	class = strings.ToLower(strings.TrimSpace(class))
	switch class {
	case engine.AssetCash, engine.AssetFixedIncome, engine.AssetEquity, engine.AssetRealEstate, engine.AssetOther:
		return class
	}
	switch strings.ToLower(strings.TrimSpace(accountType)) {
	case "cash", "bank_card", "stored_value":
		return engine.AssetCash
	case "investment":
		return engine.AssetEquity
	case "fixed":
		return engine.AssetRealEstate
	default:
		return engine.AssetOther
	}
}

// WealthSnapshot 实现 retirement.WealthProvider。
func (p *assetRetirementProviders) WealthSnapshot(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.WealthSnapshot, error) {
	if p.wealthSvc == nil {
		return nil, fmt.Errorf("wealth service unavailable")
	}
	ov, err := p.wealthSvc.Overview(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	asOf := ov.AsOf
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	// FI 流动本金口径 = 资产流动项 + 投资组合总市值（持仓+现金）；不用 total_net_worth 替代本金
	fiLiquidFloat := ov.Assets.LiquidAssets + ov.Investments.TotalValueCNY
	assetNonLiquid := ov.Assets.TotalAssets - ov.Assets.LiquidAssets
	if assetNonLiquid < 0 {
		assetNonLiquid = 0
	}
	snap := &ret.WealthSnapshot{
		AsOf: asOf, DataQuality: ov.DataQuality,
		TotalNetWorth: engine.MoneyFromFloat(ov.Totals.NetWorth),
		LiquidAssets:  engine.MoneyFromFloat(math.Max(0, fiLiquidFloat)),
		LockedAssets:  engine.MoneyFromFloat(assetNonLiquid),
		Liabilities:   engine.MoneyFromFloat(ov.Totals.TotalLiabilities),
		Warnings:      append([]string(nil), ov.Warnings...), MissingFX: append([]string(nil), ov.Assets.MissingFx...),
		Method: "wealth_overview: fi_liquid = asset_liquid + investment_total_value_cny; locked = non_liquid_assets; liability separately",
	}
	accounts := make([]ret.WealthAccountValue, 0)
	// 资产账户（本模块自己的表，通过 Repository 读取）
	assetAccounts, err := p.repo.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		return nil, err
	}
	for _, a := range assetAccounts {
		if a.Deleted {
			continue
		}
		if subjectID != nil && (a.SubjectID == nil || *a.SubjectID != *subjectID) {
			continue
		}
		if a.Currency == "" {
			a.Currency = "CNY"
		}
		valueCNY, missingFx, warning := p.toCNY(ctx, a.Balance, a.Currency, asOf)
		if missingFx {
			snap.MissingFX = append(snap.MissingFX, a.Currency)
			if len(snap.Warnings) < 20 {
				snap.Warnings = append(snap.Warnings, warning)
			}
		}
		include := a.IncludeInAssets && a.AccountType != AccountExpense && a.AccountType != AccountRevenue &&
			a.LiquidityClass != LiquidityLiability && (a.IAAccountID == nil || strings.TrimSpace(*a.IAAccountID) == "")
		liquidity := a.LiquidityClass
		if liquidity == "" {
			liquidity = LiquidityLiquid
		}
		class := normalizeAssetClassForRetirement(a.AssetClass, a.AccountType)
		if a.IAAccountID != nil && strings.TrimSpace(*a.IAAccountID) != "" {
			include = false // 关联合并账户由 IA 账户单独展示，避免重复
		}
		accounts = append(accounts, ret.WealthAccountValue{
			AccountKind: "asset", AccountID: strconv.FormatInt(a.ID, 10), Name: a.Name,
			Currency: a.Currency, AssetClass: class, LiquidityClass: liquidity,
			ValueCNY: valueCNY, Linked: a.IAAccountID != nil && strings.TrimSpace(*a.IAAccountID) != "",
			SuggestedInclude: include, Warning: warning,
		})
	}
	// IA 账户（通过公开的 ia.Service）
	if iaSvc, ok := getIAService(); ok && iaSvc != nil {
		iaAccounts, _, _, lerr := iaSvc.ListAccounts(ctx, &ia.ListAccountsReq{Page: 1, PageSize: 100, SubjectID: subjectID})
		if lerr == nil {
			invByID := map[string]wealth.WealthInvestmentAccount{}
			for _, it := range ov.Investments.Items {
				invByID[it.AccountID] = it
			}
			for _, a := range iaAccounts {
				if subjectID != nil && (a.SubjectID == nil || *a.SubjectID != *subjectID) {
					continue
				}
				valCNY := engine.Money(0)
				cur := a.Currency
				if cur == "" {
					cur = "CNY"
				}
				if it, ok := invByID[a.ID]; ok {
					valCNY = engine.MoneyFromFloat(it.TotalValueCNY)
				}
				warning := ""
				if _, ok := invByID[a.ID]; !ok {
					warning = "IA 账户未包含在财富总览投资汇总中（可能无持仓/现金或数据未就绪）"
				}
				accounts = append(accounts, ret.WealthAccountValue{
					AccountKind: "ia", AccountID: a.ID, Name: a.Name, Currency: cur,
					AssetClass: engine.AssetOther, LiquidityClass: "liquid", ValueCNY: valCNY,
					SuggestedInclude: strings.EqualFold(a.Status, "active") || a.Status == "",
					Warning:          warning,
				})
			}
		}
	}
	snap.Accounts = accounts
	return snap, nil
}

// SpendingBaseline 实现 retirement.SpendingProvider：按账本已过账支出生成 6/12/24 个月基线。
func (p *assetRetirementProviders) SpendingBaseline(ctx context.Context, subjectID *int64, months int, scope ret.AccessScope) (*ret.SpendingBaseline, error) {
	if months <= 0 {
		months = 12
	}
	if months > 24 {
		months = 24
	}
	now := time.Now()
	asOf := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	from := asOf.AddDate(0, -(months - 1), 0)
	to := asOf.AddDate(0, 1, 0)
	conds := []string{"j.status = 'posted'", "j.entry_type = 'expense'", "j.occurred_at >= ?", "j.occurred_at < ?", "a.account_type = 'expense'"}
	args := []any{from, to}
	if subjectID != nil && *subjectID > 0 {
		conds = append(conds, "j.subject_id = ?")
		args = append(args, *subjectID)
	} else if !scope.All {
		conds = append(conds, `j.subject_id IN (SELECT s.id FROM zzz_fin_subject s WHERE s.deleted = false AND (s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))`)
		args = append(args, scope.UserID, scope.UserID)
	}
	// 排除分类名中明显的非消费/投资类
	conds = append(conds, `COALESCE(c.name, '') NOT ILIKE '%投资%' AND COALESCE(c.name, '') NOT ILIKE '%转账%' AND COALESCE(c.name, '') NOT ILIKE '%还款%'`)
	rows, err := p.repo.query(ctx, `SELECT to_char(date_trunc('month', j.occurred_at), 'YYYY-MM'),
		COALESCE(c.id, 0), COALESCE(c.name, '未分类'), SUM(ABS(p.amount_cny))::text
		FROM `+tableJournal+` j
		JOIN `+tablePosting+` p ON p.journal_id = j.id
		JOIN `+tableAccount+` a ON a.id = p.account_id
		LEFT JOIN `+tableCategory+` c ON c.id = COALESCE(p.category_id, j.category_id)
		WHERE `+strings.Join(conds, " AND ")+`
		GROUP BY 1, 2, 3 ORDER BY 1, 4 DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type row struct {
		Month     string
		CatID     int64
		CatName   string
		AmountStr string
	}
	rowsData := []row{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.Month, &r.CatID, &r.CatName, &r.AmountStr); err != nil {
			return nil, err
		}
		rowsData = append(rowsData, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	resp := &ret.SpendingBaseline{
		AsOfMonth: asOf.Format("2006-01"), FromMonth: from.Format("2006-01"), ToMonth: asOf.AddDate(0, -1, 0).Format("2006-01"),
		Months: months, Method: "posted_expense_journals_grouped_monthly_excluding_investment_transfer_repayment_categories",
	}
	monthly := map[string]engine.Money{}
	monthTxn := map[string]int{}
	catTotals := map[int64]engine.Money{}
	catNames := map[int64]string{}
	var total engine.Money
	for _, r := range rowsData {
		amt, err := engine.ParseMoney(r.AmountStr)
		if err != nil {
			continue
		}
		monthly[r.Month] = monthly[r.Month].Add(amt)
		monthTxn[r.Month]++
		catTotals[r.CatID] = catTotals[r.CatID].Add(amt)
		catNames[r.CatID] = r.CatName
		total = total.Add(amt)
	}
	series := make([]ret.MonthExpense, 0, months)
	values := make([]engine.Money, 0, months)
	covered := 0
	for i := 0; i < months; i++ {
		key := from.AddDate(0, i, 0).Format("2006-01")
		v := monthly[key]
		if v > 0 {
			covered++
		}
		series = append(series, ret.MonthExpense{Month: key, Expense: v, Covered: v > 0, Transaction: monthTxn[key]})
		values = append(values, v)
	}
	resp.MonthlySeries = series
	resp.CoveredMonths = covered
	resp.TotalExpense = total
	if months > 0 {
		resp.MonthlyAverage = total.MulDiv(1, int64(months))
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	pick := func(q float64) engine.Money {
		if len(values) == 0 {
			return 0
		}
		idx := int(math.Round(q * float64(len(values)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(values) {
			idx = len(values) - 1
		}
		return values[idx]
	}
	resp.MonthlyMedian = pick(0.50)
	resp.MonthlyP75 = pick(0.75)
	if covered < months {
		resp.Warnings = append(resp.Warnings, fmt.Sprintf("账本覆盖 %d/%d 个月，缺失月份按 0 参与均值/中位数；建议先补全流水", covered, months))
	}
	if covered == 0 {
		resp.Warnings = append(resp.Warnings, "近 "+strconv.Itoa(months)+" 个月没有已过账消费支出记录")
	}
	cats := make([]ret.CategoryExpense, 0, len(catTotals))
	for id, amt := range catTotals {
		c := ret.CategoryExpense{CategoryID: id, CategoryName: catNames[id], Amount: amt}
		if total > 0 {
			c.SharePercent = amt.Float64() / total.Float64()
		}
		cats = append(cats, c)
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Amount > cats[j].Amount })
	if len(cats) > 10 {
		cats = cats[:10]
	}
	resp.TopCategories = cats
	return resp, nil
}

// InsuranceSnapshot 实现 retirement.InsuranceProvider：保单与缴费计划 -> 保费现金流。
func (p *assetRetirementProviders) InsuranceSnapshot(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.InsuranceSnapshot, error) {
	policies, err := p.repo.ListInsurancePolicies(ctx, &ListInsurancePoliciesReq{SubjectID: subjectID})
	if err != nil {
		return nil, err
	}
	asOf := time.Now().Format("2006-01-02")
	snap := &ret.InsuranceSnapshot{AsOf: asOf, DataQuality: engine.DataQualityGood, CashValueIncluded: false}
	// 保障额度不计退休本金；现金价值需用户显式选择并会在资产关联中手工纳入
	snap.Warnings = append(snap.Warnings, "保险保障额度不计入退休本金；现金价值未自动计入，如可退且用户确认请在资产关联中手工纳入")
	for _, pol := range policies {
		if pol.Deleted {
			continue
		}
		if subjectID != nil && (pol.SubjectID == nil || *pol.SubjectID != *subjectID) {
			continue
		}
		if strings.EqualFold(pol.Status, "cancelled") || strings.EqualFold(pol.Status, "canceled") {
			continue
		}
		snap.PolicyCount++
		prem, perr := parseMoneyOrZero(pol.PremiumAmount)
		if perr != nil || prem == nil || prem.Sign() <= 0 {
			if perr != nil {
				snap.Warnings = append(snap.Warnings, fmt.Sprintf("保单 %s 保费金额无法解析：%s", pol.Name, pol.PremiumAmount))
			}
			continue
		}
		premFloat, _ := prem.Float64()
		premCNY, missingFX, warn := p.toCNY(ctx, premFloat, pol.Currency, asOf)
		if missingFX {
			snap.DataQuality = engine.DataQualityPartial
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("保单 %s：%s", pol.Name, warn))
			continue
		}
		freq := strings.ToLower(strings.TrimSpace(pol.PaymentFrequency))
		if freq == "" {
			freq = "yearly"
		}
		// 年度保费折算仅用于概览，不替代实际缴费频率注入
		switch freq {
		case "monthly":
			snap.AnnualPremiums = snap.AnnualPremiums.Add(premCNY.MulDiv(12, 1))
		case "quarterly":
			snap.AnnualPremiums = snap.AnnualPremiums.Add(premCNY.MulDiv(4, 1))
		case "yearly", "annual":
			snap.AnnualPremiums = snap.AnnualPremiums.Add(premCNY)
		case "once":
		}
		start := ""
		if pol.NextPaymentDate != nil {
			start = pol.NextPaymentDate.Format("2006-01")
		} else if pol.StartDate != nil {
			start = pol.StartDate.Format("2006-01")
		}
		if start == "" {
			snap.DataQuality = engine.DataQualityPartial
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("保单 %s 缺少缴费日期，未能生成保费现金流", pol.Name))
			continue
		}
		end := ""
		if pol.EndDate != nil {
			end = pol.EndDate.Format("2006-01")
		}
		snap.Premiums = append(snap.Premiums, ret.InsurancePremiumCashflow{
			PolicyID: pol.ID, PolicyName: pol.Name, Amount: premCNY, Currency: "CNY",
			Frequency: freq, StartDate: start, EndDate: end,
		})
	}
	if snap.PolicyCount > 0 && len(snap.Premiums) == 0 {
		snap.DataQuality = engine.DataQualityPartial
	}
	return snap, nil
}

// InvestmentSnapshot 实现 retirement.InvestmentProvider：读取 IA 持仓资产配置/集中度/缺行情。
func (p *assetRetirementProviders) InvestmentSnapshot(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.InvestmentSnapshot, error) {
	snap := &ret.InvestmentSnapshot{AsOf: time.Now().Format("2006-01-02"), DataQuality: engine.DataQualityGood, Allocation: map[string]float64{}}
	iaSvc, ok := getIAService()
	if !ok || iaSvc == nil {
		snap.DataQuality = engine.DataQualityPartial
		snap.Warnings = append(snap.Warnings, "投资分析模块未注册，无法读取资产配置与行情质量")
		return snap, nil
	}
	if p.wealthSvc == nil {
		return snap, nil
	}
	ov, err := p.wealthSvc.Overview(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	accList, _, _, err := iaSvc.ListAccounts(ctx, &ia.ListAccountsReq{Page: 1, PageSize: 100, SubjectID: subjectID})
	if err != nil {
		return nil, err
	}
	allowed := map[string]ia.Account{}
	for _, a := range accList {
		if subjectID != nil && (a.SubjectID == nil || *a.SubjectID != *subjectID) {
			continue
		}
		allowed[a.ID] = a
	}
	invItems := map[string]wealth.WealthInvestmentAccount{}
	for _, it := range ov.Investments.Items {
		invItems[it.AccountID] = it
	}
	positions, err := iaSvc.ListPositions(ctx, &ia.ListPositionsReq{Status: "holding"})
	if err != nil {
		return nil, err
	}
	if len(positions) == 0 {
		snap.Warnings = append(snap.Warnings, "投资分析无持仓数据，资产类别配置为空")
		return snap, nil
	}
	// 为每个账户按持仓各类市值占比映射到账户 CNY 市值，聚合类别比例
	byAccount := map[string][]ia.PositionView{}
	for _, pos := range positions {
		if _, ok := allowed[pos.AccountID]; !ok {
			continue
		}
		byAccount[pos.AccountID] = append(byAccount[pos.AccountID], pos)
		if !pos.PriceValued {
			snap.MissingQuotes++
		}
	}
	if snap.MissingQuotes > 0 {
		snap.DataQuality = engine.DataQualityPartial
		snap.Warnings = append(snap.Warnings, fmt.Sprintf("有 %d 项投资持仓缺行情（按成本估值）", snap.MissingQuotes))
	}
	classTotals := map[string]float64{}
	var grand float64
	for accID, list := range byAccount {
		accTotal := 0.0
		if it, ok := invItems[accID]; ok {
			accTotal = it.TotalValueCNY
		}
		if accTotal <= 0 {
			for _, pos := range list {
				accTotal += pos.MarketValue
			}
		}
		positionTotal := 0.0
		posClass := map[string]float64{}
		for _, pos := range list {
			class := mapIAPositionClass(pos.Asset)
			posClass[class] += pos.MarketValue
			positionTotal += pos.MarketValue
		}
		if accTotal <= 0 || positionTotal <= 0 {
			continue
		}
		for cls, v := range posClass {
			cny := accTotal * (v / positionTotal)
			classTotals[cls] += cny
			grand += cny
		}
		// 账户现金余额继承为 cash
		if it, ok := invItems[accID]; ok && it.CashBalanceCNY > 0 {
			classTotals[engine.AssetCash] += it.CashBalanceCNY
			grand += it.CashBalanceCNY
		}
	}
	if grand > 0 {
		for cls, v := range classTotals {
			snap.Allocation[cls] = v / grand
		}
		// top1 集中度（简化按单账户最大持仓占全部持仓比例）
		top1 := 0.0
		for _, accID := range keysOfPositionMap(byAccount) {
			list := byAccount[accID]
			accTotal := 0.0
			if it, ok := invItems[accID]; ok {
				accTotal = it.TotalValueCNY
			}
			for _, pos := range list {
				posTotal := 0.0
				for _, q := range list {
					posTotal += q.MarketValue
				}
				if posTotal > 0 && accTotal > 0 {
					share := accTotal * (pos.MarketValue / posTotal) / grand
					if share > top1 {
						top1 = share
					}
				}
			}
		}
		snap.Concentration = top1
		if top1 > 0.5 {
			snap.Warnings = append(snap.Warnings, fmt.Sprintf("投资单一标的集中度较高（约 %.1f%%）", top1*100))
		}
	} else {
		snap.DataQuality = engine.DataQualityPartial
		snap.Warnings = append(snap.Warnings, "无法计算投资资产类别配置（持仓/账户估值不足）")
	}
	return snap, nil
}

func keysOfPositionMap(m map[string][]ia.PositionView) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func mapIAPositionClass(a *ia.Asset) string {
	if a == nil {
		return engine.AssetOther
	}
	class := strings.ToLower(strings.TrimSpace(a.AssetClass))
	switch class {
	case "cash":
		return engine.AssetCash
	case "fixed_income", "bond":
		return engine.AssetFixedIncome
	case "equity", "stock":
		return engine.AssetEquity
	case "real_estate":
		return engine.AssetRealEstate
	}
	switch strings.ToLower(strings.TrimSpace(a.AssetType)) {
	case "stock", "etf":
		return engine.AssetEquity
	case "fund", "bond", "deposit":
		return engine.AssetFixedIncome
	case "cash", "money_fund":
		return engine.AssetCash
	default:
		return engine.AssetOther
	}
}

// GoalsSnapshot 实现 retirement.GoalsProvider。
func (p *assetRetirementProviders) GoalsSnapshot(ctx context.Context, subjectID *int64, scope ret.AccessScope) (*ret.GoalsSnapshot, error) {
	if p.goalsSvc == nil {
		return &ret.GoalsSnapshot{AsOf: time.Now().Format("2006-01-02"), Goals: make([]ret.GoalSummary, 0), Warnings: []string{"Goals 服务不可用"}}, nil
	}
	resp, err := p.goalsSvc.ListGoals(ctx, &goals.ListGoalsReq{Page: 1, PageSize: 100, SubjectID: subjectID}, goals.AccessScope{UserID: scope.UserID, All: scope.All})
	if err != nil {
		return nil, err
	}
	out := &ret.GoalsSnapshot{AsOf: time.Now().Format("2006-01-02"), Goals: make([]ret.GoalSummary, 0)}
	for _, g := range resp.Items {
		out.Goals = append(out.Goals, ret.GoalSummary{
			ID: g.ID, Name: g.Name, GoalType: g.GoalType,
			TargetAmount: engine.MoneyFromFloat(g.TargetAmount), TargetDate: g.TargetDate,
			CurrentValue: engine.MoneyFromFloat(g.CurrentValue),
		})
	}
	return out, nil
}

// ResolveAccounts 实现 retirement.AccountValueProvider。
func (p *assetRetirementProviders) ResolveAccounts(ctx context.Context, links []engine.AssetLink, subjectID *int64, scope ret.AccessScope) ([]ret.ResolvedAccount, []engine.DataGap, []string, error) {
	asOf := time.Now().Format("2006-01-02")
	var out []ret.ResolvedAccount
	var gaps []engine.DataGap
	var warnings []string
	seen := map[string]bool{}
	iaSvc, _ := getIAService()
	var iaOverview *ia.OverviewResp
	var iaAccounts []ia.Account
	if iaSvc != nil {
		if ov, err := iaSvc.Overview(ctx); err == nil {
			iaOverview = ov
		}
		if list, _, _, err := iaSvc.ListAccounts(ctx, &ia.ListAccountsReq{Page: 1, PageSize: 100, SubjectID: subjectID}); err == nil {
			iaAccounts = list
		}
	}
	iaAccountByID := map[string]ia.Account{}
	for _, a := range iaAccounts {
		if subjectID != nil && (a.SubjectID == nil || *a.SubjectID != *subjectID) {
			continue
		}
		iaAccountByID[a.ID] = a
	}
	for _, l := range links {
		key := l.AccountKind + "|" + l.AccountID
		if seen[key] {
			continue
		}
		seen[key] = true
		switch l.AccountKind {
		case "manual":
			out = append(out, ret.ResolvedAccount{AccountKind: "manual", AccountID: l.AccountID, Name: l.AccountID, Exists: true, Currency: l.Currency})
		case "asset":
			id, err := strconv.ParseInt(strings.TrimSpace(l.AccountID), 10, 64)
			if err != nil || id <= 0 {
				gaps = append(gaps, engine.DataGap{Code: "invalid_account_id", Severity: engine.SeverityCritical, Message: "资产账户 ID 非法：" + l.AccountID})
				out = append(out, ret.ResolvedAccount{AccountKind: "asset", AccountID: l.AccountID, Exists: false})
				continue
			}
			acc, err := p.repo.GetAccount(ctx, id)
			if err != nil || acc.Deleted {
				out = append(out, ret.ResolvedAccount{AccountKind: "asset", AccountID: l.AccountID, Exists: false})
				continue
			}
			if subjectID != nil && (acc.SubjectID == nil || *acc.SubjectID != *subjectID) {
				warnings = append(warnings, fmt.Sprintf("资产账户 #%d 未绑定当前财务主体，已按账户余额估值并提示核对", acc.ID))
			}
			cur := acc.Currency
			if cur == "" {
				cur = "CNY"
			}
			valCNY, missingFX, warn := p.toCNY(ctx, acc.Balance, cur, asOf)
			liquidity := acc.LiquidityClass
			if liquidity == "" {
				liquidity = LiquidityLiquid
			}
			class := normalizeAssetClassForRetirement(acc.AssetClass, acc.AccountType)
			note := ""
			if acc.AccountType == AccountCreditCard || liquidity == LiquidityLiability {
				note = fmt.Sprintf("账户 %s 为信用/负债类账户，余额按提供的余额计入，请确认是否为负值", acc.Name)
			}
			out = append(out, ret.ResolvedAccount{
				AccountKind: "asset", AccountID: l.AccountID, Name: acc.Name, Currency: cur,
				ValueCNY: valCNY, LiquidityClass: liquidity, AssetClass: class,
				Source: "asset_account", AsOf: time.Now(), Exists: true, MissingFX: missingFX, Note: note,
			})
			if missingFX {
				warnings = append(warnings, warn)
			}
		case "ia":
			acc, ok := iaAccountByID[l.AccountID]
			if !ok || iaSvc == nil || iaOverview == nil {
				out = append(out, ret.ResolvedAccount{AccountKind: "ia", AccountID: l.AccountID, Exists: false})
				continue
			}
			summary, ok := iaOverview.Accounts[l.AccountID]
			if !ok {
				out = append(out, ret.ResolvedAccount{AccountKind: "ia", AccountID: l.AccountID, Name: acc.Name, Exists: false})
				continue
			}
			cur := acc.Currency
			if cur == "" {
				cur = "CNY"
			}
			valCNY, missingFX, warn := p.toCNY(ctx, summary.TotalValue, cur, asOf)
			liquidity := "liquid"
			class := engine.AssetOther
			out = append(out, ret.ResolvedAccount{
				AccountKind: "ia", AccountID: l.AccountID, Name: acc.Name, Currency: cur,
				ValueCNY: valCNY, LiquidityClass: liquidity, AssetClass: class,
				Source: "ia_account_overview", AsOf: time.Now(), Exists: true, MissingFX: missingFX,
				Note: "IA 账户估值默认资产类别 other；请在资产关联中指定 cash/fixed_income/equity 等类别以提高压力测试与再平衡准确度",
			})
			if missingFX {
				warnings = append(warnings, warn)
			}
		default:
			out = append(out, ret.ResolvedAccount{AccountKind: l.AccountKind, AccountID: l.AccountID, Exists: false})
		}
	}
	return out, gaps, warnings, nil
}
