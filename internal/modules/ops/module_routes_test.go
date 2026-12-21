package ops

import (
	"testing"

	"github.com/Allinost/go-backend-core/zzz/observability"
	"github.com/gin-gonic/gin"
)

func TestRegisterRoutesIncludesObservabilitySubroutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{
		h:      NewHandler(nil),
		obsH:   &observability.Handler{},
		authMW: func(c *gin.Context) { c.Next() },
	}
	r := gin.New()
	m.RegisterRoutes(r.Group("/api/v1/ops"))

	got := map[string]bool{}
	for _, route := range r.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/ops/observability/status",
		"GET /api/v1/ops/observability/alerts",
		"POST /api/v1/ops/observability/alerts/scan",
		"GET /api/v1/ops/observability/metrics",
		"GET /api/v1/ops/status",
	} {
		if !got[want] {
			t.Fatalf("missing route %s", want)
		}
	}
}
