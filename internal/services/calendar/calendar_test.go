package calendar

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func mustDay(t *testing.T, svc *Service, value string) DayInfo {
	t.Helper()
	info, err := svc.DayByDate(value)
	require.NoError(t, err)
	return info
}

func TestChinaCalendar2026HolidaysAndAdjustments(t *testing.T) {
	svc := NewChinaService()
	require.Equal(t, []int{2025, 2026, 2027}, svc.SupportedYears())
	require.True(t, svc.Supported(2026))
	require.True(t, svc.Supported(2027))
	require.False(t, svc.Supported(2028))

	// 元旦 1/1-1/3 放假，1/4 周日调休上班
	nyd := mustDay(t, svc, "2026-01-01")
	require.Equal(t, DayTypeHoliday, nyd.DayType)
	require.True(t, nyd.IsHoliday)
	require.False(t, nyd.IsWorkday)
	require.Equal(t, "元旦", nyd.HolidayName)
	require.True(t, nyd.Supported)
	require.Equal(t, SourceChina, nyd.Source)

	makeup := mustDay(t, svc, "2026-01-04")
	require.Equal(t, DayTypeAdjustedWorkday, makeup.DayType)
	require.True(t, makeup.IsWorkday)
	require.True(t, makeup.IsAdjustedWorkday)
	require.True(t, makeup.IsWeekend) // 自然周日
	require.False(t, makeup.IsHoliday)

	// 春节 2/15-2/23 放假；2/14、2/28 周六调休上班
	spring := mustDay(t, svc, "2026-02-17")
	require.True(t, spring.IsHoliday)
	require.Equal(t, "春节", spring.HolidayName)
	require.False(t, spring.IsWorkday)
	require.True(t, mustDay(t, svc, "2026-02-14").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2026-02-28").IsAdjustedWorkday)

	// 2026 劳动节/国庆调休
	require.True(t, mustDay(t, svc, "2026-05-01").IsHoliday)
	require.True(t, mustDay(t, svc, "2026-05-09").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2026-10-01").IsHoliday)
	require.True(t, mustDay(t, svc, "2026-09-20").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2026-10-10").IsAdjustedWorkday)

	// 普通工作日与普通周末
	workday := mustDay(t, svc, "2026-03-02") // 周一
	require.Equal(t, DayTypeWorkday, workday.DayType)
	require.True(t, workday.IsWorkday)
	require.False(t, workday.IsHoliday)
	weekend := mustDay(t, svc, "2026-03-07") // 周六
	require.Equal(t, DayTypeWeekend, weekend.DayType)
	require.False(t, weekend.IsWorkday)
	require.True(t, weekend.IsWeekend)
}

func TestChinaCalendar2027HolidaysAndAdjustments(t *testing.T) {
	svc := NewChinaService()
	// 2027 元旦 1/1-1/3（不调休）
	require.True(t, mustDay(t, svc, "2027-01-01").IsHoliday)
	require.True(t, mustDay(t, svc, "2027-01-03").IsHoliday)
	require.False(t, mustDay(t, svc, "2027-01-04").IsHoliday)

	// 春节 2/5-2/13，1/31、2/14 调休上班
	spring := mustDay(t, svc, "2027-02-05")
	require.True(t, spring.IsHoliday)
	require.Equal(t, "春节", spring.HolidayName)
	require.True(t, mustDay(t, svc, "2027-02-13").IsHoliday)
	require.True(t, mustDay(t, svc, "2027-01-31").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2027-02-14").IsAdjustedWorkday)

	// 端午/中秋各 1 天；劳动节/国庆调休
	require.True(t, mustDay(t, svc, "2027-06-09").IsHoliday)
	require.False(t, mustDay(t, svc, "2027-06-10").IsHoliday)
	require.True(t, mustDay(t, svc, "2027-09-15").IsHoliday)
	require.True(t, mustDay(t, svc, "2027-05-08").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2027-09-26").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2027-10-09").IsAdjustedWorkday)
	require.True(t, mustDay(t, svc, "2027-10-07").IsHoliday)
}

func TestChinaCalendarUnsupportedYearFallback(t *testing.T) {
	svc := NewChinaService()
	monday := mustDay(t, svc, "2028-01-03")
	require.False(t, monday.Supported)
	require.Equal(t, SourceWeekdayFallback, monday.Source)
	require.Equal(t, DayTypeWorkday, monday.DayType)
	require.True(t, monday.IsWorkday)
	require.False(t, monday.IsHoliday)

	saturday := mustDay(t, svc, "2028-01-01")
	require.Equal(t, DayTypeWeekend, saturday.DayType)
	require.False(t, saturday.IsWorkday)
	require.True(t, saturday.IsWeekend)
}

func TestChinaCalendarMonthHolidaysAndParse(t *testing.T) {
	svc := NewChinaService()
	month, err := svc.Month(2026, 2)
	require.NoError(t, err)
	require.Len(t, month, 28)
	require.Equal(t, "2026-02-01", month[0].Date)
	require.Equal(t, "2026-02-28", month[len(month)-1].Date)
	holidays := 0
	for _, d := range month {
		if d.IsHoliday {
			holidays++
		}
	}
	require.Equal(t, 9, holidays)

	ranges, ok := svc.Holidays(2026)
	require.True(t, ok)
	require.Len(t, ranges, 7)
	spring := ranges[1]
	require.Equal(t, "春节", spring.Name)
	require.Equal(t, "2026-02-15", spring.StartDate)
	require.Equal(t, "2026-02-23", spring.EndDate)
	require.Equal(t, 9, spring.Days)

	_, ok = svc.Holidays(2030)
	require.False(t, ok)

	_, err = svc.Month(2026, 13)
	require.Error(t, err)
	_, err = svc.DayByDate("2026/01/01")
	require.Error(t, err)
	// 直接传入带时区的 time 只比较年月日
	utc := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.True(t, svc.Day(utc).IsHoliday)

	days, err := svc.Range(
		time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local),
		time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local),
	)
	require.NoError(t, err)
	require.Len(t, days, 2)
	require.True(t, days[0].IsHoliday)
	require.Equal(t, "国庆节", days[0].HolidayName)

	_, err = svc.Range(time.Date(2026, 10, 2, 0, 0, 0, 0, time.Local), time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local))
	require.Error(t, err)
	_, err = svc.Range(time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), time.Date(2027, 1, 2, 0, 0, 0, 0, time.Local))
	require.Error(t, err)
}
