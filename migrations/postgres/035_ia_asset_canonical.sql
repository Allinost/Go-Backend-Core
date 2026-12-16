-- 035_ia_asset_canonical.sql
-- IA 资产主数据：canonical ticker、MIC、资产分类、地区与 Provider symbol override。

ALTER TABLE zzz_ia_assets ADD COLUMN IF NOT EXISTS canonical_ticker VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE zzz_ia_assets ADD COLUMN IF NOT EXISTS mic VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE zzz_ia_assets ADD COLUMN IF NOT EXISTS asset_class VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE zzz_ia_assets ADD COLUMN IF NOT EXISTS region VARCHAR(16) NOT NULL DEFAULT '';
ALTER TABLE zzz_ia_assets ADD COLUMN IF NOT EXISTS provider_symbols JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN zzz_ia_assets.canonical_ticker IS '规范化标的标识，如 600519.SH / 000001.SZ / 00700.HK / AAPL.US';
COMMENT ON COLUMN zzz_ia_assets.mic IS 'ISO 10383 MIC 交易场所代码，如 XSHG / XSHE / XHKG';
COMMENT ON COLUMN zzz_ia_assets.asset_class IS '统一资产分类：equity / etf / fund / cash / fixed_income 等';
COMMENT ON COLUMN zzz_ia_assets.region IS '资产地区：CN / HK / US 等';
COMMENT ON COLUMN zzz_ia_assets.provider_symbols IS '行情 Provider 自定义 symbol 映射，如 {"eastmoney":"1.600519","tencent":"sh600519"}';

UPDATE zzz_ia_assets SET canonical_ticker = CASE market
    WHEN 'CN-SH' THEN code || '.SH'
    WHEN 'CN-SZ' THEN code || '.SZ'
    WHEN 'HK' THEN code || '.HK'
    WHEN 'US' THEN UPPER(code) || '.US'
    ELSE code
  END
WHERE canonical_ticker = '';

UPDATE zzz_ia_assets SET mic = CASE market
    WHEN 'CN-SH' THEN 'XSHG'
    WHEN 'CN-SZ' THEN 'XSHE'
    WHEN 'HK' THEN 'XHKG'
    ELSE ''
  END
WHERE mic = '';

UPDATE zzz_ia_assets SET asset_class = CASE asset_type
    WHEN 'stock' THEN 'equity'
    WHEN 'etf' THEN 'etf'
    WHEN 'fund' THEN 'fund'
    WHEN 'deposit' THEN 'cash'
    WHEN 'wealth' THEN 'fixed_income'
    ELSE asset_type
  END
WHERE asset_class = '';

UPDATE zzz_ia_assets SET region = CASE market
    WHEN 'CN-SH' THEN 'CN'
    WHEN 'CN-SZ' THEN 'CN'
    WHEN 'HK' THEN 'HK'
    WHEN 'US' THEN 'US'
    ELSE ''
  END
WHERE region = '';

CREATE INDEX IF NOT EXISTS idx_ia_assets_canonical_ticker ON zzz_ia_assets (canonical_ticker) WHERE canonical_ticker <> '';
CREATE INDEX IF NOT EXISTS idx_ia_assets_mic ON zzz_ia_assets (mic) WHERE mic <> '';
CREATE INDEX IF NOT EXISTS idx_ia_assets_class ON zzz_ia_assets (asset_class, asset_type) WHERE status = 'active';
