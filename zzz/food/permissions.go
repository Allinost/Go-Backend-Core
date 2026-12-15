package food

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

// PermSpec 权限点规格。
type PermSpec struct {
	Resource string
	Action   string
	Name     string
	Desc     string
}

// PermissionSpecs 美食管理权限矩阵。
var PermissionSpecs = []PermSpec{
	{Resource: "food.merchant", Action: "read", Desc: "查看店铺/分店/标签"},
	{Resource: "food.merchant", Action: "create", Desc: "新建店铺/分店/标签"},
	{Resource: "food.merchant", Action: "update", Desc: "修改店铺/分店/标签"},
	{Resource: "food.merchant", Action: "delete", Desc: "删除店铺/分店/标签"},
	{Resource: "food.offer", Action: "read", Desc: "查看团购/外卖/优惠/推荐/低价日历"},
	{Resource: "food.offer", Action: "create", Desc: "新建优惠"},
	{Resource: "food.offer", Action: "update", Desc: "修改优惠"},
	{Resource: "food.offer", Action: "delete", Desc: "删除优惠"},
	{Resource: "food.stored_value", Action: "read", Desc: "查看储值卡/流水"},
	{Resource: "food.stored_value", Action: "create", Desc: "新建储值卡/充值/消费"},
	{Resource: "food.stored_value", Action: "update", Desc: "修改储值卡"},
	{Resource: "food.stored_value", Action: "delete", Desc: "删除储值卡"},
	{Resource: "food.recipe", Action: "read", Desc: "查看菜谱/菜单/构建器"},
	{Resource: "food.recipe", Action: "create", Desc: "新建菜谱/复制/模板"},
	{Resource: "food.recipe", Action: "update", Desc: "修改菜谱/图/用量"},
	{Resource: "food.recipe", Action: "delete", Desc: "删除菜谱"},
	{Resource: "food.history", Action: "read", Desc: "查看美食历史与回顾统计"},
	{Resource: "food.history", Action: "create", Desc: "记录/导入吃过的团购、外卖或自制菜"},
	{Resource: "food.history", Action: "update", Desc: "修改美食历史评分与评价"},
	{Resource: "food.history", Action: "delete", Desc: "删除美食历史"},
}

func init() {
	for i := range PermissionSpecs {
		PermissionSpecs[i].Name = PermissionSpecs[i].Resource + "." + PermissionSpecs[i].Action
	}
}

// SeedPermissions 幂等播种权限与 editor/viewer 默认角色。
func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("food: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("food: 读取权限失败: %w", err)
	}
	existing := make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	for _, spec := range PermissionSpecs {
		if _, ok := existing[spec.Name]; ok {
			continue
		}
		if _, err := rbac.CreatePermission(spec.Name, spec.Resource, spec.Action); err != nil {
			return fmt.Errorf("food: 创建权限 %s 失败: %w", spec.Name, err)
		}
	}
	perms, err = rbac.ListPermissions()
	if err != nil {
		return fmt.Errorf("food: 重新读取权限失败: %w", err)
	}
	existing = make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	if err := ensureRole(rbac, existing, "editor", func(spec PermSpec) bool {
		return spec.Action != "delete"
	}); err != nil {
		return err
	}
	return ensureRole(rbac, existing, "viewer", func(spec PermSpec) bool {
		return spec.Action == "read"
	})
}

func ensureRole(rbac *auth.RBACService, existing map[string]auth.Permission, role string, filter func(PermSpec) bool) error {
	roles, err := rbac.ListRoles()
	if err != nil {
		return fmt.Errorf("food: 读取角色失败: %w", err)
	}
	roleExists := false
	for _, r := range roles {
		if r.Name == role {
			roleExists = true
			break
		}
	}
	if !roleExists {
		if err := rbac.CreateRole(role); err != nil {
			return fmt.Errorf("food: 创建角色 %s 失败: %w", role, err)
		}
	}
	ids := []uint{}
	seen := map[uint]bool{}
	if roleExists {
		// 保留管理员对默认角色的自定义授权，只补齐新增的默认权限点。
		current, err := rbac.GetRolePermissions(role)
		if err != nil {
			return fmt.Errorf("food: 读取角色 %s 权限失败: %w", role, err)
		}
		for _, p := range current {
			if !seen[p.ID] {
				seen[p.ID] = true
				ids = append(ids, p.ID)
			}
		}
	}
	for _, spec := range PermissionSpecs {
		if !filter(spec) {
			continue
		}
		if p, ok := existing[spec.Name]; ok && !seen[p.ID] {
			seen[p.ID] = true
			ids = append(ids, p.ID)
		}
	}
	if err := rbac.SetRolePermissions(role, ids); err != nil {
		return fmt.Errorf("food: 分配角色 %s 权限失败: %w", role, err)
	}
	return nil
}
