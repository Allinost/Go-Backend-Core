package ia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKlineSecidCandidatesProviderOverride(t *testing.T) {
	// eastmoney 覆盖优先，支持逗号分隔多候选；默认市场 secid 仅在前者失败后回退且去重
	asset := &Asset{
		Code: "600519", Market: "CN-SH",
		ProviderSymbols: map[string]string{"EastMoney": " 1.600519, 116.00700 ,1.600519"},
	}
	require.Equal(t, []string{"1.600519", "116.00700"}, klineSecidCandidates(asset))

	// 自定义 secid 与默认映射不同：覆盖在前，默认映射在后
	asset = &Asset{
		Code: "600519", Market: "CN-SH",
		ProviderSymbols: map[string]string{"eastmoney": "116.00700"},
	}
	require.Equal(t, []string{"116.00700", "1.600519"}, klineSecidCandidates(asset))

	// 非标准市场可通过 provider 覆盖启用 K 线
	custom := &Asset{
		Code: "X1", Market: "CUSTOM",
		ProviderSymbols: map[string]string{"eastmoney": "105.X1"},
	}
	require.Equal(t, []string{"105.X1"}, klineSecidCandidates(custom))

	// 无覆盖时沿用默认市场映射
	require.Equal(t, []string{"0.000001"}, klineSecidCandidates(&Asset{Code: "000001", Market: "CN-SZ"}))
	require.Equal(t, []string{"105.AAPL", "106.AAPL", "107.AAPL"}, klineSecidCandidates(&Asset{Code: "AAPL", Market: "US"}))
	require.Empty(t, klineSecidCandidates(&Asset{Code: "270042", Market: "OTC", AssetType: string(AssetTypeFund)}))
	require.Empty(t, klineSecidCandidates(nil))
}
