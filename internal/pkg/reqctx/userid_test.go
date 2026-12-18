package reqctx

import (
	"math"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserIDConversions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c := gin.CreateTestContextOnly(nil, gin.New())
	c.Set("user_id", uint(42))
	if got := UserID(c); got != 42 {
		t.Fatalf("UserID=%d want 42", got)
	}
	if got := UserIDUint(c); got != 42 {
		t.Fatalf("UserIDUint=%d want 42", got)
	}
	if got := Int64FromUint(uint(math.MaxInt64)); got != math.MaxInt64 {
		t.Fatalf("Int64FromUint(MaxInt64)=%d", got)
	}
	if got := Int64FromUint(uint(math.MaxInt64) + 1); got != 0 {
		t.Fatalf("Int64FromUint(overflow)=%d want 0", got)
	}
	if got := UintFromInt64(-1); got != 0 {
		t.Fatalf("UintFromInt64(-1)=%d want 0", got)
	}
	if got := UintFromInt64(42); got != 42 {
		t.Fatalf("UintFromInt64(42)=%d want 42", got)
	}
}
