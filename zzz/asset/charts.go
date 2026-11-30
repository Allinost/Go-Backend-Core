package asset

import (
	"context"
	"encoding/json"
	"time"
)

// GenerateSnapshot 生成/更新指定日期的资产快照。
func (s *Service) GenerateSnapshot(ctx context.Context, date string) (*AssetSnapshot, error) {
	snapDate := time.Now()
	if date != "" {
		d, err := parseDate(date)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		snapDate = d
	}
	ov, err := s.Overview(ctx)
	if err != nil {
		return nil, err
	}
	liq, _ := json.Marshal(ov.ByLiquidity)
	acc, _ := json.Marshal(ov.ByAccountType)
	cur, _ := json.Marshal(ov.ByCurrency)
	return s.repo.UpsertSnapshot(ctx, &AssetSnapshot{
		SnapDate:         startOfDay(snapDate),
		TotalAssets:      ov.TotalAssets,
		TotalLiabilities: ov.TotalLiabilities,
		NetWorth:         ov.NetWorth,
		ByLiquidity:      liq,
		ByAccountType:    acc,
		ByCurrency:       cur,
	})
}

func (s *Service) ListSnapshots(ctx context.Context, from, to string) ([]AssetSnapshot, error) {
	start := time.Now().AddDate(0, -11, 0)
	end := time.Now()
	if from != "" {
		d, err := parseDate(from)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		start = d
	}
	if to != "" {
		d, err := parseDate(to)
		if err != nil {
			return nil, newErr(ErrInvalidDate)
		}
		end = d
	}
	return s.repo.ListSnapshots(ctx, start, end)
}

// ChartTrend 返回近 N 个月的资产/收支趋势。
func (s *Service) ChartTrend(ctx context.Context, months int) (*ChartTrendResp, error) {
	if months <= 0 || months > 60 {
		months = 12
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -(months - 1), 0)
	end := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, 1, 0)
	snapshots, err := s.repo.ListSnapshots(ctx, start, end.AddDate(0, 0, -1))
	if err != nil {
		return nil, err
	}
	bills, err := s.repo.MonthlyBillTotals(ctx, start, end)
	if err != nil {
		return nil, err
	}
	snapByMonth := map[string]AssetSnapshot{}
	for _, snap := range snapshots {
		snapByMonth[snap.SnapDate.Format("2006-01")] = snap
	}
	incomeByMonth := map[string]float64{}
	expenseByMonth := map[string]float64{}
	for _, row := range bills {
		if row.EntryType == EntryIncome {
			incomeByMonth[row.Period] += row.Amount
		} else if row.EntryType == EntryExpense {
			expenseByMonth[row.Period] += row.Amount
		}
	}
	currentPeriod := now.Format("2006-01")
	if _, ok := snapByMonth[currentPeriod]; !ok {
		// 当前月没有快照时，用实时总览补一个点。
		if ov, err := s.Overview(ctx); err == nil {
			snapByMonth[currentPeriod] = AssetSnapshot{
				SnapDate: now, TotalAssets: ov.TotalAssets, TotalLiabilities: ov.TotalLiabilities, NetWorth: ov.NetWorth,
			}
		}
	}
	resp := &ChartTrendResp{Months: months, Points: make([]TrendPoint, 0, months)}
	for i := 0; i < months; i++ {
		period := start.AddDate(0, i, 0).Format("2006-01")
		snap := snapByMonth[period]
		income := round4(incomeByMonth[period])
		expense := round4(expenseByMonth[period])
		resp.Points = append(resp.Points, TrendPoint{
			Period: period, TotalAssets: round4(snap.TotalAssets), TotalLiabilities: round4(snap.TotalLiabilities),
			NetWorth: round4(snap.NetWorth), Income: income, Expense: expense, Net: round4(income - expense),
		})
	}
	return resp, nil
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
