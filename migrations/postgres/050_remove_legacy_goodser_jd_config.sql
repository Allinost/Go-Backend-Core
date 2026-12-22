-- 050_remove_legacy_goodser_jd_config.sql
-- 京东/京东移动/京喜账号属于第三方登录账号（zzz_login3rd_accounts），
-- 不应作为通用配置项保存。清理历史遗留的 goodser.jd.username / goodser.jd.password。

DELETE FROM system_config
WHERE key IN ('goodser.jd.username', 'goodser.jd.password');

DELETE FROM system_config_history
WHERE key IN ('goodser.jd.username', 'goodser.jd.password');
