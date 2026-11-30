package developmentmanager

import (
	"context"
	"fmt"
)

// 本文件登记 2026-11-29 规划的 zzz 业务组件：
// 美食管理（food）、资产管理（asset）、投资分析（ia）V3。
// 规划正文：docs/plans/zzz-food-asset-v3-plan-2026-11-29.md
//
// 设计原则：
//   - 里程碑按 (project, version) 幂等；任务按 (project, code) 幂等；
//   - 依赖按 (task, depends_on) 幂等；风险按 (project, title) 幂等；
//   - seed 只创建缺失项，不覆盖人工修改的状态/负责人/日期。

type seedBusinessMilestone struct {
	Key        string
	Version    string
	Name       string
	Goal       string
	Status     string
	StartDate  string
	TargetDate string
}

type seedBusinessIteration struct {
	Key           string
	Milestone     string
	Name          string
	Goal          string
	Status        string
	StartDate     string
	EndDate       string
	CapacityHours float64
}

type seedBusinessTask struct {
	Key          string
	Code         string
	Title        string
	Description  string
	Type         string
	Priority     string
	Status       string
	EstimateDays float64
	Owner        string
	StartDate    string
	DueDate      string
	DependsOn    []string
	Requirement  string
}

type seedBusinessRisk struct {
	Key         string
	Milestone   string
	Title       string
	Description string
	Probability string
	Impact      string
	Level       string
	Mitigation  string
	Owner       string
	Status      string
	DueDate     string
}

var seedBusinessMilestones = []seedBusinessMilestone{
	{
		Key: "food", Version: "FOOD-V1", Name: "美食管理 V1：团购外卖 + 私人厨房",
		Goal:   "完成团购外卖店铺/优惠/储值/推荐，以及私人厨房菜谱构建器、厨具/食材/调料主数据与成本耗时计算。",
		Status: MilestoneStatusPlanned, StartDate: "2026-12-21", TargetDate: "2027-04-30",
	},
	{
		Key: "asset", Version: "ASSET-V1", Name: "资产管理 V1：资产总账 + 账单统计",
		Goal:   "完成银行卡/信用卡/理财/基金/股票/储值续费、资产统计与可配置图表、年度月度收支账单；为提前退休曲线与 OpenClaw 接入预留。",
		Status: MilestoneStatusPlanned, StartDate: "2026-12-21", TargetDate: "2027-04-30",
	},
	{
		Key: "ia", Version: "IA-V3", Name: "投资分析 V3：迁移 + 资产关联",
		Goal:   "13 张 zzz_ia_* 表迁 PG，保留 /api/v1/zzz-ia 契约与 V2 行为；与资产管理账户/标的关联，ia 继续作为交易与持仓真值。当前未使用，可立即迁移。",
		Status: MilestoneStatusPlanned, StartDate: "2026-12-01", TargetDate: "2027-02-28",
	},
	{
		Key: "go-backend-core", Version: "GEO-V1", Name: "地图/导航基础服务（自部署 OSM + 降级）",
		Goal:   "新增 internal/services/geo：目标 provider=osm（自部署 Nominatim/OSRM/Overpass/Tiles），代替高德；未部署/失败自动降级 none（行政区划 + 直线距离 + 外部导航）；供美食等模块复用。",
		Status: MilestoneStatusPlanned, StartDate: "2026-12-01", TargetDate: "2027-01-15",
	},
}

var seedBusinessIterations = []seedBusinessIteration{
	{
		Key: "go-backend-core", Milestone: "GEO-V1", Name: "GEO 迭代 1：地图 provider 与前端组件",
		Goal:   "完成 provider 抽象（目标 osm）、行政区划筛选、多平台导航跳转、缓存/降级与前端组件；OSM 部署后接入。",
		Status: "planned", StartDate: "2026-12-01", EndDate: "2027-01-15", CapacityHours: 80,
	},
	{
		Key: "food", Milestone: "FOOD-V1", Name: "FOOD 迭代 1：领域与团购外卖",
		Goal:   "完成领域建模、店铺/分店/优惠/规则/储值/搜索与团购外卖前端。",
		Status: "planned", StartDate: "2026-12-21", EndDate: "2027-02-03", CapacityHours: 160,
	},
	{
		Key: "food", Milestone: "FOOD-V1", Name: "FOOD 迭代 2：私人厨房与菜谱构建器",
		Goal:   "完成菜单、菜谱画布、厨具/食材/调料、份量成本与验收。",
		Status: "planned", StartDate: "2027-02-04", EndDate: "2027-04-30", CapacityHours: 200,
	},
	{
		Key: "asset", Milestone: "ASSET-V1", Name: "ASSET 迭代 1：资产总账与统计",
		Goal:   "完成账户/条目/估值/流动性统计/可配置图表与前端工作台。",
		Status: "planned", StartDate: "2026-12-21", EndDate: "2027-02-28", CapacityHours: 180,
	},
	{
		Key: "asset", Milestone: "ASSET-V1", Name: "ASSET 迭代 2：账单与退休曲线",
		Goal:   "完成收支分类/月度年度账单/图表导出/OpenClaw 预留/提前退休曲线与验收。",
		Status: "planned", StartDate: "2027-03-01", EndDate: "2027-04-30", CapacityHours: 160,
	},
	{
		Key: "ia", Milestone: "IA-V3", Name: "IA 迭代 1：PG 迁移与回归",
		Goal:   "完成 ia PG 迁移、行情/分析/建议/告警/前端视图与 V2 parity 回归；当前未使用，可立即启动。",
		Status: "planned", StartDate: "2026-12-01", EndDate: "2027-02-28", CapacityHours: 220,
	},
}

