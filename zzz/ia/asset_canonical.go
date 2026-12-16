package ia

import (
	"encoding/json"
	"strings"
)

// inferCanonicalTicker 按市场生成规范化 ticker 约定：
// CN-SH=<code>.SH, CN-SZ=<code>.SZ, HK=<code>.HK, US=<CODE>.US，其余保留原代码。
func inferCanonicalTicker(code, market string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "CN-SH":
		return code + ".SH"
	case "CN-SZ":
		return code + ".SZ"
	case "HK":
		return code + ".HK"
	case "US":
		return strings.ToUpper(code) + ".US"
	default:
		return code
	}
}

// inferMIC 按市场推断 ISO 10383 MIC；美股交易所不确定时留空由用户显式指定。
func inferMIC(market string) string {
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "CN-SH":
		return "XSHG"
	case "CN-SZ":
		return "XSHE"
	case "HK":
		return "XHKG"
	default:
		return ""
	}
}

// inferAssetClass 将 IA 资产类型映射到统一资产分类。
func inferAssetClass(assetType string) string {
	switch strings.ToLower(strings.TrimSpace(assetType)) {
	case "stock":
		return "equity"
	case "etf":
		return "etf"
	case "fund":
		return "fund"
	case "deposit":
		return "cash"
	case "wealth":
		return "fixed_income"
	default:
		return strings.ToLower(strings.TrimSpace(assetType))
	}
}

func inferRegion(market string) string {
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "CN-SH", "CN-SZ":
		return "CN"
	case "HK":
		return "HK"
	case "US":
		return "US"
	default:
		return ""
	}
}

func normalizeProviderSymbols(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		k := strings.ToLower(strings.TrimSpace(key))
		v := strings.TrimSpace(value)
		if k == "" || v == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func providerSymbolsJSON(in map[string]string) string {
	normalized := normalizeProviderSymbols(in)
	if len(normalized) == 0 {
		return "{}"
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func parseProviderSymbols(raw string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]string{}
	}
	return out
}

// normalizeCreateAssetCanonical 为创建标的补齐 canonical ticker/MIC/分类/地区并规范化 provider 映射。
func normalizeCreateAssetCanonical(req *CreateAssetReq) {
	ticker := strings.TrimSpace(req.CanonicalTicker)
	if ticker == "" {
		ticker = inferCanonicalTicker(req.Code, req.Market)
	}
	req.CanonicalTicker = ticker
	mic := strings.ToUpper(strings.TrimSpace(req.MIC))
	if mic == "" {
		mic = inferMIC(req.Market)
	}
	req.MIC = mic
	class := strings.ToLower(strings.TrimSpace(req.AssetClass))
	if class == "" {
		class = inferAssetClass(req.AssetType)
	}
	req.AssetClass = class
	region := strings.ToUpper(strings.TrimSpace(req.Region))
	if region == "" {
		region = inferRegion(req.Market)
	}
	req.Region = region
	req.ProviderSymbols = normalizeProviderSymbols(req.ProviderSymbols)
}

// applyAssetCanonicalUpdate 为更新请求补齐/重算自动派生字段，同时保留用户自定义覆盖值。
func applyAssetCanonicalUpdate(existing *Asset, req *UpdateAssetReq) {
	if existing == nil {
		return
	}
	newCode := existing.Code
	if req.Code != nil {
		newCode = *req.Code
	}
	newMarket := existing.Market
	if req.Market != nil {
		newMarket = *req.Market
	}
	newType := existing.AssetType
	if req.AssetType != nil {
		newType = *req.AssetType
	}
	if req.CanonicalTicker != nil {
		v := strings.TrimSpace(*req.CanonicalTicker)
		req.CanonicalTicker = &v
	} else if existing.CanonicalTicker == "" || existing.CanonicalTicker == inferCanonicalTicker(existing.Code, existing.Market) {
		v := inferCanonicalTicker(newCode, newMarket)
		req.CanonicalTicker = &v
	}
	if req.MIC != nil {
		v := strings.ToUpper(strings.TrimSpace(*req.MIC))
		req.MIC = &v
	} else if existing.MIC == "" || existing.MIC == inferMIC(existing.Market) {
		v := inferMIC(newMarket)
		req.MIC = &v
	}
	if req.AssetClass != nil {
		v := strings.ToLower(strings.TrimSpace(*req.AssetClass))
		req.AssetClass = &v
	} else if existing.AssetClass == "" || existing.AssetClass == inferAssetClass(existing.AssetType) {
		v := inferAssetClass(newType)
		req.AssetClass = &v
	}
	if req.Region != nil {
		v := strings.ToUpper(strings.TrimSpace(*req.Region))
		req.Region = &v
	} else if existing.Region == "" || existing.Region == inferRegion(existing.Market) {
		v := inferRegion(newMarket)
		req.Region = &v
	}
	if req.ProviderSymbols != nil {
		normalized := normalizeProviderSymbols(*req.ProviderSymbols)
		req.ProviderSymbols = &normalized
	}
}
