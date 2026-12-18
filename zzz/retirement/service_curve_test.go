package retirement

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func curvePoints(n int) []engine.MonthPoint {
	pts := make([]engine.MonthPoint, n)
	for i := range pts {
		pts[i] = engine.MonthPoint{Month: fmt.Sprintf("M%03d", i)}
	}
	return pts
}

func newCurveResult() engine.SimulationResult {
	return engine.SimulationResult{
		MonthlyCurve: curvePoints(25),
		ScenarioComparison: []engine.ScenarioResult{
			{ScenarioCode: "base", MonthlyCurve: curvePoints(25)},
			{ScenarioCode: "stress", MonthlyCurve: curvePoints(25)},
		},
	}
}

func TestApplyCurveOptionsSamplingAndPagination(t *testing.T) {
	// 未传选项：保持完整曲线、不写 meta
	base := newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{}))
	require.Len(t, base.MonthlyCurve, 25)
	require.Nil(t, base.CurveMeta)

	// 年采样：保留第 0/12/24 月，共 3 个点；各情景曲线同样采样
	base = newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{CurveSampling: "yearly"}))
	require.Len(t, base.MonthlyCurve, 3)
	require.Equal(t, []string{"M000", "M012", "M024"}, []string{base.MonthlyCurve[0].Month, base.MonthlyCurve[1].Month, base.MonthlyCurve[2].Month})
	require.NotNil(t, base.CurveMeta)
	require.Equal(t, "yearly", base.CurveMeta.Sampling)
	require.Equal(t, 25, base.CurveMeta.OriginalMonths)
	require.Equal(t, 3, base.CurveMeta.SampledMonths)
	require.Equal(t, 1, base.CurveMeta.Page)
	require.Equal(t, 3, base.CurveMeta.PageSize)
	require.Equal(t, 3, base.CurveMeta.ReturnedMonths)
	require.False(t, base.CurveMeta.HasMore)
	require.Len(t, base.ScenarioComparison[0].MonthlyCurve, 3)
	require.Len(t, base.ScenarioComparison[1].MonthlyCurve, 3)
	require.Equal(t, "M012", base.ScenarioComparison[0].MonthlyCurve[1].Month)

	// 年采样 + 分页第 1 页（size=2）：返回 0/12，has_more=true
	base = newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{CurveSampling: "yearly", CurvePage: 1, CurvePageSize: 2}))
	require.Len(t, base.MonthlyCurve, 2)
	require.Equal(t, "M000", base.MonthlyCurve[0].Month)
	require.Equal(t, "M012", base.MonthlyCurve[1].Month)
	require.True(t, base.CurveMeta.HasMore)
	require.Equal(t, 2, base.CurveMeta.ReturnedMonths)

	// 年采样 + 分页第 2 页（size=2）：返回最后一个点 24，has_more=false
	base = newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{CurveSampling: "yearly", CurvePage: 2, CurvePageSize: 2}))
	require.Len(t, base.MonthlyCurve, 1)
	require.Equal(t, "M024", base.MonthlyCurve[0].Month)
	require.False(t, base.CurveMeta.HasMore)

	// 月采样分页第 3 页（size=10）：25 个月返回 5 个点
	base = newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{CurvePage: 3, CurvePageSize: 10}))
	require.Len(t, base.MonthlyCurve, 5)
	require.Equal(t, "M020", base.MonthlyCurve[0].Month)
	require.Equal(t, "monthly", base.CurveMeta.Sampling)
	require.Equal(t, 25, base.CurveMeta.OriginalMonths)
	require.Equal(t, 5, base.CurveMeta.ReturnedMonths)
	require.False(t, base.CurveMeta.HasMore)

	// 超出页码返回空数组且不报错
	base = newCurveResult()
	require.NoError(t, applyCurveOptions(&base, CurveOptions{CurvePage: 99, CurvePageSize: 10}))
	require.Empty(t, base.MonthlyCurve)
	require.Equal(t, 0, base.CurveMeta.ReturnedMonths)
}

func TestApplyCurveOptionsValidation(t *testing.T) {
	res := engine.SimulationResult{MonthlyCurve: curvePoints(2)}
	err := applyCurveOptions(&res, CurveOptions{CurveSampling: "weekly"})
	require.Error(t, err)
	var re *RetirementError
	require.True(t, errors.As(err, &re))
	require.Equal(t, ErrInvalidParams, re.Code)

	require.Error(t, applyCurveOptions(&res, CurveOptions{CurvePage: -1}))
	require.Error(t, applyCurveOptions(&res, CurveOptions{CurvePageSize: 1201}))
}
