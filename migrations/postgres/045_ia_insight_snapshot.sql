-- 045: 投资分析选股 / 指数分析 / 买卖建议定时快照
-- 由中心调度任务 zzz_ia_insight_refresh 生成；前端只读缓存快照，不在打开页签时实时请求外部行情接口。
CREATE TABLE IF NOT EXISTS zzz_ia_insight_snapshot (
    kind         VARCHAR(32)  NOT NULL,
    scope_key    VARCHAR(128) NOT NULL DEFAULT '',
    payload      JSONB        NOT NULL DEFAULT '{}'::jsonb,
    status       VARCHAR(16)  NOT NULL DEFAULT 'pending',
    error        TEXT         NOT NULL DEFAULT '',
    generated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    PRIMARY KEY (kind, scope_key)
);

CREATE INDEX IF NOT EXISTS idx_ia_insight_snapshot_generated
    ON zzz_ia_insight_snapshot (kind, generated_at DESC);

COMMENT ON TABLE zzz_ia_insight_snapshot IS '投资分析-选股/指数/买卖建议定时快照';
