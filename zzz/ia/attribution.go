package ia

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

// Attribution 期间绩效归因：拆分投入/取出、分红、已实现、未实现、FX、费用、税与残差。
func (s *Service) Attribution(ctx context.Context, req *AnalyticsReq) (*AttributionResp, error) {
	if req == nil {
		req = &AnalyticsReq{}
	}
	end := req.End
	start := req.Start
	if end == "" {
		end = todayStr()
	}
	if start == "" {
		t, _ := time.ParseInLocation(dateLayout, end, time.Local)
		start = t.AddDate(-1, 0, 1).Format(dateLayout)
	}
	if !isDateStr(start) || !isDateStr(end) || start > end {
		return nil, NewIAError(ErrInvalidDate)
	}

	returns, err := s.ReturnsAnalytics(ctx, &AnalyticsReq{AccountID: req.AccountID, Start: start, End: end})
	if err != nil {
		return nil, err
	}

	startSnap, err := s.repo.LatestFullSnapshotBefore(ctx, req.AccountID, returns.StartDate)
	if err != nil {
		return nil, err
	}
	endSnap, err := s.repo.LatestFullSnapshotBefore(ctx, req.AccountID, addDays(end, 1))
	if err != nil {
		return nil, err
	}
	exposureStartDate := returns.StartDate
	if startSnap != nil && startSnap.SnapDate != "" {
		exposureStartDate = startSnap.SnapDate
	}
	exposureEndDate := returns.EndDate
	if endSnap != nil && endSnap.SnapDate != "" {
		exposureEndDate = endSnap.SnapDate
	}
	startRates, err := s.repo.FxRatesAsOf(ctx, exposureStartDate)
	if err != nil {
		return nil, err
	}
	endRates, err := s.repo.FxRatesAsOf(ctx, exposureEndDate)
	if err != nil {
		return nil, err
	}

	baseWarnings := make([]string, 0)
	componentWarnings := make([]string, 0)
	fxWarnings := make([]string, 0)
	startPositions := make(map[string]float64)
	endPositions := make(map[string]float64)

	if startSnap != nil {
		if strings.TrimSpace(startSnap.ByCurrency) != "" {
			if err := json.Unmarshal([]byte(startSnap.ByCurrency), &startPositions); err != nil {
				baseWarnings = append(baseWarnings, "起始快照分币种持仓解析失败，起始持仓敞口按 0 处理")
				startPositions = make(map[string]float64)
			}
		}
		if len(startPositions) == 0 && startSnap.TotalValue != 0 {
			baseWarnings = append(baseWarnings, "起始快照缺少分币种持仓数据，起始持仓敞口按 0 处理")
		}
	} else {
		baseWarnings = append(baseWarnings, "起始日无快照，起始持仓与现金敞口按 0 处理")
	}

	priceFallbackCount := 0
	if endSnap != nil {
		if strings.TrimSpace(endSnap.ByCurrency) != "" {
			if err := json.Unmarshal([]byte(endSnap.ByCurrency), &endPositions); err != nil {
				baseWarnings = append(baseWarnings, "结束快照分币种持仓解析失败，结束持仓敞口改用当前持仓市值估算")
				endPositions = make(map[string]float64)
			}
		}
		if len(endPositions) == 0 && endSnap.TotalValue != 0 {
			baseWarnings = append(baseWarnings, "结束快照缺少分币种持仓数据，结束持仓敞口改用当前持仓市值估算")
		}
	} else {
		baseWarnings = append(baseWarnings, "结束日无快照，结束持仓敞口按当前持仓市值估算")
	}
	if len(endPositions) == 0 {
		positions, perr := s.repo.ListPositions(ctx, &ListPositionsReq{AccountID: req.AccountID, Status: "holding"})
		if perr != nil {
			return nil, perr
		}
		for i := range positions {
			p := &positions[i]
			price := p.LastPrice
			if price <= 0 {
				priceFallbackCount++
				price = p.AvgCost
			}
			ccy := normalizeCurrency(p.Currency)
			endPositions[ccy] += price * p.Shares
		}
	}
	if priceFallbackCount > 0 {
		baseWarnings = append(baseWarnings, fmt.Sprintf("%d 只持仓缺少最新价，结束持仓敞口已使用持仓成本估值", priceFallbackCount))
	}

	// 现金敞口与期间外部资金流：现金按现金流累计（与原 CashBalances 口径一致）
	allFlows, err := s.repo.ListCashFlowsRange(ctx, req.AccountID, "", end)
	if err != nil {
		return nil, err
	}
	startCash := make(map[string]float64)
	endCash := make(map[string]float64)
	periodCash := make(map[string]float64)
	depositsLocal := make(map[string]float64)
	withdrawalsLocal := make(map[string]float64)
	transfersNetLocal := make(map[string]float64)
	transferCount := 0
	for _, f := range allFlows {
		ccy := normalizeCurrency(f.Currency)
		sign := -1.0
		switch f.FlowType {
		case string(CashFlowDepositIn), string(CashFlowTransferIn):
			sign = 1
		}
		if f.Date < start {
			startCash[ccy] += sign * f.Amount
			continue
		}
		if f.Date > end {
			continue
		}
		periodCash[ccy] += sign * f.Amount
		switch f.FlowType {
		case string(CashFlowDepositIn):
			depositsLocal[ccy] += f.Amount
		case string(CashFlowWithdrawOut):
			withdrawalsLocal[ccy] += f.Amount
		case string(CashFlowTransferIn):
			transfersNetLocal[ccy] += f.Amount
			transferCount++
		case string(CashFlowTransferOut):
			transfersNetLocal[ccy] -= f.Amount
			transferCount++
		}
	}
	for ccy, net := range periodCash {
		endCash[ccy] = startCash[ccy] + net
	}

	// 期间交易税费、分红与已实现（原币）
	periodTxs, err := s.repo.ListPeriodTransactions(ctx, req.AccountID, start, end)
	if err != nil {
		return nil, err
	}
	dividendsLocal := make(map[string]float64)
	feesLocal := make(map[string]float64)
	taxesLocal := make(map[string]float64)
	for _, t := range periodTxs {
		ccy := normalizeCurrency(t.Currency)
		if t.TradeType == string(TradeDividendCash) {
			dividendsLocal[ccy] += t.Amount
		}
		feesLocal[ccy] += t.Fee
		taxesLocal[ccy] += t.Tax
	}
	periodRealized, err := s.repo.ListPeriodRealizedGross(ctx, req.AccountID, start, end)
	if err != nil {
		return nil, err
	}
	realizedLocal := make(map[string]float64)
	for _, r := range periodRealized {
		realizedLocal[normalizeCurrency(r.Currency)] += r.GrossPnL
	}
	periodFees, err := s.repo.ListPeriodFees(ctx, req.AccountID, start, end)
	if err != nil {
		return nil, err
	}
	for _, f := range periodFees {
		feesLocal[normalizeCurrency(f.Currency)] += f.Amount
	}

	ccySet := make(map[string]bool)
	maps := []map[string]float64{
		startPositions, endPositions, startCash, endCash,
		depositsLocal, withdrawalsLocal, transfersNetLocal,
		dividendsLocal, realizedLocal, feesLocal, taxesLocal,
	}
	for _, m := range maps {
		for ccy, value := range m {
			if value != 0 {
				ccySet[ccy] = true
			}
		}
	}
	if len(ccySet) == 0 {
		ccySet["CNY"] = true
	}
	currencies := make([]string, 0, len(ccySet))
	for ccy := range ccySet {
		currencies = append(currencies, ccy)
	}
	sort.Strings(currencies)

	var components AttributionComponents
	currencyDetails := make([]CurrencyAttribution, 0, len(currencies))
	depositsCNY, withdrawalsCNY, transfersCNY, netExternalCNY := 0.0, 0.0, 0.0, 0.0
	for _, ccy := range currencies {
		startRate, endRate, rateWarnings, fallback := resolveCurrencyFx(ccy, startRates, endRates)
		if len(rateWarnings) > 0 {
			fxWarnings = append(fxWarnings, rateWarnings...)
			if fallback {
				componentWarnings = append(componentWarnings, rateWarnings...)
			}
		}
		in := attributionCurrencyInput{
			Currency:      ccy,
			StartPosition: startPositions[ccy], EndPosition: endPositions[ccy],
			StartCash: startCash[ccy], EndCash: endCash[ccy],
			DepositsLocal: depositsLocal[ccy], WithdrawalsLocal: withdrawalsLocal[ccy],
			TransfersNet:   transfersNetLocal[ccy],
			DividendsLocal: dividendsLocal[ccy], RealizedLocal: realizedLocal[ccy],
			FeesLocal: feesLocal[ccy], TaxesLocal: taxesLocal[ccy],
			StartRate: startRate, EndRate: endRate,
		}
		res := computeCurrencyAttribution(in)
		components.Dividends += res.DividendsCNY
		components.Realized += res.RealizedCNY
		components.Unrealized += res.UnrealizedCNY
		components.FX += res.FXImpactCNY
		components.Fees += res.FeesCNY
		components.Taxes += res.TaxesCNY
		depositsCNY += in.DepositsLocal * endRate
		withdrawalsCNY += in.WithdrawalsLocal * endRate
		transfersCNY += in.TransfersNet * endRate
		netExternalCNY += res.NetFlowLocal * endRate
		currencyDetails = append(currencyDetails, CurrencyAttribution{
			Currency:           ccy,
			StartExposureLocal: round4(res.StartExposureLocal), EndExposureLocal: round4(res.EndExposureLocal),
			NetExternalFlowLocal: round4(res.NetFlowLocal), LocalGain: round4(res.LocalGain),
			StartFxRate: startRate, EndFxRate: endRate, GainCNY: round4(res.GainCNY),
			DividendsCNY: round4(res.DividendsCNY), RealizedCNY: round4(res.RealizedCNY),
			UnrealizedCNY: round4(res.UnrealizedCNY), FXImpactCNY: round4(res.FXImpactCNY),
			FeesCNY: round4(res.FeesCNY), TaxesCNY: round4(res.TaxesCNY),
		})
	}

	depositsCNY = round4(depositsCNY)
	withdrawalsCNY = round4(withdrawalsCNY)
	transfersCNY = round4(transfersCNY)
	netExternalCNY = round4(netExternalCNY)
	totalPnL := round4(returns.EndValue - returns.StartValue - netExternalCNY)
	comp := AttributionComponents{
		Dividends: round4(components.Dividends), Realized: round4(components.Realized),
		Unrealized: round4(components.Unrealized), FX: round4(components.FX),
		Fees: round4(components.Fees), Taxes: round4(components.Taxes),
	}
	sumBeforeResidual := round4(comp.Dividends + comp.Realized + comp.Unrealized + comp.FX + comp.Fees + comp.Taxes)
	comp.Residual = round4(totalPnL - sumBeforeResidual)
	tolerance := attributionResidualTolerance(returns.StartValue)
	residualExceeded := abs(comp.Residual) > tolerance

	transferWarning := ""
	if transferCount > 0 {
		transferWarning = fmt.Sprintf("期间存在 %d 笔账户划转，净划转已计入外部资金流，单账户口径与全局口径可能略有差异", transferCount)
	}
	residualWarning := ""
	if residualExceeded {
		residualWarning = fmt.Sprintf("归因残差 %.4f CNY 超过容差 %.4f CNY，可能存在缺失行情/汇率、费用/税记录或现金流口径差异", comp.Residual, tolerance)
	}

	asOf := returns.EndDate
	metrics := make(map[string]dataquality.MetricResult)
	ordered := make([]dataquality.MetricResult, 0, 11)
	addMetric := func(key string, value float64, method string, warnings ...string) {
		metric := dataquality.Available(value, asOf, method).WithWarnings(warnings...)
		metrics[key] = metric
		ordered = append(ordered, metric)
	}
	totalWarnings := append([]string{}, baseWarnings...)
	totalWarnings = append(totalWarnings, componentWarnings...)
	totalWarnings = append(totalWarnings, returns.Warnings...)
	if transferWarning != "" {
		totalWarnings = append(totalWarnings, transferWarning)
	}
	if residualWarning != "" {
		totalWarnings = append(totalWarnings, residualWarning)
	}
	addMetric("total_pnl", totalPnL, "end_value_cny - start_value_cny - net_external_flow_cny", totalWarnings...)
	addMetric("deposits", depositsCNY, "sum_deposit_cash_flows_cny_at_end_fx", componentWarnings...)
	addMetric("withdrawals", withdrawalsCNY, "sum_withdraw_cash_flows_cny_at_end_fx", componentWarnings...)
	addMetric("transfers_net", transfersCNY, "net_transfer_cash_flows_cny_at_end_fx", componentWarnings...)
	netWarnings := append([]string{}, componentWarnings...)
	if transferWarning != "" {
		netWarnings = append(netWarnings, transferWarning)
	}
	addMetric("net_external_flow", netExternalCNY, "deposits_minus_withdrawals_plus_net_transfers", netWarnings...)
	addMetric("dividends", comp.Dividends, "sum_cash_dividend_gross_cny_at_end_fx (taxes separate)", componentWarnings...)
	addMetric("realized", comp.Realized, "sum_realized_pnl_gross_cny_at_end_fx (sell fees/taxes separate)", componentWarnings...)
	unrealizedWarnings := append([]string{}, baseWarnings...)
	unrealizedWarnings = append(unrealizedWarnings, componentWarnings...)
	if transferWarning != "" {
		unrealizedWarnings = append(unrealizedWarnings, transferWarning)
	}
	addMetric("unrealized", comp.Unrealized, "local_gain_minus_dividends_realized_plus_fees_taxes_at_end_fx", unrealizedWarnings...)
	fxAllWarnings := append([]string{}, baseWarnings...)
	fxAllWarnings = append(fxAllWarnings, fxWarnings...)
	addMetric("fx", comp.FX, "sum_opening_currency_exposure_local_times_end_fx_minus_start_fx", fxAllWarnings...)
	addMetric("fees", comp.Fees, "negative_sum_period_trade_fees_and_standalone_fees_cny_at_end_fx", componentWarnings...)
	addMetric("taxes", comp.Taxes, "negative_sum_period_transaction_taxes_cny_at_end_fx", componentWarnings...)
	residualWarnings := make([]string, 0)
	if residualWarning != "" {
		residualWarnings = append(residualWarnings, residualWarning)
	}
	addMetric("residual", comp.Residual, "total_pnl_cny_minus_sum_components_before_residual", residualWarnings...)

	return &AttributionResp{
		Scope: returns.Scope, StartDate: returns.StartDate, EndDate: returns.EndDate,
		ExposureStartDate: exposureStartDate, ExposureEndDate: exposureEndDate,
		BaseCurrency:  "CNY",
		StartValueCNY: round4(returns.StartValue), EndValueCNY: round4(returns.EndValue),
		DepositsCNY: depositsCNY, WithdrawalsCNY: withdrawalsCNY, TransfersNetCNY: transfersCNY,
		NetExternalFlowCNY: netExternalCNY, TotalPnL: totalPnL, Components: comp,
		Currencies: currencyDetails, Metrics: metrics,
		ResidualTolerance: tolerance, ResidualExceeded: residualExceeded,
		DataQuality: dataquality.Aggregate(ordered...), Warnings: dataquality.CollectWarnings(ordered...),
		AsOf: asOf, Method: "multi_currency_exposure_attribution_v1",
		Note: "未实现/其他市值变动按本地总损益扣减分红、已实现并加回费用、税后的余额计算，包含价格变动、利息、费用资本化与未单列项目；分项与残差均可加总到 total_pnl_cny。",
	}, nil
}
