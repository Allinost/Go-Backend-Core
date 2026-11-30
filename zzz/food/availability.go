package food

import (
	"sort"
	"strings"
	"time"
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
// 规则为空表示不限制。规则之间 OR；单条规则内周几/餐段/工作日周末/有效期 AND。
// holiday 规则暂未接节假日日历，返回 false（避免误判可用）。
func OfferAvailableOn(offer *Offer, date time.Time, dayPart string) bool {
	if offer == nil || offer.Deleted {
		return false
	}
	if offer.Status != "" && offer.Status != "active" {
		return false
	}
	if offer.ValidFrom != nil && date.Before(startOfDay(*offer.ValidFrom)) {
		return false
	}
	if offer.ValidTo != nil && date.After(endOfDay(*offer.ValidTo)) {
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
		if err != nil || date.Before(startOfDay(from)) {
			return false
		}
	}
	if rule.ValidTo != nil && *rule.ValidTo != "" {
		to, err := parseDate(*rule.ValidTo)
		if err != nil || date.After(endOfDay(to)) {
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
		if isWorkday(date) {
			return false
		}
	case DayScopeHoliday:
		// TODO: 接节假日日历后再支持
		return false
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

func isWorkday(t time.Time) bool {
	w := ISOWeekday(t)
	return w >= 1 && w <= 5
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func endOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), t.Location())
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
		best := CalendarDay{Date: formatDate(date), Weekday: ISOWeekday(date)}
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
