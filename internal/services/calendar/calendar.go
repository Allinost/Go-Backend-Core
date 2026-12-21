// Package calendar 提供基础日历能力：中国法定节假日、调休上班、工作日/周末/节假日判定。
// 数据按年内置（2025、2026、2027 国务院办公厅放假安排）；未收录年份按标准周一至周五工作日兜底并标记 supported=false。
package calendar

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	DayTypeWorkday         = "workday"
	DayTypeAdjustedWorkday = "adjusted_workday"
	DayTypeWeekend         = "weekend"
	DayTypeHoliday         = "holiday"

	SourceChina           = "builtin_cn_2025_2027"
	SourceWeekdayFallback = "weekday_fallback"

	dateLayout = "2006-01-02"
)

// DayInfo 单日日历信息。
type DayInfo struct {
	Date              string `json:"date"`
	Weekday           int    `json:"weekday"` // 1=周一 ... 7=周日
	DayType           string `json:"day_type"`
	IsWorkday         bool   `json:"is_workday"`
	IsWeekend         bool   `json:"is_weekend"`
	IsHoliday         bool   `json:"is_holiday"`
	IsAdjustedWorkday bool   `json:"is_adjusted_workday"`
	HolidayName       string `json:"holiday_name,omitempty"`
	Supported         bool   `json:"supported"`
	Source            string `json:"source"`
}

