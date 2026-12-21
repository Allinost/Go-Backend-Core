package asset

import (
	"testing"

	"github.com/Allinost/go-backend-core/zzz/financehealth"
	"github.com/Allinost/go-backend-core/zzz/goals"
	"github.com/Allinost/go-backend-core/zzz/rebalance"
	ret "github.com/Allinost/go-backend-core/zzz/retirement"
	"github.com/Allinost/go-backend-core/zzz/wealth"
	"github.com/gin-gonic/gin"
)

func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{
		h:          NewHandler(nil),
		retireH:    &ret.Handler{},
		goalsH:     &goals.Handler{},
		wealthH:    &wealth.Handler{},
		rebalanceH: &rebalance.Handler{},
		financeH:   &financehealth.Handler{},
		authMW:     func(c *gin.Context) { c.Next() },
	}
	r := gin.New()
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("register routes panic: %v", rec)
		}
	}()
	m.RegisterRoutes(r.Group("/api/v1/zzz-asset"))

	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/zzz-asset/goals",
		"POST /api/v1/zzz-asset/goals",
		"PUT /api/v1/zzz-asset/goals/:id/shares",
		"GET /api/v1/zzz-asset/goals/:id/export.csv",
		"GET /api/v1/zzz-asset/wealth/overview",
		"GET /api/v1/zzz-asset/rebalance/profiles",
		"PUT /api/v1/zzz-asset/rebalance/profiles/:id/targets",
		"GET /api/v1/zzz-asset/rebalance/profiles/:id/worksheet.csv",
		"GET /api/v1/zzz-asset/financehealth/findings",
		"POST /api/v1/zzz-asset/financehealth/findings/fix",
		"GET /api/v1/zzz-asset/retirement/plans",
	} {
		if !got[want] {
			t.Fatalf("missing route %s", want)
		}
	}
}
