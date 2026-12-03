# 商品服务模块（goodser）

> 代码位置：`zzz/goodser` ｜ 路由前缀：`/api/v1/zzz-goodser`
> 建表：`migrations/postgres/008_goodser.sql`，后续 `009`（图鉴/识别/导出）、`010`（food）、`012`（asset）等 V3 迁移脚本。

## 关键设计

- **拍照识别即用即弃**：不保存上传原图，不向前端提供识别历史；`apply` 或失败后删除任务/原图。遗留历史图片可通过 `DELETE /api/v1/zzz-goodser/recognitions` 清理。
- **文件使用统计**：`GET /api/v1/ops/rustfs/scan` 返回已引用/孤立文件的数量、大小、占比，以及按前缀、按模块的引用统计；孤立文件可在「文件存储管理 → 使用扫描」中清理。

## 文档目录（位于 `dev/`）

| 文档 | 内容 |
|------|------|
| [dev/index.md](dev/index.md) | 模块文档索引与总览 |
| [dev/01-architecture-overview.md](dev/01-architecture-overview.md) | 架构与分层 |
| [dev/02-data-model.md](dev/02-data-model.md) | 数据模型 |
| [dev/03-api-design.md](dev/03-api-design.md) | API 设计 |
| [dev/04-module-structure.md](dev/04-module-structure.md) | 模块结构 |
| [dev/05-implementation-plan.md](dev/05-implementation-plan.md) | 实施计划 |
| [dev/06-rust-to-go-migration.md](dev/06-rust-to-go-migration.md) | Rust → Go 迁移记录 |
