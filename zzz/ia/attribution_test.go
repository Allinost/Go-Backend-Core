package ia

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestComputeCurrencyAttributionCYN(t *testing.T) {
	res := computeCurrencyAttribution(attributionCurrencyInput{
		Currency:      "CNY",
		StartPosition: 800, StartCash: 200, EndPosition: 1000, EndCash: 200,
		DividendsLocal: 20, RealizedLocal: 50, FeesLocal: 10, TaxesLocal: 5,
		StartRate: 1, EndRate: 1,
	})
	require.InDelta(t, 1000, res.StartExposureLocal, 1e-9)
	require.InDelta(t, 1200, res.EndExposureLocal, 1e-9)
	require.InDelta(t, 200, res.LocalGain, 1e-9)
	require.InDelta(t, 20, res.DividendsCNY, 1e-9)
	require.InDelta(t, 50, res.RealizedCNY, 1e-9)
	require.InDelta(t, -10, res.FeesCNY, 1e-9)
	require.InDelta(t, -5, res.TaxesCNY, 1e-9)
	require.InDelta(t, 145, res.UnrealizedCNY, 1e-9)
	require.InDelta(t, 0, res.FXImpactCNY, 1e-9)
	require.InDelta(t, 200, res.DividendsCNY+res.RealizedCNY+res.UnrealizedCNY+res.FXImpactCNY+res.FeesCNY+res.TaxesCNY, 1e-9)
}

func TestComputeCurrencyAttributionFXSplit(t *testing.T) {
	// 美元敞口：期初 100 USD 汇率 7.0，期末 110 USD 汇率 7.5，无外部流、无分红已实现
	res := computeCurrencyAttribution(attributionCurrencyInput{
		Currency:      "USD",
		StartPosition: 100, EndPosition: 110,
		StartRate: 7.0, EndRate: 7.5,
	})
	require.InDelta(t, 10, res.LocalGain, 1e-9)
	require.InDelta(t, 75, res.UnrealizedCNY, 1e-9) // 10 * 7.5
	require.InDelta(t, 50, res.FXImpactCNY, 1e-9)   // 100 * (7.5 - 7.0)
	require.InDelta(t, 125, res.GainCNY, 1e-9)      // 110*7.5 - 100*7.0
	require.InDelta(t, res.GainCNY, res.DividendsCNY+res.RealizedCNY+res.UnrealizedCNY+res.FXImpactCNY+res.FeesCNY+res.TaxesCNY, 1e-9)
}

func TestFXRateToCNYCompatibility(t *testing.T) {
	rate, ok := fxRateToCNY(map[string]float64{"CNY->USD": 7.16}, "USD")
	require.True(t, ok)
	require.InDelta(t, 7.16, rate, 1e-9)

	rate, ok = fxRateToCNY(map[string]float64{"USD->CNY": 7.25}, "usd")
	require.True(t, ok)
	require.InDelta(t, 7.25, rate, 1e-9)

	rate, ok = fxRateToCNY(nil, "CNY")
	require.True(t, ok)
	require.Equal(t, 1.0, rate)

	_, ok = fxRateToCNY(map[string]float64{"CNY->USD": 7.0}, "JPY")
	require.False(t, ok)
}

func TestResolveCurrencyFxFallbackWarnings(t *testing.T) {
	startRate, endRate, warnings, fallback := resolveCurrencyFx("USD",
		map[string]float64{"CNY->USD": 7.0}, map[string]float64{})
	require.Equal(t, 7.0, startRate)
	require.Equal(t, 7.0, endRate)
	require.True(t, fallback)
	require.NotEmpty(t, warnings)
	require.True(t, strings.Contains(warnings[0], "期末汇率"))

	startRate, endRate, warnings, fallback = resolveCurrencyFx("USD",
		map[string]float64{}, map[string]float64{"CNY->USD": 7.5})
	require.Equal(t, 7.5, startRate)
	require.Equal(t, 7.5, endRate)
	require.False(t, fallback)
	require.NotEmpty(t, warnings)
	require.True(t, strings.Contains(warnings[0], "期初汇率"))

	startRate, endRate, warnings, fallback = resolveCurrencyFx("CNY", nil, nil)
	require.Equal(t, 1.0, startRate)
	require.Equal(t, 1.0, endRate)
	require.Empty(t, warnings)
	require.False(t, fallback)
}

func TestAttributionResidualTolerance(t *testing.T) {
	require.Equal(t, 1.0, attributionResidualTolerance(0))
	require.Equal(t, 1.0, attributionResidualTolerance(500))
	require.Equal(t, 10.0, attributionResidualTolerance(10000))
	require.Equal(t, 1000.0, attributionResidualTolerance(-1000000))
}
