package developmentmanager

import "fmt"

// 模块业务错误码（developmentManager 占用 46001+ 区段）
const (
	ErrProjectNotFound            = 46001
	ErrRelationNotFound           = 46002
	ErrAssetNotFound              = 46003
	ErrContainerNotFound          = 46004
	ErrResourceNotFound           = 46005
	ErrVolumeNotFound             = 46006
	ErrAccessPointNotFound        = 46007
	ErrWhitelistNotFound          = 46008
	ErrWhitelistMemberNotFound    = 46009
	ErrBackupNotFound             = 46010
	ErrTableNotFound              = 46011
	ErrColumnNotFound             = 46012
	ErrRequirementNotFound        = 46013
	ErrRequirementVersionNotFound = 46014
	ErrGenerationNotFound         = 46015
	ErrInvalidProjectKey          = 46100
	ErrInvalidProjectType         = 46101
	ErrDuplicateProjectKey        = 46102
	ErrInvalidRelationType        = 46103
	ErrSelfRelation               = 46104
	ErrTargetProjectMissing       = 46105
	ErrProjectHasDependents       = 46106
	ErrInvalidAssetCategory       = 46107
	ErrInvalidProjectName         = 46108
	ErrAssetDirectoryInvalid      = 46109

	// 部署资产校验（P2）
	ErrInvalidContainerName   = 46200
	ErrDuplicateContainerName = 46201
	ErrInvalidPort            = 46202
	ErrInvalidProtocol        = 46203
	ErrInvalidExposure        = 46204
	ErrInvalidProxyType       = 46205
	ErrInvalidNetworkZone     = 46206
	ErrCrossProjectRef        = 46207
	ErrInvalidVolumePath      = 46208
	ErrInvalidBackupType      = 46209
	ErrInvalidBackupStatus    = 46210
	ErrDuplicateWhitelistName = 46211
	ErrInvalidVolumeMode      = 46212
	ErrContainerInWhitelist   = 46213
	ErrWhitelistInUse         = 46214
	ErrInvalidWhitelistName   = 46215
	ErrInvalidReplicas        = 46216
	ErrInvalidResourceAlloc   = 46217

	// 数据字典校验（P3）
	ErrInvalidDBType      = 46300
	ErrInvalidTableName   = 46301
	ErrDuplicateTable     = 46302
	ErrInvalidTableStatus = 46303
	ErrInvalidColumnName  = 46304
	ErrDuplicateColumn    = 46305
	ErrScanUnsupported    = 46306
	ErrScanFailed         = 46307

	// 需求校验（P4）
	ErrInvalidRequirementType       = 46400
	ErrInvalidRequirementPriority   = 46401
	ErrInvalidRequirementStatus     = 46402
	ErrInvalidRequirementTransition = 46403
	ErrInvalidRequirementTitle      = 46404
	ErrInvalidRequirementSource     = 46405
	ErrRequirementDeleted           = 46406

	// 生成流程校验（P5）
	ErrInvalidGenerationKind    = 46500
	ErrInvalidGenerationEngine  = 46501
	ErrAutoCommitKind           = 46502
	ErrAutoCommitUnsafe         = 46503
	ErrGenerationAlreadySuccess = 46504
	ErrGenerationOutputWrite    = 46505

	// 里程碑/任务（V3 PM）
	ErrMilestoneNotFound        = 46601
	ErrTaskNotFound             = 46602
	ErrTaskDependencyNotFound   = 46603
	ErrInvalidMilestoneStatus   = 46610
	ErrInvalidTaskType          = 46611
	ErrInvalidTaskStatus        = 46612
	ErrInvalidTaskTransition    = 46613
	ErrTaskDependencyCycle      = 46614
	ErrTaskDependencyExists     = 46623
	ErrTaskSelfDependency       = 46615
	ErrTaskCodeRequired         = 46616
	ErrTaskCrossProject         = 46617
	ErrMilestoneVersionRequired = 46618
	ErrMilestoneNameRequired    = 46619
	ErrTaskTitleRequired        = 46620
	ErrInvalidTaskPriority      = 46621
	ErrInvalidTaskHours         = 46622

	// PM 高级（V3）
	ErrIterationNotFound        = 46630
	ErrRiskNotFound             = 46631
	ErrReleaseNotFound          = 46632
	ErrBaselineNotFound         = 46633
	ErrCommentNotFound          = 46634
	ErrChecklistNotFound        = 46635
	ErrLabelNotFound            = 46636
	ErrTaskLabelNotFound        = 46637
	ErrTaskAssetNotFound        = 46638
	ErrLabelExists              = 46650
	ErrTaskLabelExists          = 46651
	ErrTaskAssetExists          = 46652
	ErrInvalidIterationStatus   = 46660
	ErrInvalidRiskProbability   = 46661
	ErrInvalidRiskImpact        = 46662
	ErrInvalidRiskLevel         = 46663
	ErrInvalidRiskStatus        = 46664
	ErrInvalidReleaseType       = 46665
	ErrInvalidReleaseStatus     = 46666
	ErrInvalidCommentTarget     = 46667
	ErrInvalidTaskAssetRelation = 46668
)

