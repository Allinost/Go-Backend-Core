-- 015_asset_ia_ref.sql
-- 资产账户与投资分析账户关联：ia 账户主键为 UUID 字符串（VARCHAR(36)），
-- 原 zzz_asset_account.ia_account_id 为 BIGINT，改为 VARCHAR(36) 才能正确建立业务关联。

ALTER TABLE zzz_asset_account
  ALTER COLUMN ia_account_id TYPE VARCHAR(36) USING ia_account_id::text;

COMMENT ON COLUMN zzz_asset_account.ia_account_id IS '关联投资分析账户 zzz_ia_accounts.id（UUID）';
