package dataquality

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMetricConstructors(t *testing.T) {
	good := Available(0.12, "2026-12-16", "simple_period_return")
	require.Equal(t, StatusGood, good.DataQuality)
	require.NotNil(t, good.Value)
	require.Equal(t, 0.12, *good.Value)
	require.Equal(t, []string{}, good.Warnings)
	require.Empty(t, good.NAReason)

	na := Unavailable("2026-12-16", "xirr", "现金流不足")
	require.Equal(t, StatusUnavailable, na.DataQuality)
	require.Nil(t, na.Value)
	require.True(t, na.IsNA())
	require.Equal(t, "现金流不足", na.NAReason)

	raw, err := json.Marshal(na)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Nil(t, decoded["value"])
	require.Contains(t, decoded, "value")
	require.Equal(t, "现金流不足", decoded["na_reason"])
	require.Equal(t, "xirr", decoded["method"])
	require.Equal(t, "2026-12-16", decoded["as_of"])

	warned := good.WithWarning("结束日无快照，使用当前市值").WithWarning("结束日无快照，使用当前市值")
	require.Equal(t, StatusPartial, warned.DataQuality)
	require.Equal(t, []string{"结束日无快照，使用当前市值"}, warned.Warnings)
	require.Equal(t, StatusGood, good.DataQuality, "原指标不应被修改")

	stale := good.WithStale("最新快照超过 7 天")
	require.Equal(t, StatusStale, stale.DataQuality)
	require.NotNil(t, stale.Value)
}

func TestAggregateAndCollectWarnings(t *testing.T) {
	good := Available(1, "d", "m")
	partial := Partial(2, "d", "m", "w1")
	stale := Stale(3, "d", "m", "w2")
	na := Unavailable("d", "m", "数据不足")

	require.Equal(t, StatusUnavailable, Aggregate())
	require.Equal(t, StatusUnavailable, Aggregate(na))
	require.Equal(t, StatusGood, Aggregate(good))
	require.Equal(t, StatusPartial, Aggregate(good, na))
	require.Equal(t, StatusStale, Aggregate(good, partial, stale))
	require.Equal(t, StatusPartial, Aggregate(good, partial))
	require.Equal(t, []string{"w1", "w2"}, CollectWarnings(partial, stale, Partial(0, "d", "m", "w1")))
	require.Equal(t, "unavailable", WorstStatus(good, na))
	require.Equal(t, "good", WorstStatus(good))
}
