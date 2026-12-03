-- finance M0-02 生产预检（只读）
-- 使用：psql -f scripts/finance-m0-02-preflight.sql
-- 执行 022 前必须先有非 CNY 账户在 2027-01-01 前的汇率。

-- 1. 非 CNY 账户清单
SELECT id, name, account_type, currency, balance
FROM zzz_asset_account
WHERE deleted = false AND currency <> 'CNY'
ORDER BY currency, id;

-- 2. 2027-01-01 前可用汇率
SELECT currency, rate_to_cny, rate_date
FROM zzz_asset_fx_rate
WHERE rate_date <= DATE '2027-01-01'
ORDER BY currency, rate_date DESC;

-- 3. 非 CNY 账户缺汇率检查（应返回 0 行）
SELECT a.id, a.name, a.currency
FROM zzz_asset_account a
WHERE a.deleted = false
  AND a.name <> '期初余额科目'
  AND a.balance <> 0
  AND a.currency <> 'CNY'
  AND NOT EXISTS (
    SELECT 1 FROM zzz_asset_fx_rate f
    WHERE f.currency = a.currency AND f.rate_date <= DATE '2027-01-01'
  );

-- 4. 账户余额汇总（期初净资产参考）
SELECT currency, COUNT(*) AS accounts, SUM(balance) AS total
FROM zzz_asset_account
WHERE deleted = false AND include_in_assets = true
GROUP BY currency
ORDER BY currency;

-- 5. 旧流水只读确认
SELECT COUNT(*) AS legacy_ledger_rows, MIN(occurred_at) AS first_at, MAX(occurred_at) AS last_at
FROM zzz_asset_ledger;

-- 6. 已应用迁移
SELECT version, name, applied_at
FROM _migrations
WHERE version >= 20
ORDER BY version;
