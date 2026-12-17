package asset

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/marketdata"
)

const (
	fxProviderOpenER      = "open-er-api"
	fxProviderSina        = "sina"
	fxProviderFrankfurter = "frankfurter"
)

type fxFetchFunc func(ctx context.Context, targets []string) ([]fxQuote, error)

func fxProviderFetchers() map[string]fxFetchFunc {
	return map[string]fxFetchFunc{
		fxProviderOpenER:      fetchOpenERQuotes,
		fxProviderSina:        fetchSinaQuotes,
		fxProviderFrankfurter: fetchFrankfurterQuotes,
	}
}

func newFxProviderRegistry() *marketdata.Registry {
	reg := marketdata.NewRegistry()
	reg.Register(marketdata.ProviderSpec{
		Name: fxProviderOpenER, Kind: marketdata.KindFX, Priority: 10, Enabled: true,
		FailureThreshold: 3, Cooldown: 30 * time.Second,
	})
	reg.Register(marketdata.ProviderSpec{
		Name: fxProviderSina, Kind: marketdata.KindFX, Priority: 20, Enabled: true,
		FailureThreshold: 3, Cooldown: 30 * time.Second,
	})
	reg.Register(marketdata.ProviderSpec{
		Name: fxProviderFrankfurter, Kind: marketdata.KindFX, Priority: 30, Enabled: true,
		FailureThreshold: 3, Cooldown: 30 * time.Second,
	})
	return reg
}

func newFxResolver(repo *Repository) *marketdata.FXResolver {
	return marketdata.NewFXResolver(func(ctx context.Context, asOf string) ([]marketdata.RateRecord, error) {
		if repo == nil {
			return nil, nil
		}
		records, err := repo.ListFxRateRecordsAsOf(ctx, asOf)
		if err != nil {
			return nil, err
		}
		out := make([]marketdata.RateRecord, 0, len(records))
		for _, rec := range records {
			source := "unknown"
			note := strings.TrimSpace(rec.Note)
			switch {
			case strings.HasPrefix(note, "manual"):
				source = "manual"
			case strings.HasPrefix(note, "auto:"):
				source = strings.TrimSpace(strings.TrimPrefix(note, "auto:"))
			case note != "":
				source = note
			}
			out = append(out, marketdata.RateRecord{
				Base: rec.Currency, Quote: "CNY", Rate: rec.RateToCNY,
				RateDate: rec.RateDate.Format(dateLayout), Source: source, Note: note,
			})
		}
		return out, nil
	})
}

// ListFxRateRecordsAsOf 读取指定日期（含）前各币种最近一条汇率记录。
func (r *Repository) ListFxRateRecordsAsOf(ctx context.Context, asOf string) ([]FxRate, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT ON (currency) id, currency, rate_to_cny, rate_date,
		COALESCE(note, ''), created_at FROM `+tableFxRate+`
		WHERE rate_date <= ?::date ORDER BY currency, rate_date DESC, id DESC`, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]FxRate, 0)
	for rows.Next() {
		var item FxRate
		if err := rows.Scan(&item.ID, &item.Currency, &item.RateToCNY, &item.RateDate, &item.Note, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// FxProviderHealth 返回 FX Provider 优先级/启用状态/熔断与健康快照。
func (s *Service) FxProviderHealth() []marketdata.ProviderHealth {
	if s.fxProviders == nil {
		return []marketdata.ProviderHealth{}
	}
	return s.fxProviders.List(marketdata.KindFX)
}

// UpdateFxProvider 调整 FX Provider 启用状态/优先级；配置中心可用时持久化，保存失败回滚内存变更。
// 返回是否找到并应用。
func (s *Service) UpdateFxProvider(ctx context.Context, name string, enabled *bool, priority *int, operator string) ([]marketdata.ProviderHealth, bool, error) {
	if s.fxProviders == nil {
		return []marketdata.ProviderHealth{}, false, nil
	}
	name = strings.TrimSpace(name)
	var current *marketdata.ProviderHealth
	for _, health := range s.fxProviders.List(marketdata.KindFX) {
		if health.Name == name {
			h := health
			current = &h
			break
		}
	}
	if current == nil {
		return s.fxProviders.List(marketdata.KindFX), false, nil
	}
	if enabled != nil {
		s.fxProviders.SetEnabled(marketdata.KindFX, name, *enabled)
	}
	if priority != nil {
		s.fxProviders.SetPriority(marketdata.KindFX, name, *priority)
	}
	if err := s.saveFxProviderConfig(ctx, operator); err != nil {
		s.fxProviders.SetEnabled(marketdata.KindFX, name, current.Enabled)
		s.fxProviders.SetPriority(marketdata.KindFX, name, current.Priority)
		return s.fxProviders.List(marketdata.KindFX), true, err
	}
	return s.fxProviders.List(marketdata.KindFX), true, nil
}

// ResolveFxRate 历史/最新汇率解析：支持直接、反向、传递推导、最近可用日期、GBp/GBX 归一化与过期标记。
func (s *Service) ResolveFxRate(ctx context.Context, base, quote, date string, maxStaleDays int) (*marketdata.ResolvedRate, error) {
	if s.fxResolver == nil {
		return nil, newErrDetail(ErrMissingFxRate, "汇率解析器未初始化")
	}
	resolved, err := s.fxResolver.Resolve(ctx, base, quote, date, maxStaleDays)
	if err != nil {
		switch {
		case errors.Is(err, marketdata.ErrRateNotFound):
			return nil, newErrDetail(ErrMissingFxRate, err.Error())
		case errors.Is(err, marketdata.ErrInvalidCurrency):
			return nil, newErrDetail(ErrParam, "币种代码非法")
		case errors.Is(err, marketdata.ErrInvalidDate):
			return nil, newErr(ErrInvalidDate)
		default:
			return nil, err
		}
	}
	return resolved, nil
}

func (s *Service) latestFxRateResolved(ctx context.Context, currency string, asOf time.Time) (string, bool, error) {
	unit, err := marketdata.NormalizeCurrency(currency)
	if err != nil {
		return "", false, newErrDetail(ErrParam, "币种代码非法")
	}
	if unit.Code == "CNY" {
		return "1", true, nil
	}
	resolved, err := s.ResolveFxRate(ctx, unit.Original, "CNY", asOf.Format(dateLayout), 7)
	if err != nil {
		var ae *AssetError
		if errors.As(err, &ae) && ae.Code == ErrMissingFxRate {
			return "", false, nil
		}
		return "", false, err
	}
	return marketdata.FormatRate(resolved.Rate), true, nil
}
