package asset

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/marketdata"
)

var (
	openERAPIURL   = "https://open.er-api.com/v6/latest/USD"
	frankfurterURL = "https://api.frankfurter.app/latest"
	sinaFXURL      = "https://hq.sinajs.cn/list="
)

var sinaFXSymbols = map[string]string{
	"USD": "fx_susdcny",
	"EUR": "fx_seurcny",
	"HKD": "fx_shkdcny",
	"JPY": "fx_sjpycny",
	"GBP": "fx_sgbpcny",
	"AUD": "fx_saudcny",
	"CAD": "fx_scadcny",
	"SGD": "fx_ssgdcny",
	"CHF": "fx_schfcny",
}

// 默认同步币种；实际还会合并账户表和已有汇率中的币种。
var defaultFxCurrencies = []string{"USD", "EUR", "HKD", "JPY", "GBP", "AUD", "CAD", "SGD"}

var fxHTTPClient = newFxHTTPClient()

// newFxHTTPClient 优先 IPv4 建连，避免部分环境 IPv6 路由不可达导致等满超时。
func newFxHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if conn, err := dialer.DialContext(ctx, "tcp4", addr); err == nil {
			return conn, nil
		}
		return dialer.DialContext(ctx, network, addr)
	}
	return &http.Client{Timeout: 15 * time.Second, Transport: transport}
}

type fxQuote struct {
	Currency  string
	RateToCNY float64
	RateDate  string
	Source    string
}

// FxSyncResult 单币种同步结果。
type FxSyncResult struct {
	Currency  string  `json:"currency"`
	RateToCNY float64 `json:"rate_to_cny"`
	RateDate  string  `json:"rate_date"`
	Source    string  `json:"source"`
	Status    string  `json:"status"`
}

type SyncFxRatesReq struct {
	Currencies []string `json:"currencies"`
}

// FxRateStatus 汇率新鲜度。
type FxRateStatus struct {
	Currency  string    `json:"currency"`
	RateToCNY float64   `json:"rate_to_cny"`
	RateDate  time.Time `json:"rate_date"`
	AgeHours  float64   `json:"age_hours"`
	Stale     bool      `json:"stale"`
	Note      string    `json:"note"`
}

// FxRateStatuses 返回各币种最新汇率及是否过期（超过 36 小时视为过期）。
func (s *Service) FxRateStatuses(ctx context.Context) ([]FxRateStatus, error) {
	records, err := s.repo.LatestFxRateRecords(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]FxRateStatus, 0, len(records))
	for _, r := range records {
		age := now.Sub(r.RateDate).Hours()
		out = append(out, FxRateStatus{
			Currency: r.Currency, RateToCNY: r.RateToCNY, RateDate: r.RateDate,
			AgeHours: math.Round(age*10) / 10, Stale: age > 36, Note: r.Note,
		})
	}
	return out, nil
}

// EnsureFxRatesFresh 启动时兜底：常用币种缺失或超过 36 小时未更新则同步。
func (s *Service) EnsureFxRatesFresh(ctx context.Context) error {
	statuses, err := s.FxRateStatuses(ctx)
	if err != nil {
		return err
	}
	byCurrency := make(map[string]FxRateStatus, len(statuses))
	for _, status := range statuses {
		byCurrency[status.Currency] = status
	}
	need := false
	for _, cur := range defaultFxCurrencies {
		status, ok := byCurrency[cur]
		if !ok || status.Stale {
			need = true
			break
		}
	}
	if !need {
		return nil
	}
	results, err := s.SyncFxRates(ctx, nil)
	if err != nil {
		return err
	}
	logger.Info().Int("count", len(results)).Msg("asset: 启动时补同步汇率")
	return nil
}

