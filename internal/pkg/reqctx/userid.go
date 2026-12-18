package reqctx

import (
	"math"

	"github.com/gin-gonic/gin"
)

// UserIDUint 返回认证中间件写入的当前用户 ID 原始 uint 值。
func UserIDUint(c *gin.Context) uint {
	return c.GetUint("user_id")
}

// UserID 返回当前用户 int64 ID；数据库自增主键不会超过 MaxInt64，越界按 0 处理。
func UserID(c *gin.Context) int64 {
	return Int64FromUint(UserIDUint(c))
}

// Int64FromUint 将 uint 安全转换为 int64，超出 int64 范围返回 0。
func Int64FromUint(v uint) int64 {
	if v > math.MaxInt64 {
		return 0
	}
	return int64(v) // #nosec G115 -- range checked above
}

// UintFromInt64 将非负 int64 安全转换为 uint，负数返回 0。
func UintFromInt64(v int64) uint {
	if v < 0 {
		return 0
	}
	return uint(v) // #nosec G115 -- non-negative after check
}
