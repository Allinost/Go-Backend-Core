package ia

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

// AttributionComponents 期间损益归因拆分（CNY，带符号；fees/taxes 为负值）。
type AttributionComponents struct {
	Dividends  float64 `json:"dividends"`
	Realized   float64 `json:"realized"`
	Unrealized float64 `json:"unrealized"`
	FX         float64 `json:"fx"`
	Fees       float64 `json:"fees"`
	Taxes      float64 `json:"taxes"`
	Residual   float64 `json:"residual"`
}

// CurrencyAttribution 单币种敞口、损益与汇率影响明细。
type CurrencyAttribution struct {
	Currency             string  `json:"currency"`
	StartExposureLocal   float64 `json:"start_exposure_local"`
	EndExposureLocal     float64 `json:"end_exposure_local"`
	NetExternalFlowLocal float64 `json:"net_external_flow_local"`
	LocalGain            float64 `json:"local_gain"`
	StartFxRate          float64 `json:"start_fx_rate"`
	EndFxRate            float64 `json:"end_fx_rate"`
	GainCNY              float64 `json:"gain_cny"`
	DividendsCNY         float64 `json:"dividends_cny"`
	RealizedCNY          float64 `json:"realized_cny"`
	UnrealizedCNY        float64 `json:"unrealized_cny"`
	FXImpactCNY          float64 `json:"fx_impact_cny"`
	FeesCNY              float64 `json:"fees_cny"`
	TaxesCNY             float64 `json:"taxes_cny"`
}

// AttributionResp 绩效归因响应：外部投入/取出与损益拆分、多币种 FX 影响与残差校验。
type AttributionResp struct {
	Scope              string                              `json:"scope"`
	StartDate          string                              `json:"start_date"`
	EndDate            string                              `json:"end_date"`
	ExposureStartDate  string                              `json:"exposure_start_date"`
	ExposureEndDate    string                              `json:"exposure_end_date"`
	BaseCurrency       string                              `json:"base_currency"`
	StartValueCNY      float64                             `json:"start_value_cny"`
	EndValueCNY        float64                             `json:"end_value_cny"`
	DepositsCNY        float64                             `json:"deposits_cny"`
	WithdrawalsCNY     float64                             `json:"withdrawals_cny"`
	TransfersNetCNY    float64                             `json:"transfers_net_cny"`
	NetExternalFlowCNY float64                             `json:"net_external_flow_cny"`
	TotalPnL           float64                             `json:"total_pnl_cny"`
	Components         AttributionComponents               `json:"components"`
	Currencies         []CurrencyAttribution               `json:"currencies"`
	Metrics            map[string]dataquality.MetricResult `json:"metrics"`
	ResidualTolerance  float64                             `json:"residual_tolerance_cny"`
	ResidualExceeded   bool                                `json:"residual_exceeded"`
	DataQuality        string                              `json:"data_quality"`
	Warnings           []string                            `json:"warnings"`
	AsOf               string                              `json:"as_of"`
	Method             string                              `json:"method"`
	Note               string                              `json:"note,omitempty"`
}

type attributionCurrencyInput struct {
	Currency         string
	StartPosition    float64
	EndPosition      float64
	StartCash        float64
	EndCash          float64
	DepositsLocal    float64
	WithdrawalsLocal float64
	TransfersNet     float64
	DividendsLocal   float64
	RealizedLocal    float64
	FeesLocal        float64 // 正数金额，输出时转负
	TaxesLocal       float64 // 正数金额，输出时转负
	StartRate        float64
	EndRate          float64
}

type attributionCurrencyResult struct {
	StartExposureLocal float64
	EndExposureLocal   float64
	NetFlowLocal       float64
	LocalGain          float64
	DividendsCNY       float64
	RealizedCNY        float64
	UnrealizedCNY      float64
	FXImpactCNY        float64
	FeesCNY            float64
	TaxesCNY           float64
	GainCNY            float64
}