// SyncFxRates 按共享 marketdata Provider 优先级同步汇率（open-er-api -> sina -> frankfurter），
// 各 Provider 独立熔断与健康统计；前一来源缺少的币种继续由后续来源补齐。
func (s *Service) SyncFxRates(ctx context.Context, currencies []string) ([]FxSyncResult, error) {
	targets, err := s.fxTargets(ctx, currencies)
	if err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return []FxSyncResult{}, nil
	}
	if s.fxProviders == nil {
		s.fxProviders = newFxProviderRegistry()
	}
	fetchers := fxProviderFetchers()
	quotesByCcy := make(map[string]fxQuote)
	failures := make([]string, 0)
	for _, name := range s.fxProviders.Ordered(marketdata.KindFX) {
		if len(quotesByCcy) >= len(targets) {
			break
		}
		missing := make([]string, 0)
		for _, target := range targets {
			if _, ok := quotesByCcy[target]; !ok {
				missing = append(missing, target)
			}
		}
		if len(missing) == 0 {
			break
		}
		fetch, ok := fetchers[name]
		if !ok {
			continue
		}
		var got []fxQuote
		err := s.fxProviders.Execute(ctx, marketdata.KindFX, name, func(c context.Context) error {
			result, ferr := fetch(c, missing)
			if ferr != nil {
				return ferr
			}
			if len(result) == 0 {
				return fmt.Errorf("%s 无可用币种", name)
			}
			got = result
			return nil
		})
		if err != nil {
			failures = append(failures, name+": "+err.Error())
			logger.Warn().Err(err).Str("provider", name).Msg("asset: 汇率源失败，尝试下一个来源")
			continue
		}
		for _, q := range got {
			if _, exists := quotesByCcy[q.Currency]; !exists {
				quotesByCcy[q.Currency] = q
			}
		}
	}
	if len(quotesByCcy) == 0 {
		if len(failures) > 0 {
			return nil, newErrDetail(ErrFxSyncFailed, strings.Join(failures, "; "))
		}
		return []FxSyncResult{}, nil
	}
	quotes := make([]fxQuote, 0, len(quotesByCcy))
	for _, q := range quotesByCcy {
		quotes = append(quotes, q)
	}
	sort.Slice(quotes, func(i, j int) bool { return quotes[i].Currency < quotes[j].Currency })
	results := make([]FxSyncResult, 0, len(quotes))
	for _, q := range quotes {
		if q.RateToCNY <= 0 || math.IsNaN(q.RateToCNY) || math.IsInf(q.RateToCNY, 0) {
			continue
		}
		if err := s.repo.UpsertFxRate(ctx, &UpsertFxRateReq{
			Currency: q.Currency, RateToCNY: q.RateToCNY, RateDate: q.RateDate,
			Note: "auto:" + q.Source,
		}); err != nil {
			return results, err
		}
		results = append(results, FxSyncResult{
			Currency: q.Currency, RateToCNY: q.RateToCNY, RateDate: q.RateDate,
			Source: q.Source, Status: "updated",
		})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Currency < results[j].Currency })
	return results, nil
}

// fxTargets 合并显式币种、账户币种和默认币种。
func (s *Service) fxTargets(ctx context.Context, currencies []string) ([]string, error) {
	seen := map[string]bool{"CNY": true}
	out := make([]string, 0, len(defaultFxCurrencies))
	add := func(raw string) {
		cur := strings.ToUpper(strings.TrimSpace(raw))
		if len(cur) < 2 || len(cur) > 8 || seen[cur] {
			return
		}
		for _, r := range cur {
			if r < 'A' || r > 'Z' {
				return
			}
		}
		seen[cur] = true
		out = append(out, cur)
	}
	for _, cur := range currencies {
		add(cur)
	}
	accountCurrencies, err := s.repo.AccountCurrencies(ctx)
	if err != nil {
		return nil, err
	}
	for _, cur := range accountCurrencies {
		add(cur)
	}
	for _, cur := range defaultFxCurrencies {
		add(cur)
	}
	sort.Strings(out)
	return out, nil
}

type openERResponse struct {
	Result             string             `json:"result"`
	TimeLastUpdateUnix int64              `json:"time_last_update_unix"`
	Rates              map[string]float64 `json:"rates"`
}

func fetchOpenERQuotes(ctx context.Context, targets []string) ([]fxQuote, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, openERAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "go-backend-core/asset-fx-sync")
	resp, err := fxHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open.er-api HTTP %d", resp.StatusCode)
	}
	var payload openERResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return parseOpenERQuotes(payload, targets)
}

func parseOpenERQuotes(payload openERResponse, targets []string) ([]fxQuote, error) {
	if payload.Result != "" && payload.Result != "success" {
		return nil, fmt.Errorf("open.er-api result=%s", payload.Result)
	}
	cnyPerUSD := payload.Rates["CNY"]
	if cnyPerUSD <= 0 {
		return nil, fmt.Errorf("open.er-api 缺少 CNY 汇率")
	}
	date := time.Now().UTC().Format("2006-01-02")
	if payload.TimeLastUpdateUnix > 0 {
		date = time.Unix(payload.TimeLastUpdateUnix, 0).UTC().Format("2006-01-02")
	}
	quotes := make([]fxQuote, 0, len(targets))
	for _, cur := range targets {
		var rate float64
		if cur == "USD" {
			rate = cnyPerUSD
		} else {
			unit := payload.Rates[cur]
			if unit <= 0 {
				continue
			}
			rate = cnyPerUSD / unit
		}
		quotes = append(quotes, fxQuote{
			Currency: cur, RateToCNY: roundN(rate, 8), RateDate: date, Source: "open.er-api.com",
		})
	}
	if len(quotes) == 0 {
		return nil, fmt.Errorf("open.er-api 无可用币种")
	}
	return quotes, nil
}

