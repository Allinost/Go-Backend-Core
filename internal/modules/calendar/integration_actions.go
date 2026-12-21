package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
	cal "github.com/Allinost/go-backend-core/internal/services/calendar"
)

// RegisterActions 将基础日历只读查询注册为 MCP/集成动作。
func RegisterActions(registry *action.Registry, svc *cal.Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	defs := []action.Definition{
		{
			Name:        "calendar.day",
			Description: "查询单日日历（星期、工作日/周末/法定节假日、节假日名称、调休标记），参数 {date:'YYYY-MM-DD'}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(_ context.Context, req action.Request) (any, error) {
				var p struct {
					Date string `json:"date"`
				}
				if err := decodeCalendarParams(req, &p); err != nil {
					return nil, err
				}
				if p.Date == "" {
					return nil, fmt.Errorf("date 不能为空")
				}
				return svc.DayByDate(p.Date)
			},
		},
		{
			Name:        "calendar.month",
			Description: "查询整月日历，参数 {year:2026, month:1-12}，返回每天工作日/周末/节假日/调休信息",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(_ context.Context, req action.Request) (any, error) {
				var p struct {
					Year  int `json:"year"`
					Month int `json:"month"`
				}
				if err := decodeCalendarParams(req, &p); err != nil {
					return nil, err
				}
				items, err := svc.Month(p.Year, p.Month)
				if err != nil {
					return nil, err
				}
				return map[string]any{
					"year": p.Year, "month": p.Month, "items": items,
					"supported": svc.Supported(p.Year), "source": svc.Source(),
				}, nil
			},
		},
		{
			Name:        "calendar.range",
			Description: "查询日期范围日历，参数 {from:'YYYY-MM-DD', to:'YYYY-MM-DD'}，最多 366 天",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(_ context.Context, req action.Request) (any, error) {
				var p struct {
					From string `json:"from"`
					To   string `json:"to"`
				}
				if err := decodeCalendarParams(req, &p); err != nil {
					return nil, err
				}
				from, err := cal.ParseDate(p.From)
				if err != nil {
					return nil, err
				}
				to, err := cal.ParseDate(p.To)
				if err != nil {
					return nil, err
				}
				items, err := svc.Range(from, to)
				if err != nil {
					return nil, err
				}
				return map[string]any{"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "items": items}, nil
			},
		},
		{
			Name:        "calendar.holidays",
			Description: "查询指定年份中国法定节假日区间，参数 {year:2026}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(_ context.Context, req action.Request) (any, error) {
				var p struct {
					Year int `json:"year"`
				}
				if err := decodeCalendarParams(req, &p); err != nil {
					return nil, err
				}
				items, ok := svc.Holidays(p.Year)
				return map[string]any{
					"year": p.Year, "supported": ok, "items": items, "source": svc.Source(),
				}, nil
			},
		},
		{
			Name:        "calendar.meta",
			Description: "查询日历数据源、内置支持年份与今日日历信息",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(_ context.Context, _ action.Request) (any, error) {
				return map[string]any{
					"source":          svc.Source(),
					"supported_years": svc.SupportedYears(),
					"today":           svc.Day(time.Now()),
				}, nil
			},
		},
	}
	for _, def := range defs {
		if err := registry.Register(def); err != nil {
			return err
		}
	}
	return nil
}

func decodeCalendarParams(req action.Request, out any) error {
	if len(req.Params) == 0 || string(req.Params) == "null" {
		return nil
	}
	if err := json.Unmarshal(req.Params, out); err != nil {
		return fmt.Errorf("参数解析失败: %w", err)
	}
	return nil
}
