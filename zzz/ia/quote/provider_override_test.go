package quote

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProviderSymbolOverrides(t *testing.T) {
	asset := AssetInfo{
		Code: "600519", Market: "CN-SH", AssetType: "stock",
		ProviderSymbols: map[string]string{
			"eastmoney": "1.600519,116.00700",
			"tencent":   "sh600519",
		},
	}
	require.Equal(t, []string{"1.600519", "116.00700"}, providerSymbolCandidates(asset, "eastmoney"))
	require.Equal(t, "sh600519", providerSymbol(asset, "tencent"))
	require.Equal(t, "", providerSymbol(asset, "fund"))

	// 覆盖 symbol 时支持非标准市场
	custom := AssetInfo{
		Code: "X1", Market: "CUSTOM", AssetType: "stock",
		ProviderSymbols: map[string]string{"eastmoney": "105.X1", "tencent": "usX1"},
	}
	require.True(t, NewEastmoneyProvider(nil).Support(custom))
	require.True(t, NewTencentProvider(nil).Support(custom))

	fund := AssetInfo{
		Code: "270042", Market: "CN-SH", AssetType: "fund",
		ProviderSymbols: map[string]string{"fund": "270042"},
	}
	require.True(t, NewFundProvider(nil).Support(fund))
	require.False(t, NewFundProvider(nil).Support(AssetInfo{Code: "600519", Market: "CN-SH", AssetType: "stock"}))
}
