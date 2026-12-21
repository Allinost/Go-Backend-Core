package food

import (
	"testing"
	"time"
)

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(dateLayout, value, time.Local)
	if err != nil {
		t.Fatalf("parse date: %v", err)
	}
	return d
}

func TestOfferAvailableOn(t *testing.T) {
	monday := mustDate(t, "2026-11-30")
	sunday := mustDate(t, "2026-12-06")
	offer := Offer{
		ID: 1, Status: "active", Price: 10,
		Rules: []OfferRule{{
			Weekday: []int16{1}, DayPart: []string{DayPartLunch}, DayScope: DayScopeWorkday,
		}},
	}
	if !OfferAvailableOn(&offer, monday, DayPartLunch) {
		t.Fatal("monday lunch should be available")
	}
	if OfferAvailableOn(&offer, monday, DayPartDinner) {
		t.Fatal("dinner should not match lunch rule")
	}
	if OfferAvailableOn(&offer, sunday, DayPartLunch) {
		t.Fatal("sunday should not match weekday/workday rule")
	}
}

func TestOfferNoRulesAlwaysAvailable(t *testing.T) {
	offer := Offer{Status: "active"}
	if !OfferAvailableOn(&offer, time.Now(), "") {
		t.Fatal("no rules should be available")
	}
	offer.Status = "disabled"
	if OfferAvailableOn(&offer, time.Now(), "") {
		t.Fatal("disabled offer should not be available")
	}
}

func TestOfferValidRange(t *testing.T) {
	from := mustDate(t, "2026-12-01")
	to := mustDate(t, "2026-12-03")
	offer := Offer{Status: "active", ValidFrom: &from, ValidTo: &to}
	if OfferAvailableOn(&offer, mustDate(t, "2026-11-30"), "") {
		t.Fatal("before valid_from should be unavailable")
	}
	if !OfferAvailableOn(&offer, mustDate(t, "2026-12-02"), "") {
		t.Fatal("inside range should be available")
	}
	if OfferAvailableOn(&offer, mustDate(t, "2026-12-04"), "") {
		t.Fatal("after valid_to should be unavailable")
	}
}

func TestOfferValidRangeIgnoresTimezone(t *testing.T) {
	// PostgreSQL DATE 常被解析为 UTC 零点；查询日期在本机 UTC+8 时不应被误判为区间外。
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	offer := Offer{Status: "active", ValidFrom: &from, ValidTo: &to}
	if !OfferAvailableOn(&offer, mustDate(t, "2026-12-02"), "") {
		t.Fatal("same local date inside UTC date range should be available")
	}
	if OfferAvailableOn(&offer, mustDate(t, "2026-11-30"), "") {
		t.Fatal("before UTC date range should be unavailable")
	}
	if OfferAvailableOn(&offer, mustDate(t, "2026-12-04"), "") {
		t.Fatal("after UTC date range should be unavailable")
	}
}

func TestLowPriceCalendarPicksMinimum(t *testing.T) {
	from := mustDate(t, "2026-12-01")
	to := mustDate(t, "2026-12-02")
	offers := []Offer{
		{ID: 1, Title: "贵", Price: 30, Status: "active", MerchantName: "A"},
		{ID: 2, Title: "便宜", Price: 10, Status: "active", MerchantName: "B"},
	}
	days := BuildLowPriceCalendar(offers, from, to)
	if len(days) != 2 {
		t.Fatalf("expected 2 days, got %d", len(days))
	}
	for _, day := range days {
		if !day.Available || day.OfferID != 2 || day.Price != 10 {
			t.Fatalf("unexpected day: %+v", day)
		}
	}
}

