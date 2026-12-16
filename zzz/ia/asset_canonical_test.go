package ia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInferAssetCanonicalFields(t *testing.T) {
	require.Equal(t, "600519.SH", inferCanonicalTicker("600519", "CN-SH"))
	require.Equal(t, "000001.SZ", inferCanonicalTicker("000001", "CN-SZ"))
	require.Equal(t, "00700.HK", inferCanonicalTicker("00700", "HK"))
	require.Equal(t, "AAPL.US", inferCanonicalTicker("aapl", "US"))
	require.Equal(t, "XSHG", inferMIC("CN-SH"))
	require.Equal(t, "XSHE", inferMIC("CN-SZ"))
	require.Equal(t, "XHKG", inferMIC("HK"))
	require.Equal(t, "", inferMIC("US"))
	require.Equal(t, "equity", inferAssetClass("stock"))
	require.Equal(t, "etf", inferAssetClass("etf"))
	require.Equal(t, "fund", inferAssetClass("fund"))
	require.Equal(t, "cash", inferAssetClass("deposit"))
	require.Equal(t, "fixed_income", inferAssetClass("wealth"))
	require.Equal(t, "CN", inferRegion("CN-SH"))
	require.Equal(t, "US", inferRegion("US"))
}

func TestNormalizeCreateAssetCanonical(t *testing.T) {
	req := &CreateAssetReq{
		Code: "600519", Name: "贵州茅台", AssetType: "stock", Market: "CN-SH",
		ProviderSymbols: map[string]string{" EastMoney ": " 1.600519 ", "tencent": "", "FUND": "600519"},
	}
	normalizeCreateAssetCanonical(req)
	require.Equal(t, "600519.SH", req.CanonicalTicker)
	require.Equal(t, "XSHG", req.MIC)
	require.Equal(t, "equity", req.AssetClass)
	require.Equal(t, "CN", req.Region)
	require.Equal(t, map[string]string{"eastmoney": "1.600519", "fund": "600519"}, req.ProviderSymbols)

	custom := &CreateAssetReq{
		Code: "AAPL", Name: "Apple", AssetType: "stock", Market: "US",
		CanonicalTicker: "NASDAQ:AAPL", MIC: "XNAS", AssetClass: "equity_us", Region: "US",
	}
	normalizeCreateAssetCanonical(custom)
	require.Equal(t, "NASDAQ:AAPL", custom.CanonicalTicker)
	require.Equal(t, "XNAS", custom.MIC)
	require.Equal(t, "equity_us", custom.AssetClass)
}

func TestApplyAssetCanonicalUpdate(t *testing.T) {
	existing := &Asset{
		Code: "600519", AssetType: "stock", Market: "CN-SH",
		CanonicalTicker: "600519.SH", MIC: "XSHG", AssetClass: "equity", Region: "CN",
	}
	newCode := "000001"
	newMarket := "CN-SZ"
	req := &UpdateAssetReq{Code: &newCode, Market: &newMarket}
	applyAssetCanonicalUpdate(existing, req)
	require.NotNil(t, req.CanonicalTicker)
	require.Equal(t, "000001.SZ", *req.CanonicalTicker)
	require.NotNil(t, req.MIC)
	require.Equal(t, "XSHE", *req.MIC)
	require.NotNil(t, req.Region)
	require.Equal(t, "CN", *req.Region)

	// 用户自定义 canonical/MIC 不应被自动派生覆盖
	custom := &Asset{
		Code: "600519", AssetType: "stock", Market: "CN-SH",
		CanonicalTicker: "CUSTOM-TICKER", MIC: "XOFF", AssetClass: "custom", Region: "CN",
	}
	req2 := &UpdateAssetReq{Market: &newMarket}
	applyAssetCanonicalUpdate(custom, req2)
	require.Nil(t, req2.CanonicalTicker)
	require.Nil(t, req2.MIC)
	require.Nil(t, req2.AssetClass)
}

func TestProviderSymbolsJSONRoundTrip(t *testing.T) {
	raw := providerSymbolsJSON(map[string]string{"EastMoney": "1.600519", "tencent": ""})
	require.Equal(t, `{"eastmoney":"1.600519"}`, raw)
	parsed := parseProviderSymbols(raw)
	require.Equal(t, "1.600519", parsed["eastmoney"])
	require.Empty(t, parseProviderSymbols(""))
	require.Empty(t, parseProviderSymbols("not-json"))
}
