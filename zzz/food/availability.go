package food

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/calendar"
)

const dateLayout = "2006-01-02"

// parseDate 解析 YYYY-MM-DD。
func parseDate(value string) (time.Time, error) {
	return time.ParseInLocation(dateLayout, strings.TrimSpace(value), time.Local)
}

// formatDate 格式化 YYYY-MM-DD。
func formatDate(t time.Time) string { return t.Format(dateLayout) }

// ISOWeekday 返回 1=周一 ... 7=周日。
func ISOWeekday(t time.Time) int {
	w := int(t.Weekday())
	if w == 0 {
		return 7
	}
	return w
}

// OfferAvailableOn 判断优惠在指定日期/餐段是否可用。
// 规则为空表示不限制。规则之间 OR；单条规则内周几/餐段/工作日周末/节假日/有效期 AND。
// 日历语义：workday=法定工作日（含调休上班日，不含法定节假日），weekend=自然周六/周日，
// holiday=法定节假日；未收录年份自动按周一至周五工作日兜底。
func OfferAvailableOn(offer *Offer, date time.Time, dayPart string) bool {
	if offer == nil || offer.Deleted {
		return false
	}
	if offer.Status != "" && offer.Status != "active" {
		return false
	}
	// 日期字段来自 PostgreSQL DATE，可能被驱动解析为 UTC 零点；这里只比较年月日，
	// 避免服务器本地时区（如 UTC+8）把合法区间误判为未开始。
	if offer.ValidFrom != nil && dateOrdinal(date) < dateOrdinal(*offer.ValidFrom) {
		return false
	}
	if offer.ValidTo != nil && dateOrdinal(date) > dateOrdinal(*offer.ValidTo) {
		return false
	}
	if len(offer.Rules) == 0 {
		return true
	}
	for _, rule := range offer.Rules {
		if offerRuleMatches(rule, date, dayPart) {
			return true
		}
	}
	return false
}