// computeCurrencyAttribution 按币种计算本地损益、折算后各分项与 FX 影响。
// 未实现（含利息/市值变动等）按本地总损益扣除已单列的分红、已实现、费用、税后余额计算，
// 从而保证：已单列分项 + 未实现 + FX = 本地总损益 * 期末汇率 + 期初敞口 * 汇率变动。
func computeCurrencyAttribution(in attributionCurrencyInput) attributionCurrencyResult {
	startExposure := in.StartPosition + in.StartCash
	endExposure := in.EndPosition + in.EndCash
	netFlow := in.DepositsLocal - in.WithdrawalsLocal + in.TransfersNet
	localGain := endExposure - startExposure - netFlow
	unrealizedLocal := localGain - in.DividendsLocal - in.RealizedLocal + in.FeesLocal + in.TaxesLocal
	return attributionCurrencyResult{
		StartExposureLocal: startExposure,
		EndExposureLocal:   endExposure,
		NetFlowLocal:       netFlow,
		LocalGain:          localGain,
		DividendsCNY:       in.DividendsLocal * in.EndRate,
		RealizedCNY:        in.RealizedLocal * in.EndRate,
		UnrealizedCNY:      unrealizedLocal * in.EndRate,
		FXImpactCNY:        startExposure * (in.EndRate - in.StartRate),
		FeesCNY:            -in.FeesLocal * in.EndRate,
		TaxesCNY:           -in.TaxesLocal * in.EndRate,
		GainCNY:            localGain*in.EndRate + startExposure*(in.EndRate-in.StartRate),
	}
}

// fxRateToCNY 从 IA 汇率 map 解析 1 单位币种折合 CNY 的汇率；
// 兼容历史数据中的 "CNY->USD" 与标准 "USD->CNY" 两种键（现有 IA 代码均按 CNY/外币 使用）。
func fxRateToCNY(rates map[string]float64, currency string) (float64, bool) {
	currency = normalizeCurrency(currency)
	if currency == "CNY" {
		return 1, true
	}
	for _, key := range []string{"CNY->" + currency, currency + "->CNY"} {
		if rate, ok := rates[key]; ok && rate > 0 {
			return rate, true
		}
	}
	return 0, false
}

func normalizeCurrency(currency string) string {
	if currency == "" {
		return "CNY"
	}
	switch currency {
	case "cny", "CNY":
		return "CNY"
	case "usd", "USD":
		return "USD"
	case "hkd", "HKD":
		return "HKD"
	case "jpy", "JPY":
		return "JPY"
	case "eur", "EUR":
		return "EUR"
	case "gbp", "GBP":
		return "GBP"
	}
	out := make([]byte, len(currency))
	for i := 0; i < len(currency); i++ {
		c := currency[i]
		if c >= 'a' && c <= 'z' {
			c = c - 'a' + 'A'
		}
		out[i] = c
	}
	return string(out)
}

// resolveCurrencyFx 决定币种的期初/期末汇率，缺失时给出可解释警告与折算回退标记。
func resolveCurrencyFx(currency string, startRates, endRates map[string]float64) (startRate, endRate float64, warnings []string, conversionFallback bool) {
	currency = normalizeCurrency(currency)
	if currency == "CNY" {
		return 1, 1, nil, false
	}
	endRate, endOK := fxRateToCNY(endRates, currency)
	startRate, startOK := fxRateToCNY(startRates, currency)
	if !endOK && startOK {
		endRate = startRate
		conversionFallback = true
		warnings = append(warnings, "缺少 "+currency+" 期末汇率，按起始汇率 "+formatRate(startRate)+" 折算")
	}
	if !endOK && !startOK {
		endRate = 1
		conversionFallback = true
		warnings = append(warnings, "缺少 "+currency+" 期初及期末汇率，暂按 1 折算，相关分项仅供参考")
	}
	if !startOK {
		startRate = endRate
		warnings = append(warnings, "缺少 "+currency+" 期初汇率，FX 影响按 0 估算")
	}
	return startRate, endRate, warnings, conversionFallback
}

func formatRate(rate float64) string {
	return strconv.FormatFloat(rate, 'f', 6, 64)
}

func attributionResidualTolerance(startValue float64) float64 {
	tolerance := startValue * 0.001
	if tolerance < 0 {
		tolerance = -tolerance
	}
	if tolerance < 1.0 {
		tolerance = 1.0
	}
	return round4(tolerance)
}
