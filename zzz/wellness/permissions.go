package wellness

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// PermissionSpecs 个人健康管理权限点规格。
var PermissionSpecs = []PermSpec{
	{Resource: "wellness", Action: "read", Desc: "查看个人健康档案、预算与健康寿命情景"},
	{Resource: "wellness", Action: "create", Desc: "创建个人健康档案、预算与情景"},
	{Resource: "wellness", Action: "update", Desc: "更新个人健康档案、预算与情景"},
	{Resource: "wellness", Action: "delete", Desc: "删除个人健康档案、预算与情景"},
}

type PermSpec struct {
	Resource string
	Action   string
	Desc     string
}

func (s PermSpec) Name() string { return s.Resource + "." + s.Action }

// SeedPermissions 幂等创建 wellness.* 权限点并补充 editor/viewer 默认角色。
func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("wellness: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("wellness: 读取权限失败: %w", err)
	}
	existing := make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	for _, spec := range PermissionSpecs {
		name := spec.Name()
		if _, ok := existing[name]; ok {
			continue
		}
		if _, err := rbac.CreatePermission(name, spec.Resource, spec.Action); err != nil {
			return fmt.Errorf("wellness: 创建权限 %s 失败: %w", name, err)
		}
	}
	perms, err = rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("wellness: 重新读取权限失败: %w", err)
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
		return fmt.Errorf("wellness: 读取角色失败: %w", err)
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
			return fmt.Errorf("wellness: 创建角色 %s 失败: %w", role, err)
		}
	}
	current, err := rbac.GetRolePermissions(role)
	if err != nil {
		return fmt.Errorf("wellness: 读取角色 %s 权限失败: %w", role, err)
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
		return fmt.Errorf("wellness: 分配角色 %s 权限失败: %w", role, err)
	}
	return nil
}
