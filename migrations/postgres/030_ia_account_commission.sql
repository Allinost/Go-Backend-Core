-- 030_ia_account_commission.sql
-- 投资账户交易费率（佣金），0.0005 表示万 5。

ALTER TABLE zzz_ia_accounts ADD COLUMN IF NOT EXISTS commission_rate NUMERIC(10,8) NOT NULL DEFAULT 0;

COMMENT ON COLUMN zzz_ia_accounts.commission_rate IS '交易佣金费率，0.0005 = 万5';