// HolidayRange 法定节假日区间。
type HolidayRange struct {
	Year      int    `json:"year"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Days      int    `json:"days"`
}

type holidayDef struct {
	Name  string
	Start string
	End   string
}

type yearDef struct {
	Holidays []holidayDef
	Workdays []holidayDef // Name 为调休说明
}

// 2025 年国务院办公厅放假安排（历史数据）。
var def2025 = yearDef{
	Holidays: []holidayDef{
		{"元旦", "2025-01-01", "2025-01-01"},
		{"春节", "2025-01-28", "2025-02-04"},
		{"清明节", "2025-04-04", "2025-04-06"},
		{"劳动节", "2025-05-01", "2025-05-05"},
		{"端午节", "2025-05-31", "2025-06-02"},
		{"国庆节、中秋节", "2025-10-01", "2025-10-08"},
	},
	Workdays: []holidayDef{
		{"春节调休上班", "2025-01-26", "2025-01-26"},
		{"春节调休上班", "2025-02-08", "2025-02-08"},
		{"劳动节调休上班", "2025-04-27", "2025-04-27"},
		{"国庆节、中秋节调休上班", "2025-09-28", "2025-09-28"},
		{"国庆节、中秋节调休上班", "2025-10-11", "2025-10-11"},
	},
}

// 2026 年国务院办公厅放假安排（国办发明电〔2025〕7号）。
var def2026 = yearDef{
	Holidays: []holidayDef{
		{"元旦", "2026-01-01", "2026-01-03"},
		{"春节", "2026-02-15", "2026-02-23"},
		{"清明节", "2026-04-04", "2026-04-06"},
		{"劳动节", "2026-05-01", "2026-05-05"},
		{"端午节", "2026-06-19", "2026-06-21"},
		{"中秋节", "2026-09-25", "2026-09-27"},
		{"国庆节", "2026-10-01", "2026-10-07"},
	},
	Workdays: []holidayDef{
		{"元旦调休上班", "2026-01-04", "2026-01-04"},
		{"春节调休上班", "2026-02-14", "2026-02-14"},
		{"春节调休上班", "2026-02-28", "2026-02-28"},
		{"劳动节调休上班", "2026-05-09", "2026-05-09"},
		{"国庆节调休上班", "2026-09-20", "2026-09-20"},
		{"国庆节调休上班", "2026-10-10", "2026-10-10"},
	},
}

// 2027 年国务院办公厅放假安排（国办发明电〔2026〕10号）。
var def2027 = yearDef{
	Holidays: []holidayDef{
		{"元旦", "2027-01-01", "2027-01-03"},
		{"春节", "2027-02-05", "2027-02-13"},
		{"清明节", "2027-04-03", "2027-04-05"},
		{"劳动节", "2027-05-01", "2027-05-05"},
		{"端午节", "2027-06-09", "2027-06-09"},
		{"中秋节", "2027-09-15", "2027-09-15"},
		{"国庆节", "2027-10-01", "2027-10-07"},
	},
	Workdays: []holidayDef{
		{"春节调休上班", "2027-01-31", "2027-01-31"},
		{"春节调休上班", "2027-02-14", "2027-02-14"},
		{"劳动节调休上班", "2027-05-08", "2027-05-08"},
		{"国庆节调休上班", "2027-09-26", "2027-09-26"},
		{"国庆节调休上班", "2027-10-09", "2027-10-09"},
	},
}

// Service 无状态日历服务（内置数据不可变，可并发安全使用）。
type Service struct {
	holidays       map[string]string
	adjusted       map[string]string
	ranges         map[int][]HolidayRange
	supportedYears []int
	source         string
}

var defaultService = NewChinaService()

// NewChinaService 创建内置中国法定节假日日历服务。
func NewChinaService() *Service {
	s := &Service{
		holidays: make(map[string]string),
		adjusted: make(map[string]string),
		ranges:   make(map[int][]HolidayRange),
		source:   SourceChina,
	}
	for year, def := range map[int]yearDef{2025: def2025, 2026: def2026, 2027: def2027} {
		s.supportedYears = append(s.supportedYears, year)
		for _, h := range def.Holidays {
			start, err1 := time.ParseInLocation(dateLayout, h.Start, time.Local)
			end, err2 := time.ParseInLocation(dateLayout, h.End, time.Local)
			if err1 != nil || err2 != nil || end.Before(start) {
				continue
			}
			days := 0
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				s.holidays[d.Format(dateLayout)] = h.Name
				days++
			}
			s.ranges[year] = append(s.ranges[year], HolidayRange{
				Year: year, Name: h.Name, StartDate: h.Start, EndDate: h.End, Days: days,
			})
		}
		for _, w := range def.Workdays {
			start, err1 := time.ParseInLocation(dateLayout, w.Start, time.Local)
			end, err2 := time.ParseInLocation(dateLayout, w.End, time.Local)
			if err1 != nil || err2 != nil || end.Before(start) {
				continue
			}
			for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
				s.adjusted[d.Format(dateLayout)] = w.Name
			}
		}
	}
	sort.Ints(s.supportedYears)
	return s
}

// Default 返回默认中国日历服务。
func Default() *Service { return defaultService }

// SupportedYears 返回内置数据覆盖的年份。
func (s *Service) SupportedYears() []int {
	out := make([]int, len(s.supportedYears))
	copy(out, s.supportedYears)
	return out
}

// Source 返回数据源标识。
func (s *Service) Source() string { return s.source }

// Supported 判断某年是否有内置节假日数据。
func (s *Service) Supported(year int) bool {
	_, ok := s.ranges[year]
	return ok
}

// Day 返回指定时间所属自然日的日历信息（按时间本身的年月日）。
func (s *Service) Day(t time.Time) DayInfo {
	date := t.Format(dateLayout)
	weekday := int(t.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	actualWeekend := weekday >= 6
	info := DayInfo{
		Date: date, Weekday: weekday, IsWeekend: actualWeekend,
		Supported: s.Supported(t.Year()),
		Source:    SourceWeekdayFallback,
	}
	if info.Supported {
		info.Source = s.source
	}
	if name, ok := s.holidays[date]; ok && info.Supported {
		info.DayType = DayTypeHoliday
		info.IsHoliday = true
		info.HolidayName = name
		return info
	}
	if name, ok := s.adjusted[date]; ok && info.Supported {
		info.DayType = DayTypeAdjustedWorkday
		info.IsWorkday = true
		info.IsAdjustedWorkday = true
		if name != "" {
			info.HolidayName = name
		}
		return info
	}
	if actualWeekend {
		info.DayType = DayTypeWeekend
		return info
	}
	info.DayType = DayTypeWorkday
	info.IsWorkday = true
	return info
}

// ParseDate 解析 YYYY-MM-DD。
func ParseDate(raw string) (time.Time, error) {
	d, err := time.ParseInLocation(dateLayout, strings.TrimSpace(raw), time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("日期格式应为 YYYY-MM-DD: %s", raw)
	}
	return d, nil
}

// DayByDate 解析日期字符串并返回日历信息。
func (s *Service) DayByDate(date string) (DayInfo, error) {
	d, err := ParseDate(date)
	if err != nil {
		return DayInfo{}, err
	}
	return s.Day(d), nil
}

// IsWorkday 是否为工作日（含调休上班日，不含法定节假日）。
func (s *Service) IsWorkday(t time.Time) bool { return s.Day(t).IsWorkday }

// IsHoliday 是否为法定节假日。
func (s *Service) IsHoliday(t time.Time) bool { return s.Day(t).IsHoliday }

// IsWeekend 是否为自然周六/周日。
func (s *Service) IsWeekend(t time.Time) bool { return s.Day(t).IsWeekend }

// Month 返回指定年月每天日历信息。
func (s *Service) Month(year, month int) ([]DayInfo, error) {
	if year < 1 || year > 9999 || month < 1 || month > 12 {
		return nil, fmt.Errorf("year/month 非法: %d-%02d", year, month)
	}
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	next := start.AddDate(0, 1, 0)
	out := make([]DayInfo, 0, 31)
	for d := start; d.Before(next); d = d.AddDate(0, 0, 1) {
		out = append(out, s.Day(d))
	}
	return out, nil
}

// Range 返回 [from, to] 每天日历信息（含首尾，最多 366 天）。
func (s *Service) Range(from, to time.Time) ([]DayInfo, error) {
	if to.Before(from) {
		return nil, fmt.Errorf("to 不能早于 from")
	}
	days := int(to.Sub(from).Hours()/24) + 1
	if days <= 0 || days > 366 {
		return nil, fmt.Errorf("日期范围最多 366 天")
	}
	out := make([]DayInfo, 0, days)
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		out = append(out, s.Day(d))
	}
	return out, nil
}

// Holidays 返回指定年份内置法定节假日区间列表；无数据时返回空列表且 ok=false。
func (s *Service) Holidays(year int) ([]HolidayRange, bool) {
	ranges, ok := s.ranges[year]
	if !ok {
		return []HolidayRange{}, false
	}
	out := make([]HolidayRange, len(ranges))
	copy(out, ranges)
	return out, true
}
