package ia

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterAdviceItemsCounts(t *testing.T) {
	items := []TradeAdviceItem{
		{AccountID: "a1", AssetID: "x", Action: string(AdviceBuy)},
		{AccountID: "a1", AssetID: "y", Action: string(AdviceSell)},
		{AccountID: "a1", AssetID: "z", Action: string(AdviceHold)},
		{AccountID: "a2", AssetID: "x", Action: string(AdviceReduce)},
		{AccountID: "a2", AssetID: "y", Action: string(AdviceWatch)},
	}
	filtered := make([]TradeAdviceItem, 0)
	for _, it := range items {
		if it.AccountID == "a1" {
			filtered = append(filtered, it)
		}
	}
	buy, hold, reduce, sell := countAdviceItems(filtered)
	require.Len(t, filtered, 3)
	assert.Equal(t, 1, buy)
	assert.Equal(t, 1, hold)
	assert.Equal(t, 0, reduce)
	assert.Equal(t, 1, sell)
}

func TestApplyInsightMetaPendingAndSuccess(t *testing.T) {
	status, errMsg, schedule, generatedAt := "", "", "", ""
	applyInsightMeta(nil, &status, &errMsg, &schedule, &generatedAt)
	assert.Equal(t, "pending", status)
	assert.Equal(t, InsightSchedule, schedule)
	assert.Empty(t, generatedAt)

	snap := &InsightSnapshot{Status: "success", GeneratedAt: testInsightTime}
	applyInsightMeta(snap, &status, &errMsg, &schedule, &generatedAt)
	assert.Equal(t, "success", status)
	assert.Equal(t, InsightSchedule, schedule)
	assert.NotEmpty(t, generatedAt)
}

var testInsightTime = func() (t time.Time) {
	t, _ = time.Parse(time.RFC3339, "2026-12-17T16:50:00+08:00")
	return t
}()
