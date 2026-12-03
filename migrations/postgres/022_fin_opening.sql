-- 022_fin_opening.sql
-- 财务域 M0：把现有账户余额转成 2027-01-01 期初分录
-- 目标：迁移后 任意账户 余额 = SUM(posting.amount)
-- 注意：本文件注释与字符串中不得出现英文分号
-- 本迁移依赖 020 与 021 已执行

INSERT INTO zzz_fin_subject (name, subject_type, parent_id, owner_user_id, currency, include_in_stats, sort_order, status, note)
SELECT '默认主体', 'person', NULL, NULL, 'CNY', true, 0, 'active', '迁移自动创建'
WHERE NOT EXISTS (SELECT 1 FROM zzz_fin_subject s WHERE s.name = '默认主体' AND s.deleted = false);

INSERT INTO zzz_asset_account (name, account_type, institution, currency, last4, balance, available_balance, include_in_assets, liquidity_class, status, note, deleted, created_by, updated_by)
SELECT '期初余额科目', 'other', '', 'CNY', '', 0, NULL, false, 'fixed', 'active', '复式记账对手方科目 系统保留', false, 'migration', 'migration'
WHERE NOT EXISTS (SELECT 1 FROM zzz_asset_account a WHERE a.name = '期初余额科目' AND a.deleted = false);

UPDATE zzz_asset_account
SET subject_id = (SELECT id FROM zzz_fin_subject WHERE name = '默认主体' AND deleted = false ORDER BY id LIMIT 1)
WHERE subject_id IS NULL AND deleted = false;

-- 非 CNY 账户缺少 2027-01-01 前汇率时直接失败，禁止按 1 比 1 静默折算。
DO $$
DECLARE
  missing TEXT
  ;
BEGIN
  SELECT string_agg(format('%s(%s,%s)', a.id, a.name, a.currency), ', ')
    INTO missing
  FROM zzz_asset_account a
  WHERE a.deleted = false
    AND a.name <> '期初余额科目'
    AND a.balance <> 0
    AND a.currency <> 'CNY'
    AND NOT EXISTS (
      SELECT 1 FROM zzz_asset_fx_rate f
      WHERE f.currency = a.currency AND f.rate_date <= DATE '2027-01-01'
    )
  ;
  IF missing IS NOT NULL THEN
    RAISE EXCEPTION '缺少 2027-01-01 前汇率，无法生成期初分录: %', missing
    ;
  END IF
  ;
END
$$;

INSERT INTO zzz_asset_journal (subject_id, entry_type, occurred_at, posted_at, category_id, note, source, external_id, status, created_by)
SELECT
  a.subject_id,
  'revalue',
  make_timestamptz(2027, 1, 1, 0, 0, 0, 'Asia/Shanghai'),
  make_timestamptz(2027, 1, 1, 0, 0, 0, 'Asia/Shanghai'),
  (SELECT id FROM zzz_asset_category WHERE name = '期初余额' AND deleted = false ORDER BY id LIMIT 1),
  '期初余额导入',
  'migration',
  'opening-' || a.id,
  'posted',
  'migration'
FROM zzz_asset_account a
WHERE a.deleted = false
  AND a.name <> '期初余额科目'
  AND a.balance <> 0
  AND NOT EXISTS (
    SELECT 1 FROM zzz_asset_journal j
    WHERE j.source = 'migration' AND j.external_id = 'opening-' || a.id
  );

INSERT INTO zzz_asset_posting (journal_id, account_id, amount, currency, amount_cny, category_id, memo)
SELECT
  j.id,
  a.id,
  a.balance,
  a.currency,
  a.balance * CASE
    WHEN a.currency = 'CNY' THEN 1
    ELSE (
      SELECT f.rate_to_cny FROM zzz_asset_fx_rate f
      WHERE f.currency = a.currency AND f.rate_date <= DATE '2027-01-01'
      ORDER BY f.rate_date DESC, f.id DESC LIMIT 1
    )
  END,
  j.category_id,
  '期初余额'
