package ia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDateDaysBetween(t *testing.T) {
	require.Equal(t, 10, dateDaysBetween("2026-01-01", "2026-01-11"))
	require.Equal(t, 0, dateDaysBetween("2026-01-11", "2026-01-01"))
	require.Equal(t, 0, dateDaysBetween("bad", "2026-01-01"))
}

func TestBuildDrawdownDetailRecovery(t *testing.T) {
	snaps := []PortfolioSnapshot{
		{SnapDate: "2026-01-01", TotalValue: 100, CashAmount: 0},
		{SnapDate: "2026-01-05", TotalValue: 120, CashAmount: 0},
		{SnapDate: "2026-01-10", TotalValue: 90, CashAmount: 0},
		{SnapDate: "2026-01-15", TotalValue: 110, CashAmount: 0},
		{SnapDate: "2026-01-20", TotalValue: 130, CashAmount: 0},
	}
	values := []float64{100, 120, 90, 110, 130}
	dd := MaxDrawdown(values)
	require.Equal(t, 1, dd.PeakIndex)
	require.Equal(t, 2, dd.TroughIndex)
	detail := buildDrawdownDetail(snaps, dd)
	require.NotNil(t, detail)
	require.Equal(t, "2026-01-05", detail.PeakDate)
	require.Equal(t, 120.0, detail.PeakValue)
	require.Equal(t, "2026-01-10", detail.TroughDate)
	require.Equal(t, 90.0, detail.TroughValue)
	require.Equal(t, 0.25, detail.MaxDrawdown)
	require.Equal(t, 5, detail.DeclineDays)
	require.True(t, detail.Recovered)
	require.Equal(t, "2026-01-20", detail.RecoveryDate)
	require.Equal(t, 10, detail.RecoveryDays)

	// 未恢复的回撤
	partialSnaps := snaps[:4]
	partialDD := MaxDrawdown([]float64{100, 120, 90, 110})
	partialDetail := buildDrawdownDetail(partialSnaps, partialDD)
	require.NotNil(t, partialDetail)
	require.False(t, partialDetail.Recovered)
	require.Empty(t, partialDetail.RecoveryDate)
	require.Zero(t, partialDetail.RecoveryDays)

	// 非法峰谷索引返回 nil
	require.Nil(t, buildDrawdownDetail(nil, dd))
	require.Nil(t, buildDrawdownDetail(snaps, DrawdownPoint{PeakIndex: -1, TroughIndex: -1}))
}
