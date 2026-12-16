package marketdata

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidCurrency = errors.New("marketdata: 非法币种代码")
	ErrInvalidDate     = errors.New("marketdata: 日期格式应为 YYYY-MM-DD")
	ErrRateNotFound    = errors.New("marketdata: 未找到可用汇率")
)

const dateLayout = "2006-01-02"

// CurrencyUnit 归一化币种：1 Original = Factor * Code。
// GBp/GBX 等小币种归一化为 GBP（1 GBX = 0.01 GBP），避免把便士当英镑。
type CurrencyUnit struct {
	Original string  `json:"original"`
	Code     string  `json:"code"`
	Factor   float64 `json:"factor"`
}

// NormalizeCurrency 归一化币种代码并处理 GBp/GBX 等小币种。
func NormalizeCurrency(raw string) (CurrencyUnit, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return CurrencyUnit{}, fmt.Errorf("%w: 币种不能为空", ErrInvalidCurrency)
	}
	upper := strings.ToUpper(trimmed)
	if raw == "GBp" || upper == "GBX" || upper == "GBP_PENCE" || upper == "GBP_MINOR" {
		return CurrencyUnit{Original: trimmed, Code: "GBP", Factor: 0.01}, nil
	}
	if len(upper) < 2 || len(upper) > 8 {
		return CurrencyUnit{}, fmt.Errorf("%w: %s", ErrInvalidCurrency, trimmed)
	}
	for _, ch := range upper {
		if ch < 'A' || ch > 'Z' {
			return CurrencyUnit{}, fmt.Errorf("%w: %s", ErrInvalidCurrency, trimmed)
		}
	}
	return CurrencyUnit{Original: trimmed, Code: upper, Factor: 1}, nil
}

// RateRecord 一条汇率记录：1 Base = Rate Quote。
type RateRecord struct {
	Base     string
	Quote    string
	Rate     float64
	RateDate string
	Source   string
	Note     string
}

// ResolvedRate FX 解析结果（含推导路径、来源、日期与过期标记）。
type ResolvedRate struct {
	BaseCurrency   string   `json:"base_currency"`
	QuoteCurrency  string   `json:"quote_currency"`
	RequestedBase  string   `json:"requested_base"`
	RequestedQuote string   `json:"requested_quote"`
	Rate           float64  `json:"rate"`
	RateDate       string   `json:"rate_date"`
	Source         string   `json:"source"`
	Derivation     string   `json:"derivation"` // identity / direct / reverse / transitive
	Path           []string `json:"path"`
	Stale          bool     `json:"stale"`
	AgeDays        int      `json:"age_days"`
	MaxStaleDays   int      `json:"max_stale_days"`
	Warnings       []string `json:"warnings"`
}

// RateLoader 按查询日期返回可用汇率记录（最近可用日期策略由 loader 负责）。
type RateLoader func(ctx context.Context, asOf string) ([]RateRecord, error)

// FXResolver 多币种汇率解析器：支持直接/反向/传递推导、最近可用日期与过期标记。
type FXResolver struct {
	loader RateLoader
	now    func() time.Time
}

func NewFXResolver(loader RateLoader) *FXResolver {
	return &FXResolver{loader: loader, now: time.Now}
}

type fxEdge struct {
	to       string
	rate     float64
	date     string
	source   string
	note     string
	reversed bool
}

