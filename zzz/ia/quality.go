package ia

import "time"

// dateDaysBetween 计算两个 YYYY-MM-DD 日期之间的自然日天数；非法日期或倒序区间返回 0。
func dateDaysBetween(start, end string) int {
	st, err := time.ParseInLocation(dateLayout, start, time.Local)
	if err != nil {
		return 0
	}
	et, err := time.ParseInLocation(dateLayout, end, time.Local)
	if err != nil || et.Before(st) {
		return 0
	}
	return int(et.Sub(st).Hours() / 24)
}

// buildDrawdownDetail 根据快照序列与最大回撤峰谷索引生成回撤日期与恢复明细。
func buildDrawdownDetail(snaps []PortfolioSnapshot, dd DrawdownPoint) *DrawdownDetail {
	if len(snaps) == 0 || dd.PeakIndex < 0 || dd.TroughIndex < 0 ||
		dd.PeakIndex >= len(snaps) || dd.TroughIndex >= len(snaps) {
		return nil
	}
	values := make([]float64, len(snaps))
	for i, sn := range snaps {
		values[i] = sn.TotalValue + sn.CashAmount
	}
	peakValue := values[dd.PeakIndex]
	troughValue := values[dd.TroughIndex]
	detail := &DrawdownDetail{
		PeakDate:    snaps[dd.PeakIndex].SnapDate,
		PeakValue:   round4(peakValue),
		TroughDate:  snaps[dd.TroughIndex].SnapDate,
		TroughValue: round4(troughValue),
		MaxDrawdown: round6(dd.MaxDrawdown),
		DeclineDays: dateDaysBetween(snaps[dd.PeakIndex].SnapDate, snaps[dd.TroughIndex].SnapDate),
		Recovered:   false,
	}
	if peakValue > 0 {
		for i := dd.TroughIndex + 1; i < len(values); i++ {
			if values[i] >= peakValue {
				detail.RecoveryDate = snaps[i].SnapDate
				detail.RecoveryDays = dateDaysBetween(snaps[dd.TroughIndex].SnapDate, snaps[i].SnapDate)
				detail.Recovered = true
				break
			}
		}
	}
	return detail
}
