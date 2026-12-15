-- 029_asset_stored_value_bridge.sql
-- 资产储值与美食储值打通；订阅续费增加开销来源。

ALTER TABLE zzz_asset_item ADD COLUMN IF NOT EXISTS food_card_id BIGINT REFERENCES zzz_food_stored_value (id);
ALTER TABLE zzz_asset_item ADD COLUMN IF NOT EXISTS funding_type VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE zzz_asset_item ADD COLUMN IF NOT EXISTS funding_id BIGINT;

COMMENT ON COLUMN zzz_asset_item.food_card_id IS '关联的美食储值卡 ID；关联后余额双向同步';
COMMENT ON COLUMN zzz_asset_item.funding_type IS '订阅开销来源类型：account/asset_item/food_card';
COMMENT ON COLUMN zzz_asset_item.funding_id IS '订阅开销来源 ID';

CREATE INDEX IF NOT EXISTS idx_asset_item_food_card ON zzz_asset_item (food_card_id) WHERE deleted = false AND food_card_id IS NOT NULL;