// Resolve 解析 1 单位 base 折合多少 quote；asOf 为空使用今天，rateDate 取查询日之前最近记录。
func (r *FXResolver) Resolve(ctx context.Context, base, quote, asOf string, maxStaleDays int) (*ResolvedRate, error) {
	baseUnit, err := NormalizeCurrency(base)
	if err != nil {
		return nil, err
	}
	quoteUnit, err := NormalizeCurrency(quote)
	if err != nil {
		return nil, err
	}
	queryDate := strings.TrimSpace(asOf)
	if queryDate == "" {
		queryDate = r.now().Format(dateLayout)
	}
	queryTime, err := time.ParseInLocation(dateLayout, queryDate, time.Local)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidDate, asOf)
	}
	if maxStaleDays <= 0 {
		maxStaleDays = 7
	}
	warnings := make([]string, 0)
	if baseUnit.Code != baseUnit.Original && strings.EqualFold(baseUnit.Original, "GBX") || baseUnit.Original == "GBp" {
		warnings = append(warnings, baseUnit.Original+" 已按 1/100 "+baseUnit.Code+" 归一化")
	}
	if quoteUnit.Code != quoteUnit.Original && strings.EqualFold(quoteUnit.Original, "GBX") || quoteUnit.Original == "GBp" {
		warnings = append(warnings, quoteUnit.Original+" 已按 1/100 "+quoteUnit.Code+" 归一化")
	}
	if baseUnit.Code == quoteUnit.Code {
		rate := baseUnit.Factor / quoteUnit.Factor
		return &ResolvedRate{
			BaseCurrency: baseUnit.Code, QuoteCurrency: quoteUnit.Code,
			RequestedBase: baseUnit.Original, RequestedQuote: quoteUnit.Original,
			Rate: rate, RateDate: queryDate, Source: "identity", Derivation: "identity",
			Path: []string{baseUnit.Code}, Stale: false, AgeDays: 0, MaxStaleDays: maxStaleDays,
			Warnings: warnings,
		}, nil
	}
	if r.loader == nil {
		return nil, fmt.Errorf("%w: 未配置汇率数据源", ErrRateNotFound)
	}
	records, err := r.loader(ctx, queryDate)
	if err != nil {
		return nil, err
	}
	adj := make(map[string][]fxEdge)
	for _, rec := range records {
		if rec.Rate <= 0 || strings.TrimSpace(rec.RateDate) == "" {
			continue
		}
		baseNorm, berr := NormalizeCurrency(rec.Base)
		if berr != nil {
			continue
		}
		quoteNorm, qerr := NormalizeCurrency(rec.Quote)
		if qerr != nil {
			continue
		}
		// 1 origBase = rec.Rate origQuote
		// 1 normBase = rec.Rate * factorQuote / factorBase normQuote
		normRate := rec.Rate * quoteNorm.Factor / baseNorm.Factor
		if normRate <= 0 {
			continue
		}
		source := strings.TrimSpace(rec.Source)
		if source == "" {
			source = strings.TrimSpace(rec.Note)
		}
		if source == "" {
			source = "unknown"
		}
		adj[baseNorm.Code] = append(adj[baseNorm.Code], fxEdge{
			to: quoteNorm.Code, rate: normRate, date: rec.RateDate, source: source, note: rec.Note,
		})
		adj[quoteNorm.Code] = append(adj[quoteNorm.Code], fxEdge{
			to: baseNorm.Code, rate: 1 / normRate, date: rec.RateDate, source: source, note: rec.Note, reversed: true,
		})
	}
	type pathStep struct {
		node string
		edge fxEdge
	}
	visited := map[string]bool{baseUnit.Code: true}
	queue := [][]pathStep{{}}
	var found []pathStep
	for len(queue) > 0 && found == nil {
		path := queue[0]
		queue = queue[1:]
		last := baseUnit.Code
		if len(path) > 0 {
			last = path[len(path)-1].node
		}
		for _, edge := range adj[last] {
			if visited[edge.to] {
				continue
			}
			next := append(append([]pathStep{}, path...), pathStep{node: edge.to, edge: edge})
			if edge.to == quoteUnit.Code {
				found = next
				break
			}
			visited[edge.to] = true
			if len(next) < 4 {
				queue = append(queue, next)
			}
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("%w: %s->%s @ %s", ErrRateNotFound, baseUnit.Original, quoteUnit.Original, queryDate)
	}
	normRate := 1.0
	oldest := ""
	oldestTime := time.Time{}
	allSameDate := true
	sourceSet := make(map[string]bool)
	sourceOrder := make([]string, 0)
	derivation := "direct"
	if len(found) > 1 {
		derivation = "transitive"
	} else if found[0].edge.reversed {
		derivation = "reverse"
	}
	pathCurrencies := []string{baseUnit.Code}
	for _, step := range found {
		normRate *= step.edge.rate
		pathCurrencies = append(pathCurrencies, step.node)
		if !sourceSet[step.edge.source] {
			sourceSet[step.edge.source] = true
			sourceOrder = append(sourceOrder, step.edge.source)
		}
		stepTime, perr := time.ParseInLocation(dateLayout, step.edge.date, time.Local)
		if perr == nil {
			if oldest == "" || stepTime.Before(oldestTime) {
				oldestTime = stepTime
				oldest = step.edge.date
			} else if stepTime.Format(dateLayout) != oldest {
				allSameDate = false
			}
		}
	}
	if len(found) > 1 {
		for _, step := range found {
			if step.edge.date != oldest {
				allSameDate = false
			}
		}
	}
	ageDays := 0
	if !oldestTime.IsZero() {
		ageDays = int(queryTime.Sub(oldestTime).Hours() / 24)
		if ageDays < 0 {
			ageDays = 0
		}
	}
	stale := ageDays > maxStaleDays
	if stale {
		warnings = append(warnings, fmt.Sprintf("汇率日期 %s 距查询日 %s 已 %d 天，超过 %d 天过期阈值", oldest, queryDate, ageDays, maxStaleDays))
	}
	if !allSameDate && len(found) > 1 {
		dateSet := make(map[string]bool)
		for _, step := range found {
			dateSet[step.edge.date] = true
		}
		if len(dateSet) > 1 {
			warnings = append(warnings, "合成汇率使用多个日期的记录，已取最早日期作为参考")
		}
	}
	source := strings.Join(sourceOrder, "+")
	if len(sourceOrder) > 1 {
		source = "derived(" + source + ")"
	}
	rate := normRate * baseUnit.Factor / quoteUnit.Factor
	return &ResolvedRate{
		BaseCurrency: baseUnit.Code, QuoteCurrency: quoteUnit.Code,
		RequestedBase: baseUnit.Original, RequestedQuote: quoteUnit.Original,
		Rate: rate, RateDate: oldest, Source: source, Derivation: derivation,
		Path: pathCurrencies, Stale: stale, AgeDays: ageDays, MaxStaleDays: maxStaleDays,
		Warnings: warnings,
	}, nil
}

// FormatRate 输出适合定点存储/解析的汇率字符串。
func FormatRate(rate float64) string {
	return strconv.FormatFloat(rate, 'f', 8, 64)
}
