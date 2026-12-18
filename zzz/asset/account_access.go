package asset

import (
	"strconv"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/reqctx"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// accountAccess 对带 :id 的账户路由做主体/共享鉴权。
// 历史无主体账户、无成员主体保持兼容；管理员始终放行。
func (m *Module) accountAccess(write bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			c.Next()
			return
		}
		uid := reqctx.UserID(c)
		admin := m.rbac != nil && m.rbac.IsAdmin(reqctx.UintFromInt64(uid))
		var allowed bool
		if write {
			allowed, err = m.svc.CanWriteAccount(c.Request.Context(), id, uid, admin)
		} else {
			allowed, err = m.svc.CanReadAccount(c.Request.Context(), id, uid, admin)
		}
		if err != nil {
			response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "资产服务错误", err))
			c.Abort()
			return
		}
		if !allowed {
			response.FailCode(c, appErr.CodeForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}
