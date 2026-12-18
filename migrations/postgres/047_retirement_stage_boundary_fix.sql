-- 047_retirement_stage_boundary_fix.sql
-- 修复 046 旧退休方案迁移时阶段结束月与下一阶段开始月相同（end_date 含当月语义导致验证报“阶段日期重叠”）。
-- 仅修正 created_by='migration' 的历史迁移方案，避免影响用户自建方案。

WITH all_stages AS (
  SELECT s.id,
         s.end_date,
         LEAD(s.start_date) OVER (PARTITION BY s.plan_id ORDER BY s.start_date, s.sort_order, s.id) AS next_start
  FROM zzz_retirement_stage s
  JOIN zzz_retirement_plan p ON p.id = s.plan_id AND p.created_by = 'migration'
),
ordered AS (
  SELECT id, next_start FROM all_stages WHERE end_date IS NOT NULL
)
UPDATE zzz_retirement_stage st
SET end_date = (o.next_start - INTERVAL '1 month')::date,
    updated_at = now()
FROM ordered o
WHERE st.id = o.id
  AND o.next_start IS NOT NULL
  AND st.end_date >= o.next_start
  AND (o.next_start - INTERVAL '1 month')::date >= st.start_date;
