package asset

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRegisterRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{
		h:      NewHandler(nil),
		authMW: func(c *gin.Context) { c.Next() },
	}
	r := gin.New()
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("register routes panic: %v", rec)
		}
	}()
	m.RegisterRoutes(r.Group("/api/v1/zzz-asset"))
}
