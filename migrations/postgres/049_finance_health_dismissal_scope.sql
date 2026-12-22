-- 049_finance_health_dismissal_scope.sql
-- 财务健康中心：忽略项按作用域隔离（global / user:<id>），避免普通用户忽略影响其他用户与管理员。

ALTER TABLE zzz_finance_health_dismissal
  ADD COLUMN IF NOT EXISTS scope_key VARCHAR(128) NOT NULL DEFAULT 'global';

UPDATE zzz_finance_health_dismissal
SET scope_key = 'global'
WHERE scope_key IS NULL OR scope_key = '';

COMMENT ON COLUMN zzz_finance_health_dismissal.scope_key IS '忽略作用域：global 全局（管理员）或 user:<id> 用户个人';
COMMENT ON TABLE zzz_finance_health_dismissal IS '财务健康中心：已忽略 finding（按 finding_key + data_hash + scope_key 绑定，数据变化后自动失效）';

DROP INDEX IF EXISTS uq_finance_health_dismissal;
CREATE UNIQUE INDEX IF NOT EXISTS uq_finance_health_dismissal
  ON zzz_finance_health_dismissal (finding_key, data_hash, scope_key);
CREATE INDEX IF NOT EXISTS idx_finance_health_dismissal_scope
  ON zzz_finance_health_dismissal (scope_key);
