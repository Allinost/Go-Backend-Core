-- 039_ia_transfer.sql
-- 投资分析 WFO-18：账户间证券转移（配对 transfer_out / transfer_in 流水）字段与批次注释。

ALTER TABLE zzz_ia_transactions
  ADD COLUMN IF NOT EXISTS counter_account_id VARCHAR(36) NOT NULL DEFAULT '';
ALTER TABLE zzz_ia_transactions
  ADD COLUMN IF NOT EXISTS transfer_group_id VARCHAR(36) NOT NULL DEFAULT '';

COMMENT ON COLUMN zzz_ia_transactions.counter_account_id IS '账户间证券转移对手方账户 ID（transfer_in/transfer_out）';
COMMENT ON COLUMN zzz_ia_transactions.transfer_group_id IS '账户间证券转移分组 ID（配对的两条流水共享）';

CREATE INDEX IF NOT EXISTS idx_ia_transactions_transfer_group
  ON zzz_ia_transactions (transfer_group_id) WHERE transfer_group_id <> '';

COMMENT ON TABLE zzz_ia_lot IS '投资分析成本批次（FIFO/LIFO/HIFO 开仓/平仓/剩余份额与成本）';
