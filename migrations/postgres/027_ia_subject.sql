-- 027_ia_subject.sql
-- 财务域 M5：投资分析账户挂财务主体

ALTER TABLE zzz_ia_accounts ADD COLUMN IF NOT EXISTS subject_id BIGINT REFERENCES zzz_fin_subject (id);

COMMENT ON COLUMN zzz_ia_accounts.subject_id IS '所属财务主体';

CREATE INDEX IF NOT EXISTS idx_ia_accounts_subject ON zzz_ia_accounts (subject_id);
