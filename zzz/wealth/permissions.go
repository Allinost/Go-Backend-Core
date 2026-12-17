package wealth

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// SeedPermissions 幂等创建统一财富总览权限点并补充 editor/viewer 默认角色。
func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("wealth: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("wealth: 读取权限失败: %w", err)
	}
	existing := make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	const name = "wealth.read"
	if _, ok := existing[name]; !ok {
		p, err := rbac.CreatePermission(name, "wealth", "read")
		if err != nil {
			return fmt.Errorf("wealth: 创建权限 %s 失败: %w", name, err)
		}
		existing[name] = *p
	}
	for _, role := range []string{"editor", "viewer"} {
		roles, err := rbac.ListRoles()
		if err != nil {
			return fmt.Errorf("wealth: 读取角色失败: %w", err)
		}
		found := false
		for _, r := range roles {
			if r.Name == role {
				found = true
				break
			}
		}
		if !found {
			if err := rbac.CreateRole(role); err != nil {
				return fmt.Errorf("wealth: 创建角色 %s 失败: %w", role, err)
			}
		}
		current, err := rbac.GetRolePermissions(role)
		if err != nil {
			return fmt.Errorf("wealth: 读取角色 %s 权限失败: %w", role, err)
		}
		have := false
		ids := make([]uint, 0, len(current)+1)
		for _, p := range current {
			ids = append(ids, p.ID)
			if p.Name == name {
				have = true
			}
		}
		if !have {
			ids = append(ids, existing[name].ID)
			if err := rbac.SetRolePermissions(role, ids); err != nil {
				return fmt.Errorf("wealth: 分配角色 %s 权限失败: %w", role, err)
			}
		}
	}
	return nil
}
