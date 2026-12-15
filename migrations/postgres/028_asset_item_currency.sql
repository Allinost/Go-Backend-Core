-- 028_asset_item_currency.sql
-- 资产条目支持计费币种；续费属于消费，不再计入资产。

ALTER TABLE zzz_asset_item ADD COLUMN IF NOT EXISTS currency VARCHAR(8) NOT NULL DEFAULT 'CNY';

COMMENT ON COLUMN zzz_asset_item.currency IS '条目计费币种，默认 CNY';

UPDATE zzz_asset_item SET include_in_assets = false WHERE item_type = 'renewal';
