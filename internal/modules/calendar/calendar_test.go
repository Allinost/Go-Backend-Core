package calendar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/action"
	cal "github.com/Allinost/go-backend-core/internal/services/calendar"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newTestHandler() *Handler {
	return NewHandler(cal.NewChinaService())
}

func TestHandlerDayAndMonth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newTestHandler()

	r := gin.New()
	r.GET("/calendar/day", h.Day)
	r.GET("/calendar/month", h.Month)
	r.GET("/calendar/range", h.Range)
	r.GET("/calendar/holidays", h.Holidays)
	r.GET("/calendar/meta", h.Meta)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/day?date=2026-10-01", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"is_holiday":true`)
	require.Contains(t, w.Body.String(), "国庆节")

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/day", nil))
	require.Equal(t, http.StatusBadRequest, w.Code)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/month?year=2026&month=2", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"items"`)
	require.Contains(t, w.Body.String(), "春节调休上班")

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/month?year=2026&month=13", nil))
	require.Equal(t, http.StatusBadRequest, w.Code)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/range?from=2026-01-01&to=2026-01-04", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"is_adjusted_workday":true`)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/holidays?year=2030", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"supported":false`)

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/calendar/meta", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"supported_years":[2025,2026,2027]`)
}

func TestRegisterActions(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, cal.NewChinaService()))
	names := make([]string, 0, len(registry.List()))
	for _, def := range registry.List() {
		names = append(names, def.Name)
		require.False(t, def.Mutating)
		require.Equal(t, []string{"owner:read"}, def.Scopes)
	}
	for _, want := range []string{"calendar.day", "calendar.month", "calendar.range", "calendar.holidays", "calendar.meta"} {
		require.Contains(t, names, want)
	}

	def, ok := registry.Get("calendar.day")
	require.True(t, ok)
	data, err := def.Handler(context.Background(), action.Request{
		Params: json.RawMessage(`{"date":"2026-01-04"}`),
	})
	require.NoError(t, err)
	info, ok := data.(cal.DayInfo)
	require.True(t, ok)
	require.True(t, info.IsAdjustedWorkday)

	_, err = def.Handler(context.Background(), action.Request{Params: json.RawMessage(`{"date":`)})
	require.Error(t, err)
}
