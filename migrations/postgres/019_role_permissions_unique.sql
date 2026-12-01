-- 019_role_permissions_unique.sql
-- RBAC 角色权限关联去重：迁移 V2 数据时按 (role, permission_id) 幂等。
CREATE UNIQUE INDEX IF NOT EXISTS uk_role_permissions_role_permission
  ON role_permissions (role, permission_id);