FROM zzz_asset_journal j
JOIN zzz_asset_account a ON j.external_id = 'opening-' || a.id
WHERE j.source = 'migration'
  AND NOT EXISTS (SELECT 1 FROM zzz_asset_posting p WHERE p.journal_id = j.id AND p.account_id = a.id);

INSERT INTO zzz_asset_posting (journal_id, account_id, amount, currency, amount_cny, category_id, memo)
SELECT
  j.id,
  (SELECT id FROM zzz_asset_account WHERE name = '期初余额科目' AND deleted = false ORDER BY id LIMIT 1),
  -1 * SUM(p.amount_cny),
  'CNY',
  -1 * SUM(p.amount_cny),
  j.category_id,
  '期初余额对手方'
FROM zzz_asset_journal j
JOIN zzz_asset_posting p ON p.journal_id = j.id
WHERE j.source = 'migration'
  AND NOT EXISTS (
    SELECT 1 FROM zzz_asset_posting x
    WHERE x.journal_id = j.id
      AND x.account_id = (SELECT id FROM zzz_asset_account WHERE name = '期初余额科目' AND deleted = false ORDER BY id LIMIT 1)
  )
GROUP BY j.id, j.category_id
HAVING SUM(p.amount_cny) <> 0;

INSERT INTO zzz_fin_opening (subject_id, account_id, balance, currency, as_of, journal_id, note)
SELECT
  j.subject_id,
  a.id,
  a.balance,
  a.currency,
  DATE '2027-01-01',
  j.id,
  '期初余额导入'
FROM zzz_asset_journal j
JOIN zzz_asset_account a ON j.external_id = 'opening-' || a.id
WHERE j.source = 'migration'
  AND NOT EXISTS (
    SELECT 1 FROM zzz_fin_opening o WHERE o.account_id = a.id AND o.as_of = DATE '2027-01-01'
  );

-- 期初余额科目同步为分录合计，保持 账户 balance = SUM(posting.amount) 不变量。
UPDATE zzz_asset_account a
SET balance = COALESCE((
      SELECT SUM(p.amount)
      FROM zzz_asset_posting p
      JOIN zzz_asset_journal j ON j.id = p.journal_id AND j.status = 'posted'
      WHERE p.account_id = a.id
    ), 0),
    updated_at = now()
WHERE a.name = '期初余额科目' AND a.deleted = false;

-- 校验 1：每张迁移凭证的 CNY 折算合计必须为 0。
DO $$
DECLARE
  bad TEXT
  ;
BEGIN
  SELECT string_agg(format('journal=%s sum_cny=%s', x.id, x.total), ', ')
    INTO bad
  FROM (
    SELECT j.id, SUM(p.amount_cny) AS total
    FROM zzz_asset_journal j
    JOIN zzz_asset_posting p ON p.journal_id = j.id
    WHERE j.source = 'migration'
    GROUP BY j.id
    HAVING SUM(p.amount_cny) <> 0
  ) x
  ;
  IF bad IS NOT NULL THEN
    RAISE EXCEPTION '期初凭证折算不平衡: %', bad
    ;
  END IF
  ;
END
$$;

-- 校验 2：账户 balance 必须等于已过账分录金额合计。
DO $$
DECLARE
  bad TEXT
  ;
BEGIN
  SELECT string_agg(format('%s(%s) balance=%s posting_sum=%s', a.id, a.name, a.balance, COALESCE(d.total, 0)), ', ')
    INTO bad
  FROM zzz_asset_account a
  LEFT JOIN (
    SELECT p.account_id, SUM(p.amount) AS total
    FROM zzz_asset_posting p
    JOIN zzz_asset_journal j ON j.id = p.journal_id AND j.status = 'posted'
    GROUP BY p.account_id
  ) d ON d.account_id = a.id
  WHERE a.deleted = false
    AND a.balance <> COALESCE(d.total, 0)
  ;
  IF bad IS NOT NULL THEN
    RAISE EXCEPTION '期初余额与分录不一致: %', bad
    ;
  END IF
  ;
END
$$;
