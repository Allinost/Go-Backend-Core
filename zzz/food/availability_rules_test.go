package food

import (
	"testing"
	"time"
)

func TestOfferRuleMatchesClockWindow(t *testing.T) {
	start, end := "14:00", "17:00"
	rule := OfferRule{StartTime: &start, EndTime: &end}
	offer := &Offer{Rules: []OfferRule{rule}}
	day := time.Date(2026, 8, 3, 0, 0, 0, 0, time.Local)
	at := func(h, m int) time.Time { return time.Date(2026, 8, 3, h, m, 0, 0, time.Local) }
	if !OfferAvailableOn(offer, at(15, 0), "") {
		t.Fatal("15:00 should be available")
	}
	if OfferAvailableOn(offer, at(18, 0), "") {
		t.Fatal("18:00 should not be available")
	}
	// 纯日期查询（零时刻）不评估时段窗口
	if !OfferAvailableOn(offer, day, "") {
		t.Fatal("date-only query should not be filtered by clock window")
	}
	// 跨午夜窗口
	start, end = "22:00", "02:00"
	if !OfferAvailableOn(offer, at(23, 30), "") || !OfferAvailableOn(offer, at(1, 0), "") {
		t.Fatal("cross-midnight window should match")
	}
	if OfferAvailableOn(offer, at(3, 0), "") {
		t.Fatal("03:00 outside cross-midnight window")
	}
}

func TestOfferMatchesRuleFiltersRequiresSameRule(t *testing.T) {
	offer := Offer{Rules: []OfferRule{
		{Weekday: []int16{1}, DayPart: []string{DayPartLunch}},
		{Weekday: []int16{2}, DayPart: []string{DayPartDinner}},
	}}
	if offerMatchesRuleFilters(offer, 2, DayPartLunch) {
		t.Fatal("weekday and daypart must be satisfied by the same rule")
	}
	if !offerMatchesRuleFilters(offer, 2, DayPartDinner) || !offerMatchesRuleFilters(offer, 1, DayPartLunch) {
		t.Fatal("matching same rule should pass")
	}
}