type frankfurterResponse struct {
	Base  string             `json:"base"`
	Date  string             `json:"date"`
	Rates map[string]float64 `json:"rates"`
}

func fetchFrankfurterQuotes(ctx context.Context, targets []string) ([]fxQuote, error) {
	to := make([]string, 0, len(targets))
	for _, cur := range targets {
		if cur != "USD" && cur != "CNY" {
			to = append(to, cur)
		}
	}
	to = append(to, "CNY")
	q := url.Values{}
	q.Set("from", "USD")
	q.Set("to", strings.Join(to, ","))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, frankfurterURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "go-backend-core/asset-fx-sync")
	resp, err := fxHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("frankfurter HTTP %d", resp.StatusCode)
	}
	var payload frankfurterResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return parseFrankfurterQuotes(payload, targets)
}

func parseFrankfurterQuotes(payload frankfurterResponse, targets []string) ([]fxQuote, error) {
	cnyPerUSD := payload.Rates["CNY"]
	if cnyPerUSD <= 0 {
		return nil, fmt.Errorf("frankfurter 缺少 CNY 汇率")
	}
	date := payload.Date
	if date == "" {
		date = time.Now().UTC().Format("2006-01-02")
	}
	quotes := make([]fxQuote, 0, len(targets))
	for _, cur := range targets {
		var rate float64
		if cur == "USD" {
			rate = cnyPerUSD
		} else {
			unit := payload.Rates[cur]
			if unit <= 0 {
				continue
			}
			rate = cnyPerUSD / unit
		}
		quotes = append(quotes, fxQuote{
			Currency: cur, RateToCNY: roundN(rate, 8), RateDate: date, Source: "frankfurter.app",
		})
	}
	if len(quotes) == 0 {
		return nil, fmt.Errorf("frankfurter 无可用币种")
	}
	return quotes, nil
}

// fetchSinaQuotes 使用新浪外汇行情作为国内可访问的备用源。
func fetchSinaQuotes(ctx context.Context, targets []string) ([]fxQuote, error) {
	symbols := make([]string, 0, len(targets))
	for _, cur := range targets {
		if symbol, ok := sinaFXSymbols[cur]; ok {
			symbols = append(symbols, symbol)
		}
	}
	if len(symbols) == 0 {
		return nil, fmt.Errorf("新浪外汇不支持目标币种")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sinaFXURL+strings.Join(symbols, ","), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 go-backend-core/asset-fx-sync")
	req.Header.Set("Referer", "https://finance.sina.com.cn/")
	resp, err := fxHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("新浪外汇 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(body)
	if err != nil {
		return nil, fmt.Errorf("新浪外汇编码解析失败")
	}
	return parseSinaQuotes(string(decoded), targets)
}

func parseSinaQuotes(text string, targets []string) ([]fxQuote, error) {
	bySymbol := make(map[string][2]string, len(targets))
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "var hq_str_") {
			continue
		}
		eq := strings.Index(line, "=\"")
		if eq < 0 {
			continue
		}
		name := strings.TrimPrefix(line[:eq], "var hq_str_")
		payload := line[eq+2:]
		if end := strings.Index(payload, "\""); end >= 0 {
			payload = payload[:end]
		}
		parts := strings.Split(payload, ",")
		if len(parts) < 18 {
			continue
		}
		date := strings.TrimSpace(parts[len(parts)-1])
		if _, err := time.ParseInLocation("2006-01-02", date, time.Local); err != nil {
			date = time.Now().Format("2006-01-02")
		}
		bySymbol[name] = [2]string{strings.TrimSpace(parts[1]), date}
	}
	quotes := make([]fxQuote, 0, len(targets))
	for _, cur := range targets {
		symbol, ok := sinaFXSymbols[cur]
		if !ok {
			continue
		}
		pair, ok := bySymbol[symbol]
		if !ok {
			continue
		}
		var rate float64
		if _, err := fmt.Sscanf(pair[0], "%f", &rate); err != nil || rate <= 0 {
			continue
		}
		quotes = append(quotes, fxQuote{
			Currency: cur, RateToCNY: roundN(rate, 8), RateDate: pair[1], Source: "hq.sinajs.cn",
		})
	}
	if len(quotes) == 0 {
		return nil, fmt.Errorf("新浪外汇无可用币种")
	}
	return quotes, nil
}

func roundN(value float64, n int) float64 {
	pow := math.Pow(10, float64(n))
	return math.Round(value*pow) / pow
}