var seedBusinessTasks = []seedBusinessTask{
	// ---------- 地图/导航基础服务（go-backend-core） ----------
	{Key: "go-backend-core", Code: "GEO-01", Title: "地图 Provider 抽象与配置（目标 osm，降级 none）", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-01", DueDate: "2026-12-02", Requirement: "地图与导航基础服务",
		Description: "internal/services/geo：Geocoder/POI/Distance/Route/Navigation 接口；provider 注册与配置；目标 osm（自部署 Nominatim/OSRM/Overpass/Tiles）代替高德；未部署/失败降级 none；amap 仅兼容。"},
	{Key: "go-backend-core", Code: "GEO-02", Title: "地理编码/逆地理编码/POI 搜索（可选 provider）", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-03", DueDate: "2026-12-04", DependsOn: []string{"GEO-01"}, Requirement: "地图与导航基础服务",
		Description: "地址→经纬度、经纬度→地址、POI 搜索；仅 provider=amap 且有 Key 时调用；统一响应与错误码；失败时提示改用行政区划+地址。"},
	{Key: "go-backend-core", Code: "GEO-03", Title: "距离矩阵、路线与多平台导航链接", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-05", DueDate: "2026-12-06", DependsOn: []string{"GEO-01"}, Requirement: "地图与导航基础服务",
		Description: "两点/多点距离矩阵；步行/驾车/骑行路线；生成高德/百度/Apple/Google 导航链接；无 Key 时距离用 haversine，导航用地址/坐标外链，不内嵌 SDK。"},
	{Key: "go-backend-core", Code: "GEO-04", Title: "缓存、配额、限流、熔断、降级与审计", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-07", DueDate: "2026-12-08", DependsOn: []string{"GEO-02", "GEO-03"}, Requirement: "地图与导航基础服务",
		Description: "地理编码/距离结果缓存；provider QPS/日配额；限流/熔断/超时；降级次数/失败率/配额告警与审计；默认 none 时不产生外部调用。"},
	{Key: "go-backend-core", Code: "GEO-05", Title: "前端行政区划级联/地址/导航按钮/距离排序", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-09", DueDate: "2026-12-11", DependsOn: []string{"GEO-03", "GEO-06"}, Requirement: "地图与导航基础服务",
		Description: "NKUI 封装：省市区级联、地址输入、可选地图选点、距离筛选/排序、导航按钮（高德/百度/Apple/Google）；无地图 Key 时回退文本地址+区域筛选。"},
	{Key: "go-backend-core", Code: "GEO-06", Title: "行政区划字典与区域筛选（离线/可配置）", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-08", DueDate: "2026-12-09", DependsOn: []string{"GEO-01"}, Requirement: "地图与导航基础服务",
		Description: "省/市/区/街道行政区划字典（离线 JSON 或配置）；区域级联与筛选 API；也支持从业务表 DISTINCT 生成选项；不依赖地图 API。"},
	{Key: "go-backend-core", Code: "GEO-07", Title: "自部署 OSM provider（Nominatim/OSRM/Overpass/Tiles）", Type: TaskTypeFeature, Priority: PriorityP2, Status: TaskStatusBlocked, EstimateDays: 4, Owner: "AI", StartDate: "2027-01-04", DueDate: "2027-01-07", DependsOn: []string{"GEO-01"}, Requirement: "地图与导航基础服务",
		Description: "自部署 OSM 栈代替高德：Nominatim 地理编码/逆地理、OSRM 路线/距离、Overpass POI、Tile 底图；仅内网访问；User-Agent/缓存/限流；失败降级 none。等待用户部署完成。"},

	// ---------- 美食管理：基础 ----------
	{Key: "food", Code: "FOOD-00-01", Title: "V2 需求盘点与美食领域建模", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-21", DueDate: "2026-12-22", Requirement: "团购外卖店铺与优惠管理",
		Description: "盘点团购外卖/私人厨房需求，确定店铺-分店-优惠-规则-储值-菜谱图模型；输出数据模型与 API 契约。详见规划 §2。"},
	{Key: "food", Code: "FOOD-00-02", Title: "zzz_food_* 迁移、模型与 PG 集成测试", Type: TaskTypeMigration, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-23", DueDate: "2026-12-27", DependsOn: []string{"FOOD-00-01"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "新增 zzz_food_* 表、索引、FK、注释与 seed；补 PG 集成测试；不使用 MySQL 方言。详见规划 §2.2/§2.3。"},
	{Key: "food", Code: "FOOD-00-03", Title: "模块骨架、权限、审计、路由", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-28", DueDate: "2026-12-30", DependsOn: []string{"FOOD-00-02"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "zzz/food 模块注册、RBAC 权限点、审计、统一错误码、/api/v1/zzz-food 路由骨架。"},

	// ---------- 美食管理：团购外卖 ----------
	{Key: "food", Code: "FOOD-01-01", Title: "店铺/分店/地图地点/营业时间", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-31", DueDate: "2027-01-02", DependsOn: []string{"FOOD-00-03"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "店铺 CRUD；一家店多分店；地点、经纬度、营业时间、电话、备注；地图选点/地理编码；店铺/分店搜索。"},
	{Key: "food", Code: "FOOD-01-02", Title: "团购/外卖条目与购买渠道", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-04", DueDate: "2027-01-07", DependsOn: []string{"FOOD-01-01"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "团购/外卖/到店优惠 CRUD；原价/团购价/平台/链接/适用分店/库存/有效期。"},
	{Key: "food", Code: "FOOD-01-03", Title: "可用规则与筛选（周几/餐段/工作日/周末）", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2027-01-08", DueDate: "2027-01-10", DependsOn: []string{"FOOD-01-02"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "多规则 OR、单规则内周几/餐段/工作日周末/时段/有效期 AND；列表筛选、关键词搜索与距离排序。"},
	{Key: "food", Code: "FOOD-01-04", Title: "今日推荐 + 低价日历 + 距离排序", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-11", DueDate: "2027-01-14", DependsOn: []string{"FOOD-01-03"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "按当前星期/时段/距离/评分/价格/储值解释推荐；未来 30/60 天每日最低价日历；距离来自 geo 服务。"},
	{Key: "food", Code: "FOOD-01-05", Title: "储值卡与充值/消费流水", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2027-01-05", DueDate: "2027-01-07", DependsOn: []string{"FOOD-01-01"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "储值卡余额/本金/赠送/有效期；充值/消费/退款/调整流水；余额一致性校验。"},
	{Key: "food", Code: "FOOD-01-06", Title: "评分（5 分制）/优缺点/全文搜索", Type: TaskTypeFeature, Priority: PriorityP2, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2027-01-08", DueDate: "2027-01-10", DependsOn: []string{"FOOD-01-01"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "5 分制评分、优缺点分条/标签、按标签筛选、店铺/分店/优惠/备注全文搜索。"},
	{Key: "food", Code: "FOOD-01-07", Title: "团购外卖前端工作台", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-01-18", DueDate: "2027-01-23", DependsOn: []string{"FOOD-01-02", "FOOD-01-03", "FOOD-01-04", "FOOD-01-05", "FOOD-01-06"}, Requirement: "团购外卖店铺与优惠管理",
		Description: "总览/店铺/优惠/低价日历/储值页面；筛选、搜索、今日推荐、地图选点与距离排序；NKUI 响应式。"},

	// ---------- 美食管理：私人厨房 ----------
	{Key: "food", Code: "FOOD-02-01", Title: "菜谱/菜单/分类/模板/搜索", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-04", DueDate: "2027-01-07", DependsOn: []string{"FOOD-00-03"}, Requirement: "私人厨房菜谱构建器",
		Description: "菜谱 CRUD、分类、菜单列表、搜索、模板、复制、软删除与版本状态。"},
	{Key: "food", Code: "FOOD-02-02", Title: "菜谱构建器画布（AntV X6）", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDoing, EstimateDays: 5, Owner: "AI", StartDate: "2027-01-25", DueDate: "2027-01-31", DependsOn: []string{"FOOD-02-01"}, Requirement: "私人厨房菜谱构建器",
		Description: "AntV X6 流程图画布、节点拖拽、连线、缩放平移、框选、撤销重做、自动布局；X6 只做流程/关系图，资产统计图走 G2/ECharts。"},
	{Key: "food", Code: "FOOD-02-03", Title: "厨具步骤、并行、AND 汇合、DAG 校验", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 5, Owner: "AI", StartDate: "2027-02-01", DueDate: "2027-02-07", DependsOn: []string{"FOOD-02-02"}, Requirement: "私人厨房菜谱构建器",
		Description: "step/item/subrecipe 节点；flow/input/subflow 边；多入边 AND 汇合；环/孤立/悬空子流程校验；并行分支。"},
	{Key: "food", Code: "FOOD-02-04", Title: "关键路径与整体耗时计算", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2027-02-08", DueDate: "2027-02-09", DependsOn: []string{"FOOD-02-03"}, Requirement: "私人厨房菜谱构建器",
		Description: "拓扑排序 + 最长路径；精确值/范围取最大值；子流程耗时递归；并行/汇合纯函数单测。"},
	{Key: "food", Code: "FOOD-02-05", Title: "子流程、复制、模板", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-02-08", DueDate: "2027-02-12", DependsOn: []string{"FOOD-02-03"}, Requirement: "私人厨房菜谱构建器",
		Description: "其他菜谱作为子流程节点，必须有入边/出边；复制菜谱生成新图；保存模板/从模板创建。"},
	{Key: "food", Code: "FOOD-02-06", Title: "厨具多级分类/厨具/功能/容量", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-08", DueDate: "2027-01-10", DependsOn: []string{"FOOD-00-03"}, Requirement: "私人厨房菜谱构建器",
		Description: "厨具分类支持多级（默认最多 3 级）、厨具、功能（焖饭/炒菜等）、精确/范围时间、容量默认不限。"},
	{Key: "food", Code: "FOOD-02-07", Title: "食材/调料多级分类与主数据", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-08", DueDate: "2027-01-10", DependsOn: []string{"FOOD-00-03"}, Requirement: "私人厨房菜谱构建器",
		Description: "食材/调料各自多级分类（默认最多 3 级）与主数据；单位、默认价格、备注；统一 item 表 kind 区分。"},
	{Key: "food", Code: "FOOD-02-08", Title: "份量换算、用量、价格与成本", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-11", DueDate: "2027-01-13", DependsOn: []string{"FOOD-02-06", "FOOD-02-07"}, Requirement: "私人厨房菜谱构建器",
		Description: "基准份数、1/N 人份切换、录入确认份数、用量/单价/成本、价格手工覆盖。"},
	{Key: "food", Code: "FOOD-02-09", Title: "菜谱构建器前端（AntV X6）", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 5, Owner: "AI", StartDate: "2027-02-15", DueDate: "2027-02-21", DependsOn: []string{"FOOD-02-03", "FOOD-02-04", "FOOD-02-05", "FOOD-02-08"}, Requirement: "私人厨房菜谱构建器",
		Description: "X6 画布 + 节点面板 + 属性面板 + 耗时面板 + 校验提示；菜单/分类/模板/复制入口；多级分类树。"},
	{Key: "food", Code: "FOOD-02-10", Title: "食材关联 Shopchecker 价格", Type: TaskTypeFeature, Priority: PriorityP2, Status: TaskStatusBlocked, EstimateDays: 3, Owner: "AI", StartDate: "2027-03-01", DueDate: "2027-03-03", DependsOn: []string{"FOOD-02-09"}, Requirement: "私人厨房菜谱构建器",
		Description: "预留 item.shopchecker_product_id 与价格适配器；等待 Shopchecker V3 迁移完成后启用实时价格；未启用时手工价兜底。"},
	{Key: "food", Code: "FOOD-03-01", Title: "集成测试、验收、模块文档", Type: TaskTypeTest, Priority: PriorityP1, Status: TaskStatusDoing, EstimateDays: 3, Owner: "AI", StartDate: "2027-04-26", DueDate: "2027-04-30", DependsOn: []string{"FOOD-01-07", "FOOD-02-09"}, Requirement: "私人厨房菜谱构建器",
		Description: "端到端冒烟、权限/审计、PG 集成测试、性能基线、模块文档与数据字典。"},

	// ---------- 资产管理 ----------
	{Key: "asset", Code: "ASSET-00-01", Title: "从 ia 盘点资产功能并确定拆分边界", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-21", DueDate: "2026-12-23", Requirement: "资产管理与投资分析拆分",
		Description: "原资产管理功能在 ia 中，无独立模块。盘点 ia 前端视图/表/接口（账户、资产、持仓、总览、现金流等）中哪些迁到 zzz/asset、哪些留在 ia；输出字段映射与迁移清单。详见规划 §3.1/§3.2。"},
	{Key: "asset", Code: "ASSET-00-02", Title: "zzz_asset_* 迁移、模型与 PG 集成测试", Type: TaskTypeMigration, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-23", DueDate: "2026-12-27", DependsOn: []string{"ASSET-00-01"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "账户/分类/条目/估值/流水/图表偏好/退休方案表；索引、FK、注释、PG 集成测试。"},
	{Key: "asset", Code: "ASSET-00-03", Title: "模块骨架、权限、审计、路由", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-28", DueDate: "2026-12-30", DependsOn: []string{"ASSET-00-02"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "zzz/asset 模块注册、RBAC、审计、错误码、/api/v1/zzz-asset 路由骨架。"},
	{Key: "asset", Code: "ASSET-01-01", Title: "银行卡/信用卡/现金账户", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-31", DueDate: "2027-01-02", DependsOn: []string{"ASSET-00-03"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "银行卡/信用卡/现金；余额、额度、账单日、还款日、币种、是否计入资产、流动性分类、负债符号。"},
	{Key: "asset", Code: "ASSET-01-02", Title: "理财/基金/股票账户与估值关联", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDoing, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-04", DueDate: "2027-01-07", DependsOn: []string{"ASSET-01-01"}, Requirement: "资产管理与投资分析拆分",
		Description: "投资类账户/条目；关联 zzz_ia_accounts/zzz_ia_assets；手工或 ia 估值；不复制交易。"},
	{Key: "asset", Code: "ASSET-01-03", Title: "储值/续费多级分类与条目", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-01-04", DueDate: "2027-01-08", DependsOn: []string{"ASSET-00-03"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "自定义多级分类（默认最多 3 级；美食/运营商/加油站/水电/房租/车位/OpenCode/保险等）；分类下条目；余额/周期/下次续费/自动续费；删除/移动校验。"},
	{Key: "asset", Code: "ASSET-01-04", Title: "计入资产开关、流动性分类与 CNY/USD 折算", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-11", DueDate: "2027-01-14", DependsOn: []string{"ASSET-01-01", "ASSET-01-02", "ASSET-01-03"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "include_in_assets、liquid/short_term/long_term/fixed/liability；默认 CNY、支持 USD；总资产/总负债/净资产按 CNY 折算与测试。"},
	{Key: "asset", Code: "ASSET-01-05", Title: "资产总览、统计与可配置图表", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-01-15", DueDate: "2027-01-20", DependsOn: []string{"ASSET-01-04"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "总览/流动性/分类/币种/趋势统计；图表类型与配置保存；多币种折算；统计图用 AntV G2/ECharts。"},
	{Key: "asset", Code: "ASSET-01-06", Title: "资产管理前端工作台", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-01-21", DueDate: "2027-01-26", DependsOn: []string{"ASSET-01-05"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "总览/账户/条目/分类/图表页面；筛选、搜索、计入资产开关；NKUI 响应式。"},
	{Key: "asset", Code: "ASSET-02-01", Title: "收支多级分类与账单流水模型", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-02-01", DueDate: "2027-02-04", DependsOn: []string{"ASSET-00-03"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "收入/支出多级分类（默认最多 3 级）、排序、颜色；ledger 流水；来源 manual/food/ia/openclaw/import。"},
	{Key: "asset", Code: "ASSET-02-02", Title: "年度/月度账单与分类统计（递归子分类）", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-02-05", DueDate: "2027-02-10", DependsOn: []string{"ASSET-02-01"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "月度收入/支出/结余/分类占比/环比；年度汇总/趋势/排行/储蓄率；子分类递归汇总；钻取到流水。"},
	{Key: "asset", Code: "ASSET-02-03", Title: "图表、钻取、导出", Type: TaskTypeFeature, Priority: PriorityP2, Status: TaskStatusDoing, EstimateDays: 3, Owner: "AI", StartDate: "2027-02-11", DueDate: "2027-02-14", DependsOn: []string{"ASSET-02-02"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "分类/趋势/来源图表、分类钻取、CSV/Excel 导出；图表用 G2/ECharts。"},
	{Key: "asset", Code: "ASSET-02-04", Title: "OpenClaw MCP Server + REST API 接入", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2027-02-15", DueDate: "2027-02-19", DependsOn: []string{"ASSET-02-02"}, Requirement: "OpenClaw MCP/API 接入",
		Description: "Go-Backend-Core 作为 MCP Server 暴露资产/账单工具与资源，同时提供 REST API；OAuth/API Key + scopes + 审计 + 幂等；OpenClaw 可查询资产/账单、写入分类账单、触发统计；默认只读，写操作白名单。"},
	{Key: "asset", Code: "ASSET-03-01", Title: "提前退休曲线", Type: TaskTypeFeature, Priority: PriorityP3, Status: TaskStatusDone, EstimateDays: 5, Owner: "AI", StartDate: "2027-04-12", DueDate: "2027-04-18", DependsOn: []string{"ASSET-02-02", "ASSET-02-04"}, Requirement: "提前退休曲线",
		Description: "参数/三档情景/资产曲线/目标线/缺口/可支撑年限；标注假设，不构成投资建议。"},
	{Key: "asset", Code: "ASSET-03-02", Title: "与 ia 的账户/持仓对账", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusTodo, EstimateDays: 3, Owner: "AI", StartDate: "2027-03-08", DueDate: "2027-03-10", DependsOn: []string{"ASSET-01-02"}, Requirement: "资产管理与投资分析拆分",
		Description: "资产账户/条目与 ia 账户/标的/持仓对账；差异提示；避免重复记账。跨项目前置 IA-03-01 在 PM 中用项目关联表达，不建跨项目 task_dependency。"},
	{Key: "asset", Code: "ASSET-04-01", Title: "集成测试、验收、模块文档", Type: TaskTypeTest, Priority: PriorityP1, Status: TaskStatusDoing, EstimateDays: 3, Owner: "AI", StartDate: "2027-04-26", DueDate: "2027-04-30", DependsOn: []string{"ASSET-01-06", "ASSET-02-03", "ASSET-03-01", "ASSET-03-02"}, Requirement: "资产管理（账户/储值续费/统计/账单）",
		Description: "端到端冒烟、权限/审计、PG 集成测试、性能基线、模块文档与数据字典。"},

	// ---------- 投资分析 V3 ----------
	{Key: "ia", Code: "IA-00-01", Title: "V2 ia 13 表、API 与前端盘点", Type: TaskTypeFeature, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 2, Owner: "AI", StartDate: "2026-12-01", DueDate: "2026-12-02", Requirement: "V3 投资分析迁移与资产关联",
		Description: "盘点 13 张 zzz_ia_* 表、路由、前端 17 视图、行情 provider 与定时任务；输出迁移清单。"},
	{Key: "ia", Code: "IA-00-02", Title: "PG 迁移与模块接入", Type: TaskTypeMigration, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-03", DueDate: "2026-12-05", DependsOn: []string{"IA-00-01"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "migrations/postgres 建表；SQL 方言改造；注册模块；/api/v1/zzz-ia 保持契约。"},
	{Key: "ia", Code: "IA-01-01", Title: "账户/标的/流水/交易迁移", Type: TaskTypeMigration, Priority: PriorityP1, Status: TaskStatusCancelled, EstimateDays: 4, Owner: "AI", StartDate: "2026-12-07", DueDate: "2026-12-11", DependsOn: []string{"IA-00-02"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "V2 MySQL 快照 → cmd/v3migrate → PG；行数/主键/金额/时间/FK 校验；账户/标的/流水/交易。"},
	{Key: "ia", Code: "IA-01-02", Title: "持仓重放 WA/FIFO 与已实现收益校验", Type: TaskTypeTest, Priority: PriorityP0, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-14", DueDate: "2026-12-16", DependsOn: []string{"IA-01-01"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "交易重放、WA/FIFO、已实现收益、持仓成本/市值/收益回归；抽样对比 V2。"},
	{Key: "ia", Code: "IA-02-01", Title: "行情/汇率 provider 迁移", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2026-12-07", DueDate: "2026-12-09", DependsOn: []string{"IA-00-02"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "东方财富/基金/汇率/K 线 provider、熔断、缓存、超时与配置迁移。"},
	{Key: "ia", Code: "IA-02-02", Title: "收益/风险/费用/分红分析报表", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2026-12-17", DueDate: "2026-12-22", DependsOn: []string{"IA-01-02"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "收益曲线、Dietz/XIRR、回撤/波动/集中度、费用、分红 YOC、复盘；与 V2 对齐。"},
	{Key: "ia", Code: "IA-02-03", Title: "建议/告警/筛选/定投", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 4, Owner: "AI", StartDate: "2026-12-10", DueDate: "2026-12-15", DependsOn: []string{"IA-02-01"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "买卖建议规则、目标价/止损、价格告警、动态/绩优筛选、定投计划与模拟。"},
	{Key: "ia", Code: "IA-02-04", Title: "前端 ia 17 视图迁移", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 5, Owner: "AI", StartDate: "2026-12-23", DueDate: "2026-12-29", DependsOn: []string{"IA-01-01"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "账户/标的/流水/交易/持仓/收益/风险/建议/告警/筛选/定投/费用/分红/指数/汇率/复盘/总览。"},
	{Key: "ia", Code: "IA-03-01", Title: "资产账户/条目关联与估值读取", Type: TaskTypeFeature, Priority: PriorityP1, Status: TaskStatusDone, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-11", DueDate: "2027-01-13", DependsOn: []string{"IA-01-02"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "资产账户关联 ia 账户、条目关联 ia 标的/持仓；读取最新价/市值；手工覆盖标注来源。跨项目前置 ASSET-01-02 在 PM 中用项目关联表达，不建跨项目 task_dependency。"},
	{Key: "ia", Code: "IA-03-02", Title: "V2 parity 回归与验收", Type: TaskTypeTest, Priority: PriorityP0, Status: TaskStatusDoing, EstimateDays: 3, Owner: "AI", StartDate: "2027-01-25", DueDate: "2027-01-27", DependsOn: []string{"IA-02-02", "IA-02-03", "IA-02-04", "IA-03-01"}, Requirement: "V3 投资分析迁移与资产关联",
		Description: "V2 关键流程逐项回归、差异记录、性能基线、模块文档与数据字典。"},
}

var seedBusinessRisks = []seedBusinessRisk{
	{Key: "food", Milestone: "FOOD-V1", Title: "菜谱流程图的并行/汇合/子流程语义容易实现偏差", Probability: "high", Impact: "high", Level: "critical", Status: "open", Owner: "Tom", DueDate: "2027-01-15",
		Description: "AND 汇合、并行分支、子流程接入、范围耗时取最大值，任一处语义不一致都会导致整体耗时错误。",
		Mitigation:  "FOOD-00-01 先定图语义；FOOD-02-03/04 用纯函数单测覆盖并行、汇合、子流程、范围时间；保存时后端强校验。"},
	{Key: "food", Milestone: "FOOD-V1", Title: "Shopchecker V3 未迁移，食材实时价格不可用", Probability: "high", Impact: "medium", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-03-03",
		Description: "食材关联 Shopchecker 价格依赖 Shopchecker V3；当前只有 V2，不能在 V3 直接调用。",
		Mitigation:  "FOOD-02-10 标记 blocked；先保留字段/适配器与手工价；Shopchecker V3 完成后再启用。"},
	{Key: "food", Milestone: "FOOD-V1", Title: "AntV X6 画布性能/交互不达标", Probability: "medium", Impact: "medium", Level: "medium", Status: "open", Owner: "Tom", DueDate: "2027-01-31",
		Description: "节点数量增加后的缩放、拖拽、连线性能；撤销/自动布局实现成本。",
		Mitigation:  "已确定 AntV X6；设置节点上限/分层/虚拟渲染；画布与属性面板解耦；大数据量先做性能基准。"},
	{Key: "go-backend-core", Milestone: "GEO-V1", Title: "amap 兼容 provider 配额/失败（非目标）", Probability: "low", Impact: "low", Level: "low", Status: "accepted", Owner: "Tom", DueDate: "2027-01-15",
		Description: "amap 仅保留兼容；若误配置 provider=amap，仍可能受 Key/配额/网络影响。",
		Mitigation:  "不把 amap 作为默认；目标 osm；失败统一降级 none；文档标注仅兼容。"},
	{Key: "go-backend-core", Milestone: "GEO-V1", Title: "自部署 OSM 运维/数据更新成本", Probability: "medium", Impact: "medium", Level: "medium", Status: "open", Owner: "Tom", DueDate: "2027-01-07",
		Description: "Nominatim/OSRM/Overpass/Tiles 需要内网部署、数据导入与更新、磁盘/内存容量；服务不可用时影响 POI/地理编码/路线。",
		Mitigation:  "仅内网访问；后端代理 + 缓存 + 限流 + User-Agent；数据更新/容量单独立运维任务；失败自动降级 none（行政区划+直线+外部导航）。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "ia 资产功能拆分边界不清导致重复实现/重复记账", Probability: "high", Impact: "high", Level: "critical", Status: "open", Owner: "Tom", DueDate: "2026-12-23",
		Description: "原资产管理功能内嵌在 ia 中，账户/资产/持仓/前端视图与交易数据混在一起；拆分不当会重复实现或重复计算。",
		Mitigation:  "ASSET-00-01 盘点 ia 视图/表/接口，输出迁移清单；ia 保留交易/持仓真值；资产只存总账/条目/估值引用；对账任务。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "资产与投资重复记账导致净资产/收益失真", Probability: "medium", Impact: "high", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-03-10",
		Description: "理财/基金/股票同时在资产模块和 ia 记账，容易重复计算市值/收益。",
		Mitigation:  "明确 ia 为交易真值；资产只存账户/条目/估值引用；ASSET-03-02 对账；写操作幂等。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "OpenClaw MCP/API 权限过大导致越权写入", Probability: "medium", Impact: "high", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-02-19",
		Description: "Go-Backend-Core 作为 MCP Server 并向 OpenClaw 提供 REST API，写操作若无 scopes/审计/幂等，可能误写账单或越权读取资产。",
		Mitigation:  "OAuth/API Key + scopes；默认只读；写工具白名单与二次确认；审计 + 幂等 external_id；敏感字段脱敏。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "自定义分类删除造成条目悬空", Probability: "low", Impact: "medium", Level: "medium", Status: "open", Owner: "Tom", DueDate: "2027-01-08",
		Description: "用户删除储值/续费/收支分类时，条目可能失去归属，统计断档。",
		Mitigation:  "删除前检查条目；迁移到未分类或要求先迁移；软删除；审计留痕。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "CNY/USD 折算与负债符号口径不一致", Probability: "medium", Impact: "medium", Level: "medium", Status: "open", Owner: "Tom", DueDate: "2027-01-14",
		Description: "总资产/净资产需要 CNY/USD 折算；信用卡为负债，若符号处理错误会虚增资产。",
		Mitigation:  "默认折算回 CNY；复用 ia 汇率或手工覆盖；金额存正数、按类型取负；显示原币+折算币；单测覆盖信用卡/多币种。"},
	{Key: "asset", Milestone: "ASSET-V1", Title: "提前退休曲线参数敏感、可能误导决策", Probability: "medium", Impact: "medium", Level: "medium", Status: "open", Owner: "Tom", DueDate: "2027-04-18",
		Description: "收益率/通胀/支出假设对结果影响大，用户可能把曲线当确定性预测。",
		Mitigation:  "标注假设与区间；三档情景；不输出绝对投资建议；前置账单/资产数据稳定。"},
	{Key: "ia", Milestone: "IA-V3", Title: "V2 ia 13 表迁移数据量大，金额/时间口径偏差", Probability: "medium", Impact: "high", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-01-21",
		Description: "交易/持仓/收益/汇率数据迁移涉及金额精度、时区、JSON 字段和 FK。",
		Mitigation:  "cmd/v3migrate + 行数/主键/金额/时间/FK 校验；抽样对比 V2；迁移演练与回滚点。"},
	{Key: "ia", Milestone: "IA-V3", Title: "行情源不稳定导致建议/告警异常", Probability: "high", Impact: "medium", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-02-03",
		Description: "东方财富/基金/汇率接口可能限流或变更，影响估值、建议和告警。",
		Mitigation:  "保留重试/熔断/缓存；手工价兜底；失败降级并在任务日志提示。"},
	{Key: "ia", Milestone: "IA-V3", Title: "资产模块与 ia 账户/标的口径不一致", Probability: "medium", Impact: "high", Level: "high", Status: "open", Owner: "Tom", DueDate: "2027-03-10",
		Description: "资产账户与 ia 账户/标的关联后，估值、币种、成本口径可能不一致。",
		Mitigation:  "ASSET-03-02/IA-03-01 对账；统一币种与估值日期；差异可见并人工确认。"},
}

func seedBusiness(ctx context.Context, repo *Repository, projectIDs map[string]int64) error {
	if len(seedBusinessMilestones) == 0 {
		return nil
	}
	pmRepo := NewPMRepository(repo.db)
	pmSvc := NewPMService(pmRepo)

	milestoneIDs := make(map[string]int64, len(seedBusinessMilestones))
	for _, item := range seedBusinessMilestones {
		projectID, ok := projectIDs[item.Key]
		if !ok {
			continue
		}
		id, err := ensureSeedMilestone(ctx, pmSvc, projectID, item)
		if err != nil {
			return err
		}
		milestoneIDs[item.Key+"|"+item.Version] = id
	}

	for _, item := range seedBusinessIterations {
		projectID, ok := projectIDs[item.Key]
		if !ok {
			continue
		}
		milestoneID := milestoneIDs[item.Key+"|"+item.Milestone]
		if milestoneID == 0 {
			continue
		}
		if err := ensureSeedIteration(ctx, pmSvc, projectID, milestoneID, item); err != nil {
			return err
		}
	}

	requirementIDs, err := seedRequirementIDs(ctx, repo, projectIDs)
	if err != nil {
		return err
	}

	taskIDs := make(map[string]int64, len(seedBusinessTasks))
	for _, item := range seedBusinessTasks {
		projectID, ok := projectIDs[item.Key]
		if !ok {
			continue
		}
		milestoneID := milestoneIDs[item.Key+"|"+seedBusinessMilestoneVersion(item.Key)]
		if milestoneID == 0 {
			continue
		}
		requirementID := requirementIDs[item.Key+"|"+item.Requirement]
		id, err := ensureSeedTask(ctx, pmRepo, pmSvc, projectID, milestoneID, requirementID, item)
		if err != nil {
			return err
		}
		taskIDs[item.Key+"|"+item.Code] = id
	}

	for _, item := range seedBusinessTasks {
		taskID := taskIDs[item.Key+"|"+item.Code]
		if taskID == 0 {
			continue
		}
		for _, depCode := range item.DependsOn {
			depID := taskIDs[item.Key+"|"+depCode]
			if depID == 0 {
				return fmt.Errorf("developmentmanager: seed 任务 %s 依赖不存在：%s", item.Code, depCode)
			}
			if err := ensureSeedDependency(ctx, pmSvc, taskID, depID); err != nil {
				return err
			}
		}
	}

	for _, item := range seedBusinessRisks {
		projectID, ok := projectIDs[item.Key]
		if !ok {
			continue
		}
		milestoneID := milestoneIDs[item.Key+"|"+item.Milestone]
		if err := ensureSeedRisk(ctx, pmSvc, projectID, milestoneID, item); err != nil {
			return err
		}
	}
	return nil
}

func seedBusinessMilestoneVersion(projectKey string) string {
	switch projectKey {
	case "food":
		return "FOOD-V1"
	case "asset":
		return "ASSET-V1"
	case "ia":
		return "IA-V3"
	case "go-backend-core":
		return "GEO-V1"
	default:
		return ""
	}
}

func ensureSeedMilestone(ctx context.Context, pm *PMService, projectID int64, item seedBusinessMilestone) (int64, error) {
	list, _, _, err := pm.ListMilestones(ctx, projectID, &ListMilestonesReq{Page: 1, PageSize: 100})
	if err != nil {
		return 0, err
	}
	for _, existing := range list {
		if existing.Version == item.Version {
			return existing.ID, nil
		}
	}
	created, err := pm.CreateMilestone(ctx, projectID, &CreateMilestoneReq{
		Version: item.Version, Name: item.Name, Goal: item.Goal, Status: item.Status,
		StartDate: item.StartDate, TargetDate: item.TargetDate,
	}, "seed")
	if err != nil {
		return 0, err
	}
	return created.ID, nil
}

func ensureSeedIteration(ctx context.Context, pm *PMService, projectID, milestoneID int64, item seedBusinessIteration) error {
	list, _, _, err := pm.ListIterations(ctx, projectID, &ListProjectItemsReq{Page: 1, PageSize: 100})
	if err != nil {
		return err
	}
	for _, existing := range list {
		if existing.Name == item.Name {
			return nil
		}
	}
	_, err = pm.CreateIteration(ctx, projectID, &CreateIterationReq{
		MilestoneID: &milestoneID, Name: item.Name, Goal: item.Goal, Status: item.Status,
		StartDate: item.StartDate, EndDate: item.EndDate, CapacityHours: item.CapacityHours,
	}, "seed")
	return err
}

func ensureSeedTask(ctx context.Context, repo *PMRepository, pm *PMService, projectID, milestoneID, requirementID int64, item seedBusinessTask) (int64, error) {
	existing, err := repo.GetTaskByCode(ctx, projectID, item.Code)
	if err == nil {
		return existing.ID, nil
	}
	if !isDMCode(err, ErrTaskNotFound) {
		return 0, err
	}
	estimate := item.EstimateDays * 8
	var reqID *int64
	if requirementID != 0 {
		reqID = &requirementID
	}
	created, err := pm.CreateTask(ctx, projectID, &CreateTaskReq{
		MilestoneID: &milestoneID, RequirementID: reqID, Code: item.Code, Title: item.Title,
		Description: item.Description, Type: item.Type, Status: item.Status, Priority: item.Priority,
		EstimateHours: &estimate, Owner: item.Owner, StartDate: item.StartDate, DueDate: item.DueDate,
	}, "seed")
	if err != nil {
		return 0, err
	}
	return created.ID, nil
}

func ensureSeedDependency(ctx context.Context, pm *PMService, taskID, dependsOnID int64) error {
	existing, err := pm.ListDependencies(ctx, taskID)
	if err != nil {
		return err
	}
	for _, dep := range existing {
		if dep.DependsOnTaskID == dependsOnID {
			return nil
		}
	}
	_, err = pm.AddDependency(ctx, taskID, &AddTaskDependencyReq{
		DependsOnTaskID: dependsOnID, DepType: DependencyFS,
	}, "seed")
	return err
}

func ensureSeedRisk(ctx context.Context, pm *PMService, projectID, milestoneID int64, item seedBusinessRisk) error {
	list, _, _, err := pm.ListRisks(ctx, projectID, &ListProjectItemsReq{Page: 1, PageSize: 100})
	if err != nil {
		return err
	}
	for _, existing := range list {
		if existing.Title == item.Title {
			return nil
		}
	}
	var msID *int64
	if milestoneID != 0 {
		msID = &milestoneID
	}
	_, err = pm.CreateRisk(ctx, projectID, &CreateRiskReq{
		MilestoneID: msID, Title: item.Title, Description: item.Description,
		Probability: item.Probability, Impact: item.Impact, Level: item.Level,
		Mitigation: item.Mitigation, Owner: item.Owner, Status: item.Status, DueDate: item.DueDate,
	}, "seed")
	return err
}

func seedRequirementIDs(ctx context.Context, repo *Repository, projectIDs map[string]int64) (map[string]int64, error) {
	result := make(map[string]int64)
	for _, key := range []string{"food", "asset", "ia", "go-backend-core"} {
		projectID, ok := projectIDs[key]
		if !ok {
			continue
		}
		list, _, _, err := repo.ListRequirements(ctx, projectID, &ListRequirementsReq{Page: 1, PageSize: 100})
		if err != nil {
			return nil, err
		}
		for _, item := range list {
			result[key+"|"+item.Title] = item.ID
		}
	}
	return result, nil
}
