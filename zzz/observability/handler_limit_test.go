package observability

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAlertsRejectsInvalidLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(nil, nil, nil)
	for _, query := range []string{"0", "-1", "201", "abc"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/ops/observability/alerts?limit="+query, nil)
		h.Alerts(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("limit=%s: status=%d want 400 body=%s", query, w.Code, w.Body.String())
		}
	}
}
