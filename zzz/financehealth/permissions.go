package financehealth

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// PermSpec 权限点规格。
type PermSpec struct {
	Resource string
	Action   string
	Desc     string
}

var PermissionSpecs = []PermSpec{
	{Resource: "finance.health", Action: "read", Desc: "查看财务健康检查与 finding"},
	{Resource: "finance.health", Action: "update", Desc: "执行检查、忽略 finding 与安全自动修复"},
}

// SeedPermissions 幂等播种权限点与 editor/viewer 默认权限，保留既有自定义授权。
func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("financehealth: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("financehealth: 读取权限失败: %w", err)
	}
	existing := make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	for _, spec := range PermissionSpecs {
		name := spec.Resource + "." + spec.Action
		if _, ok := existing[name]; ok {
			continue
		}
		if _, err := rbac.CreatePermission(name, spec.Resource, spec.Action); err != nil {
			return fmt.Errorf("financehealth: 创建权限 %s 失败: %w", name, err)
		}
	}
	perms, err = rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("financehealth: 重新读取权限失败: %w", err)
	}
	existing = make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	if err := ensureRole(rbac, existing, "editor", func(s PermSpec) bool { return true }); err != nil {
		return err
	}
	return ensureRole(rbac, existing, "viewer", func(s PermSpec) bool { return s.Action == "read" })
}

func ensureRole(rbac *auth.RBACService, existing map[string]auth.Permission, role string, filter func(PermSpec) bool) error {
	roles, err := rbac.ListRoles()
	if err != nil {
		return fmt.Errorf("financehealth: 读取角色失败: %w", err)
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
			return fmt.Errorf("financehealth: 创建角色 %s 失败: %w", role, err)
		}
	}
	current, err := rbac.GetRolePermissions(role)
	if err != nil {
		return fmt.Errorf("financehealth: 读取角色 %s 权限失败: %w", role, err)
	}
	ids := make([]uint, 0, len(current))
	have := make(map[uint]bool, len(current))
	for _, p := range current {
		ids = append(ids, p.ID)
		have[p.ID] = true
	}
	changed := false
	for _, spec := range PermissionSpecs {
		if !filter(spec) {
			continue
		}
		if p, ok := existing[spec.Name()]; ok && !have[p.ID] {
			ids = append(ids, p.ID)
			have[p.ID] = true
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if err := rbac.SetRolePermissions(role, ids); err != nil {
		return fmt.Errorf("financehealth: 分配角色 %s 权限失败: %w", role, err)
	}
	return nil
}

func (s PermSpec) Name() string { return s.Resource + "." + s.Action }