func TestRankRecommendations(t *testing.T) {
	date := mustDate(t, "2026-11-30")
	offers := []Offer{
		{ID: 1, Price: 20, Rating: 4.5, Status: "active"},
		{ID: 2, Price: 10, Rating: 4.8, Status: "active"},
		{ID: 3, Price: 5, Rating: 4.8, Status: "active"},
	}
	ranked := RankRecommendations(offers, date, "", 2)
	if len(ranked) != 2 || ranked[0].ID != 3 || ranked[1].ID != 2 {
		t.Fatalf("unexpected ranking: %+v", ranked)
	}
	if len(ranked[0].NextDates) == 0 {
		t.Fatal("expected next dates")
	}
}

func TestOfferHolidayRuleUsesCalendar(t *testing.T) {
	// 2026-10-01 国庆节（周四，法定节假日）
	holiday := mustDate(t, "2026-10-01")
	workdayOffer := Offer{Status: "active", Rules: []OfferRule{{DayScope: DayScopeWorkday}}}
	holidayOffer := Offer{Status: "active", Rules: []OfferRule{{DayScope: DayScopeHoliday}}}
	if OfferAvailableOn(&workdayOffer, holiday, "") {
		t.Fatal("statutory holiday should not match workday rule")
	}
	if !OfferAvailableOn(&holidayOffer, holiday, "") {
		t.Fatal("statutory holiday should match holiday rule")
	}
	// 普通周四应为工作日，不匹配 holiday 规则
	normal := mustDate(t, "2026-10-08")
	if !OfferAvailableOn(&workdayOffer, normal, "") {
		t.Fatal("normal thursday should match workday rule")
	}
	if OfferAvailableOn(&holidayOffer, normal, "") {
		t.Fatal("normal thursday should not match holiday rule")
	}
}

func TestOfferAdjustedWorkdayRule(t *testing.T) {
	// 2026-02-28 周六调休上班：workday 应匹配；自然周末仍匹配 weekend。
	workday := mustDate(t, "2026-02-28")
	workdayOffer := Offer{Status: "active", Rules: []OfferRule{{DayScope: DayScopeWorkday}}}
	weekendOffer := Offer{Status: "active", Rules: []OfferRule{{DayScope: DayScopeWeekend}}}
	if !OfferAvailableOn(&workdayOffer, workday, "") {
		t.Fatal("adjusted saturday should match workday rule")
	}
	if !OfferAvailableOn(&weekendOffer, workday, "") {
		t.Fatal("saturday should still match natural weekend rule")
	}
	// 2026-02-14 周六同样调休上班；2026-02-15 周日春节假期
	if OfferAvailableOn(&weekendOffer, mustDate(t, "2026-02-15"), "") == false {
		t.Fatal("sunday holiday should match natural weekend rule")
	}
}

func TestLowPriceCalendarIncludesHolidayMetadata(t *testing.T) {
	from := mustDate(t, "2026-10-01")
	to := mustDate(t, "2026-10-02")
	days := BuildLowPriceCalendar(nil, from, to)
	if len(days) != 2 {
		t.Fatalf("expected 2 days, got %d", len(days))
	}
	if !days[0].IsHoliday || days[0].HolidayName != "国庆节" || days[0].DayType != "holiday" {
		t.Fatalf("expected holiday metadata on first day: %+v", days[0])
	}
	if days[0].IsWorkday {
		t.Fatalf("holiday should not be workday: %+v", days[0])
	}
}

func TestBuildRulesValidation(t *testing.T) {
	_, err := buildRules([]OfferRuleReq{{Weekday: []int16{8}}})
	if err == nil {
		t.Fatal("weekday 8 should be rejected")
	}
	_, err = buildRules([]OfferRuleReq{{DayPart: []string{"brunch"}}})
	if err == nil {
		t.Fatal("invalid day part should be rejected")
	}
	_, err = buildRules([]OfferRuleReq{{DayScope: "weekdays"}})
	if err == nil {
		t.Fatal("invalid day scope should be rejected")
	}
	start := "25:00"
	_, err = buildRules([]OfferRuleReq{{StartTime: &start}})
	if err == nil {
		t.Fatal("invalid clock should be rejected")
	}
}
