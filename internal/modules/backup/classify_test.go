package backup

import "testing"

func TestClassifyTableCoversDomainModules(t *testing.T) {
	cases := map[string]string{
		"zzz_retirement_plan":           "asset",
		"zzz_goal":                      "asset",
		"zzz_budget_group":              "asset",
		"zzz_rebalance_profile":         "asset",
		"zzz_finance_health_dismissal":  "asset",
		"zzz_wellness_profile":          "wellness",
		"zzz_webhook_configs":           "webhook",
		"zzz_observability_alert_state": "ops",
		"zzz_servicenav_item":           "ops",
		"zzz_integration_action_logs":   "integration",
		"zzz_asset_account":             "asset",
		"users":                         "auth",
		"_migrations":                   "system",
	}
	for table, want := range cases {
		if got := classifyTable(table); got != want {
			t.Errorf("classifyTable(%s)=%s want %s", table, got, want)
		}
	}
}
