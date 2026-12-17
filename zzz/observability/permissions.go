package observability

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

type PermSpec struct {
	Resource string
	Action   string
	Desc     string
}

var PermissionSpecs = []PermSpec{
	{Resource: "observability", Action: "read", Desc: "查看可观测性状态、告警记录与指标"},
	{Resource: "observability", Action: "update", Desc: "触发告警扫描"},
}

func (s PermSpec) Name() string { return s.Resource + "." + s.Action }

func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("observability: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("observability: 读取权限失败: %w", err)
	}
	existing := make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	for _, spec := range PermissionSpecs {
		if _, ok := existing[spec.Name()]; ok {
			continue
		}
		if _, err := rbac.CreatePermission(spec.Name(), spec.Resource, spec.Action); err != nil {
			return fmt.Errorf("observability: 创建权限 %s 失败: %w", spec.Name(), err)
		}
	}
	perms, err = rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("observability: 重新读取权限失败: %w", err)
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
		return fmt.Errorf("observability: 读取角色失败: %w", err)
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
			return fmt.Errorf("observability: 创建角色 %s 失败: %w", role, err)
		}
	}
	current, err := rbac.GetRolePermissions(role)
	if err != nil {
		return fmt.Errorf("observability: 读取角色 %s 权限失败: %w", role, err)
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
		return fmt.Errorf("observability: 分配角色 %s 权限失败: %w", role, err)
	}
	return nil
}