var errMsgs = map[int]string{
	ErrProjectNotFound:       "项目不存在",
	ErrRelationNotFound:      "项目关联不存在",
	ErrAssetNotFound:         "资产不存在",
	ErrInvalidProjectKey:     "无效的项目唯一键（仅允许小写字母/数字/中划线，2-64 位）",
	ErrInvalidProjectType:    "无效的项目类型（base/template/backend_module/frontend_module/frontend_base/container_project）",
	ErrDuplicateProjectKey:   "项目唯一键已存在",
	ErrInvalidRelationType:   "无效的关联类型（uses_base/uses_template/binds_backend_module/related）",
	ErrSelfRelation:          "不能将项目关联到自身",
	ErrTargetProjectMissing:  "关联目标项目不存在",
	ErrProjectHasDependents:  "项目存在启用中的被依赖关联，需强制删除",
	ErrInvalidAssetCategory:  "无效的资产类别（requirement/code/doc/asset）",
	ErrInvalidProjectName:    "项目名称不能为空（2-128 字符）",
	ErrAssetDirectoryInvalid: "资产目录不存在、不可访问或超出允许范围",

	ErrContainerNotFound:       "容器不存在",
	ErrResourceNotFound:        "容器资源分配不存在",
	ErrVolumeNotFound:          "卷映射不存在",
	ErrAccessPointNotFound:     "网络接入点不存在",
	ErrWhitelistNotFound:       "白名单组不存在",
	ErrWhitelistMemberNotFound: "白名单成员不存在",
	ErrBackupNotFound:          "备份记录不存在",

	ErrInvalidContainerName:   "容器名不能为空（1-128 字符）",
	ErrDuplicateContainerName: "容器名在项目内已存在",
	ErrInvalidPort:            "端口非法（listen_port 必填 1-65535，host_port 为 1-65535 或留空）",
	ErrInvalidProtocol:        "无效的协议（tcp/udp）",
	ErrInvalidExposure:        "无效的暴露范围（none/intranet/extranet）",
	ErrInvalidProxyType:       "无效的反代类型（nginx/caddy/traefik/other，留空=直连）",
	ErrInvalidNetworkZone:     "无效的网络区域（intranet/extranet/proxy_net）",
	ErrCrossProjectRef:        "引用的资源不属于同一项目",
	ErrInvalidVolumePath:      "卷映射的宿主路径与容器路径不能为空",
	ErrInvalidBackupType:      "无效的备份类型（full/db/volume）",
	ErrInvalidBackupStatus:    "无效的备份状态（success/failed/running，留空=未执行）",
	ErrDuplicateWhitelistName: "白名单组名在项目内已存在",
	ErrInvalidVolumeMode:      "无效的挂载模式（rw/ro）",
	ErrContainerInWhitelist:   "容器仍被白名单组引用，需先移除成员",
	ErrWhitelistInUse:         "白名单组仍被网络接入点引用，需先解除引用",
	ErrInvalidWhitelistName:   "白名单组名不能为空（1-128 字符）",
	ErrInvalidReplicas:        "副本数不能为负数",
	ErrInvalidResourceAlloc:   "资源分配参数非法（CPU 权重不能为负数）",

	ErrTableNotFound:      "数据表不存在",
	ErrColumnNotFound:     "字段不存在",
	ErrInvalidDBType:      "无效的数据库类型（mysql/postgres）",
	ErrInvalidTableName:   "表名非法（1-128 位，仅允许字母/数字/下划线）",
	ErrDuplicateTable:     "同一库内该表已登记",
	ErrInvalidTableStatus: "无效的表状态（active/deprecated/dropped）",
	ErrInvalidColumnName:  "字段名非法（1-128 位，仅允许字母/数字/下划线）",
	ErrDuplicateColumn:    "同表内该字段已存在",
	ErrScanUnsupported:    "当前数据库类型不支持扫描导入（V3 支持 postgres，mysql 仅历史登记）",
	ErrScanFailed:         "扫描 information_schema 失败",

	ErrRequirementNotFound:          "需求不存在",
	ErrRequirementVersionNotFound:   "需求版本不存在",
	ErrInvalidRequirementType:       "无效的需求类型（feature/change/fix/ops）",
	ErrInvalidRequirementPriority:   "无效的优先级（P0/P1/P2/P3）",
	ErrInvalidRequirementStatus:     "无效的需求状态（draft/reviewing/approved/planned/developing/done/closed）",
	ErrInvalidRequirementTransition: "非法的状态流转",
	ErrInvalidRequirementTitle:      "需求标题不能为空（2-200 字符）",
	ErrInvalidRequirementSource:     "无效的需求来源（manual/ai/customer）",
	ErrRequirementDeleted:           "需求已删除，不能修改",

	ErrGenerationNotFound:       "生成任务不存在",
	ErrInvalidGenerationKind:    "无效的生成类型（plan/code/doc）",
	ErrInvalidGenerationEngine:  "无效的生成引擎（ai/template/manual）",
	ErrAutoCommitKind:           "auto_commit 仅对 kind=code 生效",
	ErrAutoCommitUnsafe:         "自动提交失败：当前分支不允许提交或 git 操作失败",
	ErrGenerationAlreadySuccess: "该生成任务已成功，无需重试",
	ErrGenerationOutputWrite:    "生成产物写入失败",

	ErrMilestoneNotFound:        "里程碑不存在",
	ErrTaskNotFound:             "任务不存在",
	ErrTaskDependencyNotFound:   "任务依赖不存在",
	ErrInvalidMilestoneStatus:   "无效的里程碑状态（planned/active/blocked/done/cancelled）",
	ErrInvalidTaskType:          "无效的任务类型（refactor/feature/test/docs/ops/migration/risk）",
	ErrInvalidTaskStatus:        "无效的任务状态（todo/doing/blocked/review/done/cancelled）",
	ErrInvalidTaskTransition:    "非法的任务状态流转",
	ErrTaskDependencyCycle:      "任务依赖会形成环",
	ErrTaskDependencyExists:     "任务依赖已存在",
	ErrTaskSelfDependency:       "任务不能依赖自身",
	ErrTaskCodeRequired:         "任务编号不能为空",
	ErrTaskCrossProject:         "任务/里程碑/需求必须属于同一项目",
	ErrMilestoneVersionRequired: "里程碑版本号不能为空",
	ErrMilestoneNameRequired:    "里程碑名称不能为空",
	ErrTaskTitleRequired:        "任务标题不能为空",
	ErrInvalidTaskPriority:      "无效的优先级（P0/P1/P2/P3）",
	ErrInvalidTaskHours:         "工时不能为负数",

	ErrIterationNotFound:        "迭代不存在",
	ErrRiskNotFound:             "风险不存在",
	ErrReleaseNotFound:          "发布不存在",
	ErrBaselineNotFound:         "基线不存在",
	ErrCommentNotFound:          "评论不存在",
	ErrChecklistNotFound:        "检查项不存在",
	ErrLabelNotFound:            "标签不存在",
	ErrTaskLabelNotFound:        "任务标签不存在",
	ErrTaskAssetNotFound:        "任务资产关联不存在",
	ErrLabelExists:              "同项目标签名已存在",
	ErrTaskLabelExists:          "任务已绑定该标签",
	ErrTaskAssetExists:          "任务已关联该资产",
	ErrInvalidIterationStatus:   "无效的迭代状态（planned/active/closed）",
	ErrInvalidRiskProbability:   "无效的风险概率（low/medium/high）",
	ErrInvalidRiskImpact:        "无效的风险影响（low/medium/high）",
	ErrInvalidRiskLevel:         "无效的风险等级（low/medium/high/critical）",
	ErrInvalidRiskStatus:        "无效的风险状态（open/mitigating/closed/accepted）",
	ErrInvalidReleaseType:       "无效的发布类型（major/minor/patch/hotfix）",
	ErrInvalidReleaseStatus:     "无效的发布状态（planned/deploying/deployed/rolled_back）",
	ErrInvalidCommentTarget:     "无效的评论目标（requirement/task/risk/release）",
	ErrInvalidTaskAssetRelation: "无效的资产关系（input/output/evidence）",
}

// DevelopmentManagerError 模块业务错误，携带模块级错误码
type DevelopmentManagerError struct {
	Code    int
	Message string
	Detail  string // 附加说明（开发环境可见，如被依赖关联列表）
}

func (e *DevelopmentManagerError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

// WithDetail 附加详细说明
func (e *DevelopmentManagerError) WithDetail(detail string) *DevelopmentManagerError {
	e.Detail = detail
	return e
}

// NewDevelopmentManagerError 按错误码创建业务错误，支持 fmt.Sprintf 参数
func NewDevelopmentManagerError(code int, args ...any) *DevelopmentManagerError {
	msg := errMsgs[code]
	if len(args) > 0 {
		msg = fmt.Sprintf(msg, args...)
	}
	return &DevelopmentManagerError{Code: code, Message: msg}
}
