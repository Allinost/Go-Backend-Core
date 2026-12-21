package calendar

import (
	"strconv"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	cal "github.com/Allinost/go-backend-core/internal/services/calendar"
	"github.com/gin-gonic/gin"
)

// Handler 基础日历 HTTP 处理器。
type Handler struct {
	svc *cal.Service
}

// NewHandler 创建 Handler。
func NewHandler(svc *cal.Service) *Handler {
	return &Handler{svc: svc}
}

// Day 查询单日日历信息。
// @Summary      单日日历
// @Description  返回指定日期的星期、是否工作日/周末/法定节假日、节假日名称与调休标记；未收录年份按工作日兜底并返回 supported=false。
// @Tags         calendar
// @Produce      json
// @Param        date  query  string  true  "日期 YYYY-MM-DD"
// @Success      200   {object}  response.Response{data=object{date=string,weekday=int,day_type=string,is_workday=bool,is_weekend=bool,is_holiday=bool,is_adjusted_workday=bool,holiday_name=string,supported=bool,source=string}}
// @Router       /calendar/day [get]
func (h *Handler) Day(c *gin.Context) {
	date := strings.TrimSpace(c.Query("date"))
	if date == "" {
		response.ParamErr(c, "缺少 date 参数（YYYY-MM-DD）")
		return
	}
	info, err := h.svc.DayByDate(date)
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	response.Success(c, info)
}

// Month 查询整月日历信息。
// @Summary      月度日历
// @Description  返回指定年月每天的日历信息，用于前端日历/优惠排期展示。
// @Tags         calendar
// @Produce      json
// @Param        year   query  int  true  "年份，如 2026"
// @Param        month  query  int  true  "月份 1-12"
// @Success      200    {object}  response.Response{data=object{year=int,month=int,items=[]object,supported=bool,supported_years=[]int,source=string}}
// @Router       /calendar/month [get]
func (h *Handler) Month(c *gin.Context) {
	year, err := strconv.Atoi(strings.TrimSpace(c.Query("year")))
	if err != nil {
		response.ParamErr(c, "year 必须为整数")
		return
	}
	month, err := strconv.Atoi(strings.TrimSpace(c.Query("month")))
	if err != nil {
		response.ParamErr(c, "month 必须为整数")
		return
	}
	items, err := h.svc.Month(year, month)
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	response.Success(c, gin.H{
		"year":            year,
		"month":           month,
		"items":           items,
		"supported":       h.svc.Supported(year),
		"supported_years": h.svc.SupportedYears(),
		"source":          h.svc.Source(),
	})
}

// Range 查询日期范围日历信息。
// @Summary      范围日历
// @Description  返回 [from,to] 每天的日历信息（含首尾，最多 366 天）。
// @Tags         calendar
// @Produce      json
// @Param        from  query  string  true  "开始日期 YYYY-MM-DD"
// @Param        to    query  string  true  "结束日期 YYYY-MM-DD"
// @Success      200   {object}  response.Response{data=object{from=string,to=string,days=int,items=[]object}}
// @Router       /calendar/range [get]
func (h *Handler) Range(c *gin.Context) {
	from, err := cal.ParseDate(c.Query("from"))
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	to, err := cal.ParseDate(c.Query("to"))
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.Range(from, to)
	if err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	response.Success(c, gin.H{
		"from":  from.Format("2006-01-02"),
		"to":    to.Format("2006-01-02"),
		"days":  len(items),
		"items": items,
	})
}

// Holidays 查询指定年份法定节假日区间。
// @Summary      节假日区间
// @Description  返回指定年份内置法定节假日区间；未收录年份返回 supported=false 与空列表。
// @Tags         calendar
// @Produce      json
// @Param        year  query  int  true  "年份，如 2026"
// @Success      200   {object}  response.Response{data=object{year=int,supported=bool,items=[]object,supported_years=[]int,source=string}}
// @Router       /calendar/holidays [get]
func (h *Handler) Holidays(c *gin.Context) {
	year, err := strconv.Atoi(strings.TrimSpace(c.Query("year")))
	if err != nil {
		response.ParamErr(c, "year 必须为整数")
		return
	}
	items, ok := h.svc.Holidays(year)
	response.Success(c, gin.H{
		"year":            year,
		"supported":       ok,
		"items":           items,
		"supported_years": h.svc.SupportedYears(),
		"source":          h.svc.Source(),
	})
}

// Meta 返回日历元信息。
// @Summary      日历元信息
// @Description  返回数据源、内置支持年份与当前服务时间。
// @Tags         calendar
// @Produce      json
// @Success      200  {object}  response.Response{data=object{source=string,supported_years=[]int,fallback_rule=string,today=object}}
// @Router       /calendar/meta [get]
func (h *Handler) Meta(c *gin.Context) {
	now := time.Now()
	response.Success(c, gin.H{
		"source":          h.svc.Source(),
		"supported_years": h.svc.SupportedYears(),
		"fallback_rule":   "未收录年份按周一至周五工作日兜底",
		"today":           h.svc.Day(now),
	})
}
