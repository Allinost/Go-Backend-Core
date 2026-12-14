package asset

import (
	"fmt"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

type PermSpec struct {
	Resource string
	Action   string
	Name     string
	Desc     string
}

var PermissionSpecs = []PermSpec{
	{Resource: "asset.category", Action: "read", Desc: "查看资产分类"},
	{Resource: "asset.category", Action: "create", Desc: "新建资产分类"},
	{Resource: "asset.category", Action: "update", Desc: "修改资产分类"},
	{Resource: "asset.category", Action: "delete", Desc: "删除资产分类"},
	{Resource: "asset.account", Action: "read", Desc: "查看资产账户"},
	{Resource: "asset.account", Action: "create", Desc: "新建资产账户"},
	{Resource: "asset.account", Action: "update", Desc: "修改资产账户"},
	{Resource: "asset.account", Action: "delete", Desc: "删除资产账户"},
	{Resource: "asset.item", Action: "read", Desc: "查看储值/续费/固定资产条目"},
	{Resource: "asset.item", Action: "create", Desc: "新建资产条目"},
	{Resource: "asset.item", Action: "update", Desc: "修改资产条目"},
	{Resource: "asset.item", Action: "delete", Desc: "删除资产条目"},
	{Resource: "asset.ledger", Action: "read", Desc: "查看收支/转账流水"},
	{Resource: "asset.ledger", Action: "create", Desc: "新建流水"},
	{Resource: "asset.ledger", Action: "update", Desc: "修改流水"},
	{Resource: "asset.ledger", Action: "delete", Desc: "删除流水"},
	{Resource: "asset.valuation", Action: "read", Desc: "查看估值历史"},
	{Resource: "asset.valuation", Action: "create", Desc: "写入估值"},
	{Resource: "asset.report", Action: "read", Desc: "查看资产总览/账单统计/图表数据"},
	{Resource: "asset.report", Action: "update", Desc: "生成资产快照"},
	{Resource: "asset.fx", Action: "read", Desc: "查看汇率"},
	{Resource: "asset.fx", Action: "update", Desc: "维护汇率"},
	{Resource: "asset.chart", Action: "read", Desc: "查看图表偏好"},
	{Resource: "asset.chart", Action: "update", Desc: "保存图表偏好"},
	{Resource: "asset.retirement", Action: "read", Desc: "查看/模拟退休方案"},
	{Resource: "asset.retirement", Action: "create", Desc: "新建退休方案"},
	{Resource: "asset.retirement", Action: "update", Desc: "修改退休方案"},
	{Resource: "asset.retirement", Action: "delete", Desc: "删除退休方案"},
	{Resource: "asset.subject", Action: "read", Desc: "查看财务主体"},
	{Resource: "asset.subject", Action: "create", Desc: "新建财务主体"},
	{Resource: "asset.subject", Action: "update", Desc: "修改财务主体"},
	{Resource: "asset.subject", Action: "delete", Desc: "删除财务主体"},
	{Resource: "asset.share", Action: "read", Desc: "查看账户共享"},
	{Resource: "asset.share", Action: "create", Desc: "新增账户共享"},
	{Resource: "asset.share", Action: "delete", Desc: "移除账户共享"},
	{Resource: "asset.journal", Action: "read", Desc: "查看记账凭证"},
	{Resource: "asset.journal", Action: "create", Desc: "创建记账凭证"},
	{Resource: "asset.journal", Action: "delete", Desc: "作废记账凭证"},
	{Resource: "asset.trash", Action: "read", Desc: "查看凭证回收站"},
	{Resource: "asset.trash", Action: "delete", Desc: "清理凭证回收站"},
	{Resource: "asset.budget", Action: "read", Desc: "查看预算"},
	{Resource: "asset.budget", Action: "create", Desc: "新建预算"},
	{Resource: "asset.budget", Action: "update", Desc: "修改预算"},
	{Resource: "asset.budget", Action: "delete", Desc: "删除预算"},
	{Resource: "asset.rule", Action: "read", Desc: "查看分类规则"},
	{Resource: "asset.rule", Action: "create", Desc: "新建分类规则"},
	{Resource: "asset.rule", Action: "update", Desc: "修改分类规则"},
	{Resource: "asset.rule", Action: "delete", Desc: "删除分类规则"},
	{Resource: "asset.reminder", Action: "read", Desc: "查看财务提醒"},
	{Resource: "asset.reminder", Action: "update", Desc: "处理财务提醒"},
	{Resource: "asset.insurance", Action: "read", Desc: "查看保险保单"},
	{Resource: "asset.insurance", Action: "create", Desc: "新建保险保单"},
	{Resource: "asset.insurance", Action: "update", Desc: "修改保险保单与缴费"},
	{Resource: "asset.insurance", Action: "delete", Desc: "删除保险保单"},
}

func init() {
	for i := range PermissionSpecs {
		PermissionSpecs[i].Name = PermissionSpecs[i].Resource + "." + PermissionSpecs[i].Action
	}
}

func SeedPermissions(rbac *auth.RBACService) error {
	if rbac == nil {
		return fmt.Errorf("asset: RBAC 服务不可用")
	}
	perms, err := rbac.ListPermissions()
	if err != nil {
		return err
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
			return fmt.Errorf("asset: 创建权限 %s 失败: %w", spec.Name, err)
		}
	}
	perms, err = rbac.ListPermissions()
	if err != nil {
		return err
	}
	existing = make(map[string]auth.Permission, len(perms))
	for _, p := range perms {
		existing[p.Name] = p
	}
	if err := ensureRole(rbac, existing, "editor", func(s PermSpec) bool { return s.Action != "delete" }); err != nil {
		return err
	}
	return ensureRole(rbac, existing, "viewer", func(s PermSpec) bool { return s.Action == "read" })
}

func ensureRole(rbac *auth.RBACService, existing map[string]auth.Permission, role string, filter func(PermSpec) bool) error {
	roles, err := rbac.ListRoles()
	if err != nil {
		return err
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
			return err
		}
	}
	current, err := rbac.GetRolePermissions(role)
	if err != nil {
		return err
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
		if p, ok := existing[spec.Name]; ok && !have[p.ID] {
			ids = append(ids, p.ID)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	// 只补充缺失权限，保留其他模块给同名角色授予的权限。
	return rbac.SetRolePermissions(role, ids)
}
