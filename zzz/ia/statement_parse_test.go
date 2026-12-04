package ia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseTonghuashunStatement(t *testing.T) {
	text := "成交日期,买卖标志,证券代码,证券名称,成交数量,成交均价,佣金,过户费,印花税,成交金额\n" +
		"2026-12-04 10:01:02,证券买入,000001,平安银行,100,10.500,5.00,0.50,0,1050.00\n" +
		"2026-12-04 11:02:03,银证转账,,,,,,,,1000.00\n"
	rows, err := ParseStatementCSV(text)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, string(TradeBuy), rows[0].Type)
	require.Equal(t, "000001", rows[0].Code)
	require.Equal(t, 100.0, rows[0].Shares)
	require.InDelta(t, 5.5, rows[0].Fee, 1e-9)
	require.Equal(t, 1050.0, rows[0].Amount)
}
