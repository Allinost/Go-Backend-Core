# asset 模块结构（M0-01）

## 1. 文件组织

```text
zzz/asset/
├── module.go                  # 路由/权限/动作/调度注册
├── handler.go                 # 分类/账户/条目/估值/流水/报表
├── subject_handler.go         # 主体/成员/账户共享
├── subject_model.go           # Subject/Member/Share/Scope/Countable
├── subject_repository.go      # 主体/成员/共享 SQL
├── subject_service.go         # 主体 CRUD/环检测/访问判断/ScopedOverview
├── service.go                 # 既有资产服务
├── repository.go              # 既有资产 SQL
└── model.go                   # 既有模型 + 账户新增列
```

## 2. 生命周期

- `Init` 取 PostgreSQL main、auth/RBAC、注册动作与回收站任务。
- 主体路由挂登录中间件，逐路由 `RequirePermission`。
- `buildOverview` 保持旧行为；`ScopedOverview` 在传入 `scope` 时加载主体树并按 `Countable` 过滤账户。
- 条目暂无 `subject_id`，M0 指定主体视图时不参与统计，避免错误归属。

## 3. 已知限制

- 账户创建/更新请求尚未暴露 M0-01 的 6 个新字段，M0-03 补齐表单与校验。
- 共享鉴权辅助函数已实现（`CanReadAccount` / `CanWriteAccount`），尚未替换所有既有资产路由的鉴权；M0-03 统一接入。
- 主体删除仅检查直接子主体与账户，不做跨主体资产迁移。
- 迁移 020 不绑定 schema 名，生产 `public` 与开发 `gobackendcore` 均可运行。
