-- V3.0 PM 台账同步（2026-12-03）
-- 用途：把开发环境已同步的 V3.0 进度/说明同步到生产 PostgreSQL。
-- 幂等：按 project_key + code 更新；任务不存在时该行影响 0 行，不会报错。
-- 执行：psql "$DATABASE_URL" -f scripts/v3-pm-sync-2026-12-03.sql
-- 或在后端容器内：
--   psql "$APP_DATABASE_POSTGRES_MAIN_DSN" -f /app/migrations/../scripts/...sql

-- 生产若使用 public schema，保留 public 兜底即可。
SET search_path TO gobackendcore, public;

BEGIN;

-- 1. V3.0 里程碑目标与日期
UPDATE zzz_development_manager_milestone
SET goal = 'V3.0 核心上线：PG-only 基座、业务模块 PG 迁移、配置中心、PM、多主机/维护模式；当前剩余 P8 部署与 P9 上线。',
    status = 'active',
    start_date = DATE '2026-11-18',
    target_date = DATE '2026-12-15',
    updated_at = now()
WHERE project_id = (
        SELECT id FROM zzz_development_manager_project
        WHERE project_key = 'go-backend-core' AND deleted = false
      )
  AND version = 'V3.0'
  AND deleted = false;

-- 2. 当前进行中的 V2 基线确认
UPDATE zzz_development_manager_task
SET status = 'doing',
    description = 'V2 冻结 tag v2-freeze-2026-12-03；V2_BASELINE.md 已登记；MySQL 物理快照待 ops 确认。',
    updated_at = now()
WHERE project_id = (
        SELECT id FROM zzz_development_manager_project
        WHERE project_key = 'go-backend-core' AND deleted = false
      )
  AND code = 'V3-P0-01';

-- 3. MySQL 退出 V3 运行时（已完成）
UPDATE zzz_development_manager_task
SET status = 'done',
    description = 'release/docker 与 deploy/runtime 均为 PG-only；MySQL 仅 v3migrate 离线源，V3 运行时不连接。',
    updated_at = now()
WHERE project_id = (
        SELECT id FROM zzz_development_manager_project
        WHERE project_key = 'go-backend-core' AND deleted = false
      )
  AND code = 'V3-P1-05';

-- 4. 剩余上线任务的执行说明
UPDATE zzz_development_manager_task
SET description = 'release/docker 编排已就绪（backend/chrome/PG 外部）；待新机器部署、健康检查与密钥注入验证。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P8-01';

UPDATE zzz_development_manager_task
SET description = '待域名确定；OpenResty/1Panel 443/HTTPS、转发头、限流、安全头、WebSocket/上传。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P8-06';

UPDATE zzz_development_manager_task
SET description = '使用 release/docker + deploy/runtime；最终 bootstrap/verify/启动/冒烟。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P9-01';

UPDATE zzz_development_manager_task
SET description = '并行观察 7 天；准备回滚 V2；记录事件与指标。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P9-02';

UPDATE zzz_development_manager_task
SET description = 'release notes、复盘、关闭 V3.0 台账；发布 tag v3.0.0。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P9-03';

UPDATE zzz_development_manager_task
SET description = 'V3.1+ 业务模块迁移清单、需求登记、老机器保留策略。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P9-04';

UPDATE zzz_development_manager_task
SET description = '公网安全评审：暴露面、权限、限流、密钥、管理入口、日志；整改闭环。',
    updated_at = now()
WHERE project_id = (SELECT id FROM zzz_development_manager_project WHERE project_key = 'go-backend-core' AND deleted = false)
  AND code = 'V3-P9-05';

COMMIT;

-- 校验：V3.0 任务状态分布
SELECT t.status, COUNT(*) AS tasks
FROM zzz_development_manager_task t
JOIN zzz_development_manager_milestone m ON m.id = t.milestone_id
WHERE m.version = 'V3.0'
  AND m.deleted = false
  AND t.deleted = false
GROUP BY t.status
ORDER BY t.status;
