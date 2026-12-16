package asset

import (
	"testing"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
	"github.com/stretchr/testify/require"
)

func TestReconciliationQualityNoLinkedAccounts(t *testing.T) {
	resp := &ReconciliationResp{Items: []ReconciliationItem{}, UnlinkedIAAccounts: []string{"IA 账户"}}
	metrics, quality, warnings := reconciliationQuality(resp, "2026-12-16")
	require.Equal(t, dataquality.StatusUnavailable, quality)
	require.Nil(t, metrics["difference"].Value)
	require.Contains(t, metrics["difference"].NAReason, "没有关联的投资分析账户")
	require.Equal(t, dataquality.StatusUnavailable, metrics["asset_total"].DataQuality)
	require.NotEmpty(t, warnings)
}

func TestReconciliationQualityDiffAndMissing(t *testing.T) {
	resp := &ReconciliationResp{
		LinkedCount: 3, MatchedCount: 2, DiffCount: 1, MissingCount: 1,
		AssetTotal: 1500, IATotal: 1450,
	}
	metrics, quality, warnings := reconciliationQuality(resp, "2026-12-16")
	require.Equal(t, dataquality.StatusPartial, quality)
	require.NotNil(t, metrics["difference"].Value)
	require.Equal(t, 50.0, *metrics["difference"].Value)
	require.Equal(t, dataquality.StatusPartial, metrics["difference"].DataQuality)
	require.Equal(t, dataquality.StatusPartial, metrics["asset_total"].DataQuality)
	require.Contains(t, warnings, "存在 1 个资产账户与 IA 估值不一致")
	require.Contains(t, warnings, "存在 1 个缺失 IA 估值的关联账户，对账合计不包含这些账户")

	clean := &ReconciliationResp{LinkedCount: 1, MatchedCount: 1, AssetTotal: 100, IATotal: 100}
	cleanMetrics, cleanQuality, cleanWarnings := reconciliationQuality(clean, "2026-12-16")
	require.Equal(t, dataquality.StatusGood, cleanQuality)
	require.NotNil(t, cleanMetrics["difference"].Value)
	require.Equal(t, 0.0, *cleanMetrics["difference"].Value)
	require.Empty(t, cleanWarnings)
}
