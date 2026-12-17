package wealth

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

const wealthDateLayout = "2006-01-02"

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func appendUnique(items []string, msg string) []string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return items
	}
	for _, it := range items {
		if it == msg {
			return items
		}
	}
	return append(items, msg)
}

func assetAmountToCNY(amount float64, currency string, rates map[string]float64) (float64, bool) {
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if ccy == "" || ccy == "CNY" {
		return amount, true
	}
	rate := rates[ccy]
	if rate <= 0 {
		return 0, false
	}
	return amount * rate, true
}

func iaRateToCNY(rates map[string]float64, currency string) (float64, bool) {
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if ccy == "" || ccy == "CNY" {
		return 1, true
	}
	for _, key := range []string{"CNY->" + ccy, ccy + "->CNY"} {
		if rate := rates[key]; rate > 0 {
			return rate, true
		}
	}
	return 0, false
}

// Overview 聚合资产账户、独立条目与投资分析账户，输出统一 CNY 财富总览。
// subject_id 可选：按财务主体精确过滤资产账户与投资分析账户；关联主体时独立条目不计入。
func (s *Service) Overview(ctx context.Context, subjectID *int64) (*OverviewResp, error) {
	if subjectID != nil && *subjectID <= 0 {
		subjectID = nil
	}
	now := time.Now()
	asOf := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	accounts, err := s.repo.ListAssetAccounts(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	items := make([]AssetItemRow, 0)
	if subjectID == nil {
		items, err = s.repo.ListStandaloneAssetItems(ctx)
		if err != nil {
			return nil, err
		}
	}
	assetFx, err := s.repo.AssetFxRatesToCNY(ctx)
	if err != nil {
		return nil, err
	}
	iaAccounts, err := s.repo.ListIAAccounts(ctx, subjectID)
	if err != nil {
		return nil, err
	}
	iaPositions, err := s.repo.IAPositionAggs(ctx)
	if err != nil {
		return nil, err
	}
	iaCash, err := s.repo.IACashAggs(ctx)
	if err != nil {
		return nil, err
	}
	iaFx, err := s.repo.IAFxRates(ctx)
	if err != nil {
		return nil, err
	}
	return BuildWealthOverview(AggregationInput{
		AsOf: asOf, SubjectID: subjectID, Accounts: accounts, Items: items,
		AssetFx: assetFx, IAAccounts: iaAccounts, IAPositions: iaPositions,
		IACash: iaCash, IAFx: iaFx, IncludeStandaloneItems: subjectID == nil,
	}), nil
}

// BuildWealthOverview 纯聚合函数：统一财富总览口径，避免资产账户与关联 IA 账户重复计入。
func BuildWealthOverview(in AggregationInput) *OverviewResp {
	asOf := in.AsOf
	if asOf.IsZero() {
		now := time.Now()
		asOf = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
	asOfStr := asOf.Format(wealthDateLayout)
	warnings := make([]string, 0)

	// 1) 投资分析账户：持仓市值 + 现金净额，统一折算 CNY。
	iaByID := make(map[string]IAAccountRow, len(in.IAAccounts))
	for _, a := range in.IAAccounts {
		iaByID[a.ID] = a
	}
	posByAcct := make(map[string][]IAPositionAgg)
	for _, p := range in.IAPositions {
		posByAcct[p.AccountID] = append(posByAcct[p.AccountID], p)
	}
	cashByAcct := make(map[string][]IACashAgg)
	for _, c := range in.IACash {
		cashByAcct[c.AccountID] = append(cashByAcct[c.AccountID], c)
	}
	iaValues := make(map[string]float64, len(in.IAAccounts))
	iaAcctItems := make([]WealthInvestmentAccount, 0, len(in.IAAccounts))
	var invTotal, invCost, invCash, invPnL float64
	for _, acct := range in.IAAccounts {
		item := WealthInvestmentAccount{
			AccountID: acct.ID, AccountName: acct.Name, AccountType: acct.Type, Currency: acct.Currency,
		}
		acctWarnings := make([]string, 0)
		valueCNY, costCNY, cashCNY := 0.0, 0.0, 0.0
		for _, p := range posByAcct[acct.ID] {
			rate, ok := iaRateToCNY(in.IAFx, p.Currency)
			if !ok {
				w := "投资账户「" + acct.Name + "」缺少 " + strings.ToUpper(p.Currency) + "->CNY 汇率，未计入持仓市值"
				acctWarnings = appendUnique(acctWarnings, w)
				warnings = appendUnique(warnings, w)
				continue
			}
			valueCNY += p.Value * rate
			costCNY += p.Cost * rate
			item.Positions += p.Count
		}
		for _, c := range cashByAcct[acct.ID] {
			rate, ok := iaRateToCNY(in.IAFx, c.Currency)
			if !ok {
				w := "投资账户「" + acct.Name + "」缺少 " + strings.ToUpper(c.Currency) + "->CNY 汇率，未计入现金余额"
				acctWarnings = appendUnique(acctWarnings, w)
				warnings = appendUnique(warnings, w)
				continue
			}
			cashCNY += c.Balance * rate
		}
		valueCNY = round4(valueCNY)
		costCNY = round4(costCNY)
		cashCNY = round4(cashCNY)
		totalValue := round4(valueCNY + cashCNY)
		pnl := round4(valueCNY - costCNY)
		item.TotalValueCNY = totalValue
		item.CostCNY = costCNY
		item.CashBalanceCNY = cashCNY
		item.UnrealizedPnL = pnl
		item.Warnings = acctWarnings
		iaAcctItems = append(iaAcctItems, item)
		iaValues[acct.ID] = totalValue
		invTotal += totalValue
		invCost += costCNY
		invCash += cashCNY
		invPnL += pnl
	}
	investments := WealthInvestmentSummary{
		TotalValueCNY: round4(invTotal), CostCNY: round4(invCost),
		CashBalanceCNY: round4(invCash), UnrealizedPnL: round4(invPnL),
		Accounts: len(iaAcctItems), Items: iaAcctItems,
	}

	// 2) 资产账户与独立条目：与关联 IA 账户去重，保留对账差异。
	byLiquidity := map[string]float64{}
	byAccountType := map[string]float64{}
	type currencyAgg struct{ native, cny float64 }
	byCurrency := map[string]*currencyAgg{}
	missingFx := map[string]bool{}
	var assetTotal, liabilityTotal, liquidAssets float64

	addCurrency := func(currency string, native, cny float64) {
		ccy := strings.ToUpper(strings.TrimSpace(currency))
		if ccy == "" {
			ccy = "CNY"
		}
		agg := byCurrency[ccy]
		if agg == nil {
			agg = &currencyAgg{}
			byCurrency[ccy] = agg
		}
		agg.native += native
		agg.cny += cny
	}

	recon := WealthReconciliation{Items: make([]WealthReconciliationItem, 0)}
	for _, a := range in.Accounts {
		if !a.IncludeInAssets || a.AccountType == "expense" || a.AccountType == "revenue" {
			continue
		}
		linkedIA := strings.TrimSpace(a.IAAccountID)
		if linkedIA != "" {
			iaValue := iaValues[linkedIA]
			balanceCNY, okFx := assetAmountToCNY(a.Balance, a.Currency, in.AssetFx)
			if !okFx {
				ccy := strings.ToUpper(strings.TrimSpace(a.Currency))
				missingFx[ccy] = true
				warnings = appendUnique(warnings, "资产账户「"+a.Name+"」缺少 "+ccy+"->CNY 汇率，对账按 0 处理")
				balanceCNY = 0
			}
			balanceCNY = round4(balanceCNY)
			item := WealthReconciliationItem{
				AssetAccountID: a.ID, AssetName: a.Name, IAAccountID: linkedIA,
				IAAccountName: iaByID[linkedIA].Name, Currency: a.Currency,
				AssetBalanceCNY: balanceCNY, IAValueCNY: iaValue,
				Difference: round4(balanceCNY - iaValue),
			}
			if _, exists := iaByID[linkedIA]; !exists {
				item.Status = "missing"
				recon.MissingCount++
				recon.LinkedCount++
				recon.Items = append(recon.Items, item)
				warnings = appendUnique(warnings, "资产账户「"+a.Name+"」关联的投资账户 "+linkedIA+" 不存在，已按资产账户余额计入")
				// 关联 IA 账户缺失时回退按普通资产账户计入，避免总财富丢失
			} else {
				if math.Abs(item.Difference) < 0.01 {
					item.Status = "ok"
					recon.MatchedCount++
				} else {
					item.Status = "diff"
					recon.DiffCount++
				}
				recon.LinkedCount++
				recon.Items = append(recon.Items, item)
				continue
			}
		}

		value, okFx := assetAmountToCNY(a.Balance, a.Currency, in.AssetFx)
		if !okFx {
			ccy := strings.ToUpper(strings.TrimSpace(a.Currency))
			missingFx[ccy] = true
			warnings = appendUnique(warnings, "资产账户「"+a.Name+"」缺少 "+ccy+"->CNY 汇率，已从总览跳过")
			continue
		}
		value = round4(value)
		isLiability := a.AccountType == "credit_card" || a.LiquidityClass == "liability"
		if isLiability {
			liabilityTotal += value
		} else {
			assetTotal += value
			if a.LiquidityClass == "liquid" {
				liquidAssets += value
			}
		}
		byLiquidity[a.LiquidityClass] += value
		byAccountType[a.AccountType] += value
		addCurrency(a.Currency, a.Balance, value)
	}

	if in.IncludeStandaloneItems {
		for _, it := range in.Items {
			if !it.IncludeInAssets || it.AccountID != nil || it.ItemType == "renewal" {
				continue
			}
			amount := it.Balance
			if amount == 0 {
				amount = it.Amount
			}
			currency := it.Currency
			if strings.TrimSpace(currency) == "" {
				currency = "CNY"
			}
			value, okFx := assetAmountToCNY(amount, currency, in.AssetFx)
			if !okFx {
				ccy := strings.ToUpper(strings.TrimSpace(currency))
				missingFx[ccy] = true
				warnings = appendUnique(warnings, "独立资产条目「"+it.Name+"」缺少 "+ccy+"->CNY 汇率，已从总览跳过")
				continue
			}
			value = round4(value)
			assetTotal += value
			if it.LiquidityClass == "liquid" {
				liquidAssets += value
			}
			byLiquidity[it.LiquidityClass] += value
			byAccountType[it.ItemType] += value
			addCurrency(currency, amount, value)
		}
	}

	assets := WealthAssetSummary{
		TotalAssets: round4(assetTotal), TotalLiabilities: round4(liabilityTotal),
		NetWorth: round4(assetTotal - liabilityTotal), LiquidAssets: round4(liquidAssets),
		ByLiquidity:   make([]WealthAmountStat, 0, len(byLiquidity)),
		ByAccountType: make([]WealthAmountStat, 0, len(byAccountType)),
		ByCurrency:    make([]WealthCurrencyStat, 0, len(byCurrency)),
		MissingFx:     make([]string, 0, len(missingFx)),
	}
	for key, val := range byLiquidity {
		assets.ByLiquidity = append(assets.ByLiquidity, WealthAmountStat{Key: key, Amount: round4(val)})
	}
	for key, val := range byAccountType {
		assets.ByAccountType = append(assets.ByAccountType, WealthAmountStat{Key: key, Amount: round4(val)})
	}
	for ccy, agg := range byCurrency {
		assets.ByCurrency = append(assets.ByCurrency, WealthCurrencyStat{
			Currency: ccy, Amount: round4(agg.native), InCNY: round4(agg.cny),
		})
	}
	for ccy := range missingFx {
		assets.MissingFx = append(assets.MissingFx, ccy)
	}
	sort.Slice(assets.ByLiquidity, func(i, j int) bool { return assets.ByLiquidity[i].Key < assets.ByLiquidity[j].Key })
	sort.Slice(assets.ByAccountType, func(i, j int) bool { return assets.ByAccountType[i].Key < assets.ByAccountType[j].Key })
	sort.Slice(assets.ByCurrency, func(i, j int) bool { return assets.ByCurrency[i].Currency < assets.ByCurrency[j].Currency })
	sort.Strings(assets.MissingFx)

	// 3) 合并总口径：资产（不含已关联 IA 包装账户）+ 投资市值 + 现金，减去负债。
	combinedAssets := round4(assetTotal + investments.TotalValueCNY)
	combinedLiabilities := round4(liabilityTotal)
	totals := WealthTotals{
		TotalAssets: combinedAssets, TotalLiabilities: combinedLiabilities,
		NetWorth:        round4(combinedAssets - combinedLiabilities),
		LiquidAssets:    round4(liquidAssets + investments.CashBalanceCNY),
		InvestmentValue: investments.TotalValueCNY,
	}

	makeMetric := func(value float64, method string) dataquality.MetricResult {
		if len(warnings) > 0 {
			return dataquality.Partial(value, asOfStr, method, warnings...)
		}
		return dataquality.Available(value, asOfStr, method)
	}
	metrics := map[string]dataquality.MetricResult{
		"asset_total_assets":      makeMetric(assets.TotalAssets, "sum_non_linked_asset_accounts_and_standalone_items_cny"),
		"asset_total_liabilities": makeMetric(assets.TotalLiabilities, "sum_liability_accounts_cny"),
		"asset_net_worth":         makeMetric(assets.NetWorth, "asset_total_assets_minus_liabilities"),
		"investment_value":        makeMetric(investments.TotalValueCNY, "sum_ia_holding_market_value_and_cash_flows_cny"),
		"total_assets":            makeMetric(totals.TotalAssets, "non_linked_assets_plus_investments_cny"),
		"total_net_worth":         makeMetric(totals.NetWorth, "total_assets_minus_total_liabilities"),
		"liquid_assets":           makeMetric(totals.LiquidAssets, "liquid_asset_accounts_and_standalone_items_plus_ia_cash_cny"),
	}
	ordered := []dataquality.MetricResult{
		metrics["asset_total_assets"], metrics["asset_total_liabilities"], metrics["asset_net_worth"],
		metrics["investment_value"], metrics["total_assets"], metrics["total_net_worth"], metrics["liquid_assets"],
	}
	return &OverviewResp{
		AsOf: asOfStr, SubjectID: in.SubjectID, Currency: "CNY",
		Totals: totals, Assets: assets, Investments: investments, Reconciliation: recon,
		Metrics: metrics, DataQuality: dataquality.Aggregate(ordered...),
		Warnings: warnings,
		Method:   "non_linked_asset_overview_plus_ia_positions_and_cash_cny",
	}
}