func offerRuleMatches(rule OfferRule, date time.Time, dayPart string) bool {
	if rule.ValidFrom != nil && *rule.ValidFrom != "" {
		from, err := parseDate(*rule.ValidFrom)
		if err != nil || dateOrdinal(date) < dateOrdinal(from) {
			return false
		}
	}
	if rule.ValidTo != nil && *rule.ValidTo != "" {
		to, err := parseDate(*rule.ValidTo)
		if err != nil || dateOrdinal(date) > dateOrdinal(to) {
			return false
		}
	}
	if len(rule.Weekday) > 0 {
		matched := false
		for _, w := range rule.Weekday {
			if int(w) == ISOWeekday(date) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	switch rule.DayScope {
	case "", DayScopeAny:
	case DayScopeWorkday:
		if !isWorkday(date) {
			return false
		}
	case DayScopeWeekend:
		if !isWeekend(date) {
			return false
		}
	case DayScopeHoliday:
		if !calendar.Default().IsHoliday(date) {
			return false
		}
	default:
		return false
	}
	if rule.StartTime != nil || rule.EndTime != nil {
		// 仅当传入时间带有具体时刻（非零点）时评估时段窗口；按日期查询由 day_part 控制。
		if date.Hour() != 0 || date.Minute() != 0 || date.Second() != 0 {
			if !clockInWindow(date, rule.StartTime, rule.EndTime) {
				return false
			}
		}
	}
	if dayPart != "" && len(rule.DayPart) > 0 {
		matched := false
		for _, part := range rule.DayPart {
			if part == dayPart {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func parseClockMinutes(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// clockInWindow 判断时刻是否落在 start_time~end_time 窗口内（支持跨午夜）；空边界表示不限。
func clockInWindow(t time.Time, start, end *string) bool {
	mins := t.Hour()*60 + t.Minute()
	startSet, endSet := false, false
	startMin, endMin := 0, 0
	if start != nil && strings.TrimSpace(*start) != "" {
		if v, ok := parseClockMinutes(*start); ok {
			startMin, startSet = v, true
		}
	}
	if end != nil && strings.TrimSpace(*end) != "" {
		if v, ok := parseClockMinutes(*end); ok {
			endMin, endSet = v, true
		}
	}
	if !startSet && !endSet {
		return true
	}
	if startSet && !endSet {
		return mins >= startMin
	}
	if !startSet && endSet {
		return mins <= endMin
	}
	if startMin <= endMin {
		return mins >= startMin && mins <= endMin
	}
	return mins >= startMin || mins <= endMin
}

func isWorkday(t time.Time) bool {
	return calendar.Default().IsWorkday(t)
}

func isWeekend(t time.Time) bool {
	return calendar.Default().IsWeekend(t)
}

// dateOrdinal 将年月日编码为可比较整数，忽略时区与时分秒。
func dateOrdinal(t time.Time) int {
	y, m, d := t.Date()
	return y*10000 + int(m)*100 + d
}

// FilterAvailableOffers 过滤指定日期/餐段可用的优惠。
func FilterAvailableOffers(offers []Offer, date time.Time, dayPart string) []Offer {
	result := make([]Offer, 0, len(offers))
	for i := range offers {
		if OfferAvailableOn(&offers[i], date, dayPart) {
			offers[i].Available = true
			result = append(result, offers[i])
		}
	}
	return result
}

// RankRecommendations 按评分降序、价格升序排序，并补齐未来 7 天可用日期。
func RankRecommendations(offers []Offer, date time.Time, dayPart string, limit int) []Offer {
	available := FilterAvailableOffers(offers, date, dayPart)
	for i := range available {
		available[i].NextDates = nextAvailableDates(&available[i], date, 7)
	}
	sort.SliceStable(available, func(i, j int) bool {
		if available[i].Rating != available[j].Rating {
			return available[i].Rating > available[j].Rating
		}
		return available[i].Price < available[j].Price
	})
	if limit > 0 && len(available) > limit {
		available = available[:limit]
	}
	return available
}

func nextAvailableDates(offer *Offer, from time.Time, days int) []string {
	result := make([]string, 0, days)
	for i := 0; i < days; i++ {
		d := from.AddDate(0, 0, i)
		if OfferAvailableOn(offer, d, "") {
			result = append(result, formatDate(d))
		}
	}
	return result
}

// BuildLowPriceCalendar 生成 [from,to] 每天的最低可用价。
// 没有可用优惠的日期也返回，Available=false，便于前端展示空档。
func BuildLowPriceCalendar(offers []Offer, from, to time.Time) []CalendarDay {
	if to.Before(from) {
		return nil
	}
	days := int(to.Sub(from).Hours()/24) + 1
	if days <= 0 || days > 180 {
		days = 30
		to = from.AddDate(0, 0, days-1)
	}
	result := make([]CalendarDay, 0, days)
	for i := 0; i < days; i++ {
		date := from.AddDate(0, 0, i)
		dayInfo := calendar.Default().Day(date)
		best := CalendarDay{
			Date: formatDate(date), Weekday: ISOWeekday(date),
			DayType: dayInfo.DayType, IsWorkday: dayInfo.IsWorkday,
			IsHoliday: dayInfo.IsHoliday, HolidayName: dayInfo.HolidayName,
		}
		for j := range offers {
			offer := &offers[j]
			if !OfferAvailableOn(offer, date, "") {
				continue
			}
			if !best.Available || offer.Price < best.Price {
				best.Available = true
				best.OfferID = offer.ID
				best.Title = offer.Title
				best.Price = offer.Price
				best.MerchantID = offer.MerchantID
				best.Merchant = offer.MerchantName
				best.Branch = offer.BranchName
				best.Platform = offer.Platform
				best.Channel = offer.Channel
			}
		}
		if !best.Available {
			best.EmptyReason = "no_available_offer"
		}
		result = append(result, best)
	}
	return result
}
