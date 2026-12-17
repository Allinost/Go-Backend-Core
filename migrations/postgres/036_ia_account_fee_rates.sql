-- 036_ia_account_fee_rates.sql
-- 投资账户费率：ETF 佣金费率与额外费率（如过户费/规费），0.0005 = 万5。

ALTER TABLE zzz_ia_accounts ADD COLUMN IF NOT EXISTS etf_commission_rate NUMERIC(10,8) NOT NULL DEFAULT 0;
ALTER TABLE zzz_ia_accounts ADD COLUMN IF NOT EXISTS extra_fee_rate NUMERIC(10,8) NOT NULL DEFAULT 0;

COMMENT ON COLUMN zzz_ia_accounts.etf_commission_rate IS 'ETF 佣金费率，0.0005 = 万5，0 表示沿用 commission_rate';
COMMENT ON COLUMN zzz_ia_accounts.extra_fee_rate IS '额外费率（过户费/规费等），按成交金额叠加，0.00005 = 万0.5';
