package asset

import (
	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
)

// reconciliationQuality 为资产账户与 IA 账户对账结果补充统一指标质量契约。
func reconciliationQuality(resp *ReconciliationResp, asOf string) (map[string]dataquality.MetricResult, string, []string) {
	metrics := make(map[string]dataquality.MetricResult)
	ordered := make([]dataquality.MetricResult, 0, 7)
	add := func(key string, metric dataquality.MetricResult) {
		metrics[key] = metric
		ordered = append(ordered, metric)
	}
	add("linked_count", dataquality.Available(float64(resp.LinkedCount), asOf, "count_linked_asset_accounts"))
	add("matched_count", dataquality.Available(float64(resp.MatchedCount), asOf, "count_balance_matches_ia_value"))
	add("diff_count", dataquality.Available(float64(resp.DiffCount), asOf, "count_balance_diff_from_ia_value"))
	add("missing_count", dataquality.Available(float64(resp.MissingCount), asOf, "count_linked_accounts_missing_ia_overview"))

	warnings := make([]string, 0)
	if len(resp.UnlinkedIAAccounts) > 0 {
		warnings = append(warnings, "存在 "+itoaInt(len(resp.UnlinkedIAAccounts))+" 个未关联资产账户的 IA 账户")
	}
	if resp.LinkedCount == 0 {
		reason := "没有关联的投资分析账户，无法执行资产/投资对账"
		na := func(method string) dataquality.MetricResult {
			return dataquality.Unavailable(asOf, method, reason).WithWarnings(warnings...)
		}
		add("asset_total", na("sum_linked_asset_balances"))
		add("ia_total", na("sum_linked_ia_overview_values"))
		add("difference", na("asset_total_minus_ia_total"))
	} else {
		if resp.MissingCount > 0 {
			warnings = append(warnings, "存在 "+itoaInt(resp.MissingCount)+" 个缺失 IA 估值的关联账户，对账合计不包含这些账户")
		}
		if resp.DiffCount > 0 {
			warnings = append(warnings, "存在 "+itoaInt(resp.DiffCount)+" 个资产账户与 IA 估值不一致")
		}
		assetTotal := dataquality.Available(resp.AssetTotal, asOf, "sum_linked_asset_balances")
		iaTotal := dataquality.Available(resp.IATotal, asOf, "sum_linked_ia_overview_values")
		difference := dataquality.Available(round4(resp.AssetTotal-resp.IATotal), asOf, "asset_total_minus_ia_total")
		if resp.MissingCount > 0 {
			missingWarning := "存在 " + itoaInt(resp.MissingCount) + " 个缺失 IA 估值的关联账户，对账合计不包含这些账户"
			assetTotal = assetTotal.WithWarning(missingWarning)
			iaTotal = iaTotal.WithWarning(missingWarning)
			difference = difference.WithWarning(missingWarning)
		}
		if len(warnings) > 0 {
			difference = difference.WithWarnings(warnings...)
		}
		if resp.DiffCount > 0 {
			diffWarning := "存在 " + itoaInt(resp.DiffCount) + " 个资产账户与 IA 估值不一致"
			difference = difference.WithWarning(diffWarning)
		}
		add("asset_total", assetTotal)
		add("ia_total", iaTotal)
		add("difference", difference)
	}
	dataQuality := dataquality.Aggregate(ordered...)
	if resp.LinkedCount == 0 {
		dataQuality = dataquality.StatusUnavailable
	}
	return metrics, dataQuality, dataquality.CollectWarnings(ordered...)
}

func itoaInt(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	buf := make([]byte, 0, 20)
	for v > 0 {
		buf = append(buf, byte('0'+v%10))
		v /= 10
	}
	if neg {
		buf = append(buf, '-')
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}
