package backup

import (
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// SeedPermissions 幂等创建备份模块权限点；默认仅管理员通配权限可调用。
func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("backup: RBAC 服务不可用")
	}
	existing, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("backup: 读取权限失败: %w", err)
	}
	have := make(map[string]bool, len(existing))
	for _, p := range existing {
		have[p.Name] = true
	}
	specs := map[string]string{
		"ops.backup.read":    "查看备份模块目录与任务记录",
		"ops.backup.execute": "创建模块化导出与执行恢复 dry-run",
	}
	for name := range specs {
		if have[name] {
			continue
		}
		action := strings.TrimPrefix(name, "ops.backup.")
		if _, err := rbac.CreatePermission(name, "ops.backup", action); err != nil {
			return fmt.Errorf("backup: 创建权限 %s 失败: %w", name, err)
		}
	}
	return nil
}
