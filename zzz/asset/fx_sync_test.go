package asset

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseOpenERQuotes(t *testing.T) {
	payload := openERResponse{
		Result:             "success",
		TimeLastUpdateUnix: 1700000000,
		Rates: map[string]float64{
			"USD": 1, "CNY": 7, "EUR": 0.9, "JPY": 140, "HKD": 7.8,
		},
	}
	quotes, err := parseOpenERQuotes(payload, []string{"USD", "EUR", "JPY"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, q := range quotes {
		got[q.Currency] = q.RateToCNY
	}
	if got["USD"] != 7 {
		t.Fatalf("USD rate=%v", got["USD"])
	}
	if got["EUR"] != 7.77777778 {
		t.Fatalf("EUR rate=%v", got["EUR"])
	}
	if got["JPY"] != 0.05 {
		t.Fatalf("JPY rate=%v", got["JPY"])
	}
}

func TestParseFrankfurterQuotes(t *testing.T) {
	payload := frankfurterResponse{
		Base: "USD",
		Date: "2026-12-02",
		Rates: map[string]float64{
			"CNY": 7.2, "EUR": 0.9, "HKD": 7.8,
		},
	}
	quotes, err := parseFrankfurterQuotes(payload, []string{"USD", "EUR", "HKD"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, q := range quotes {
		got[q.Currency] = q.RateToCNY
	}
	if got["USD"] != 7.2 {
		t.Fatalf("USD rate=%v", got["USD"])
	}
	if got["EUR"] != 8 {
		t.Fatalf("EUR rate=%v", got["EUR"])
	}
	if got["HKD"] != 0.92307692 {
		t.Fatalf("HKD rate=%v", got["HKD"])
	}
}

func TestParseSinaQuotes(t *testing.T) {
	text := `var hq_str_fx_susdcny="14:18:01,6.6722,6.6724,6.6662,104.0,6.6670,6.6759,6.6655,6.6725,美元人民币,0.0945,0.0063,0.0104,新浪财经,0.0,0.0,,2026-12-08";`
	quotes, err := parseSinaQuotes(text, []string{"USD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].RateToCNY != 6.6722 || quotes[0].RateDate != "2026-12-08" {
		t.Fatalf("quotes=%+v", quotes)
	}
}

func TestSyncFxRatesPostgres(t *testing.T) {
	payload := openERResponse{
		Result:             "success",
		TimeLastUpdateUnix: time.Now().Unix(),
		Rates: map[string]float64{
			"USD": 1, "CNY": 6.674984, "EUR": 0.921906, "HKD": 7.836662,
			"JPY": 150.0, "GBP": 0.8, "AUD": 1.5, "CAD": 1.4, "SGD": 1.3,
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()
	oldURL := openERAPIURL
	openERAPIURL = srv.URL
	defer func() { openERAPIURL = oldURL }()

	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	results, err := svc.SyncFxRates(ctx, []string{"USD", "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) < 2 {
		t.Fatalf("results=%v", results)
	}
	rates, err := svc.ListFxRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rates["USD"] <= 0 || rates["EUR"] <= 0 {
		t.Fatalf("rates=%v", rates)
	}
	if got := roundN(rates["USD"], 4); got != 6.675 {
		t.Fatalf("USD rate=%v", rates["USD"])
	}
	statuses, err := svc.FxRateStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, status := range statuses {
		if status.Currency == "USD" {
			found = true
			if status.Stale {
				t.Fatalf("USD should be fresh: %+v", status)
			}
		}
	}
	if !found {
		t.Fatal("USD status missing")
	}

	// 三个汇率源全部失败：必须返回 ErrFxSyncFailed，并保留上次成功同步的汇率。
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
	}))
	defer badSrv.Close()
	oldSina, oldFrank := sinaFXURL, frankfurterURL
	openERAPIURL = badSrv.URL
	sinaFXURL = badSrv.URL + "/list="
	frankfurterURL = badSrv.URL + "/latest"
	fxHTTPClient = badSrv.Client()
	defer func() {
		openERAPIURL = oldURL
		sinaFXURL = oldSina
		frankfurterURL = oldFrank
		fxHTTPClient = newFxHTTPClient()
	}()
	_, err = svc.SyncFxRates(ctx, []string{"USD", "EUR"})
	if err == nil || !strings.Contains(err.Error(), "汇率同步失败") {
		t.Fatalf("三源全部失败应返回汇率同步失败，实际 err=%v", err)
	}
	ratesAfter, err := svc.ListFxRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if roundN(ratesAfter["USD"], 4) != 6.675 || ratesAfter["EUR"] <= 0 {
		t.Fatalf("同步失败后旧汇率应保留，实际 rates=%v", ratesAfter)
	}
}
