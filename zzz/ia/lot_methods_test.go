package ia

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLotConsumptionOrder(t *testing.T) {
	lots := []*costLot{
		{txID: 1, shares: 10, unitCost: 10},
		{txID: 2, shares: 10, unitCost: 30},
		{txID: 3, shares: 10, unitCost: 20},
	}
	require.Equal(t, []int{0, 1, 2}, lotConsumptionOrder(lots, CostMethodFIFO))
	require.Equal(t, []int{2, 1, 0}, lotConsumptionOrder(lots, CostMethodLIFO))
	// HIFO：最高单位成本优先；相同成本保持最早开仓优先
	require.Equal(t, []int{1, 2, 0}, lotConsumptionOrder(lots, CostMethodHIFO))

	tied := []*costLot{
		{txID: 1, shares: 10, unitCost: 10},
		{txID: 2, shares: 10, unitCost: 10},
	}
	require.Equal(t, []int{0, 1}, lotConsumptionOrder(tied, CostMethodHIFO))
}

func TestApplySplitToLotsPreservesCost(t *testing.T) {
	lots := []*costLot{newCostLot(1, 100, 1000, time.Now())}
	applySplitToLots(lots, 2)
	require.InDelta(t, 200, lots[0].shares, 1e-9)
	require.InDelta(t, 200, lots[0].originalShares, 1e-9)
	require.InDelta(t, 5, lots[0].unitCost, 1e-9)
	require.InDelta(t, 1000, lots[0].originalCost, 1e-9)
	require.InDelta(t, 1000, lots[0].shares*lots[0].unitCost, 1e-6)
}

func TestValidCostMethodsIncludeAllSupported(t *testing.T) {
	for _, method := range []string{"wa", "wac", "fifo", "lifo", "hifo"} {
		require.True(t, validCostMethods[method], "method=%s", method)
	}
	require.False(t, validCostMethods["unknown"])
}

func TestSelectTransferCostByMethod(t *testing.T) {
	lots := []Lot{
		{RemainingShares: 100, UnitCost: 10},
		{RemainingShares: 100, UnitCost: 30},
		{RemainingShares: 100, UnitCost: 20},
	}
	account := func(method string) *Account { return &Account{CostMethod: method} }
	require.InDelta(t, 2500, selectTransferCost(account("fifo"), 300, 6000, 20, lots, 150), 1e-6)
	require.InDelta(t, 3500, selectTransferCost(account("lifo"), 300, 6000, 20, lots, 150), 1e-6)
	require.InDelta(t, 4000, selectTransferCost(account("hifo"), 300, 6000, 20, lots, 150), 1e-6)
	require.InDelta(t, 3000, selectTransferCost(account("wac"), 300, 6000, 20, lots, 150), 1e-6)
	// 批次不足时按平均成本补足剩余份额：前三批共 300 份成本 6000，剩余 100 份×平均成本 20
	require.InDelta(t, 6000+2000, selectTransferCost(account("fifo"), 300, 6000, 20, lots, 400), 1e-6)
}
