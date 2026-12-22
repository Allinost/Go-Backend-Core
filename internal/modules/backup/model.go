package backup

import (
	"encoding/json"
	"time"
)

const (
	ManifestSchemaVersion = "backup-export/v1"

	JobTypeExport        = "export"
	JobTypeRestoreDryRun = "restore_dry_run"

	StatusPending = "pending"
	StatusRunning = "running"
	StatusSuccess = "success"
	StatusFailed  = "failed"
)

// Job 备份导出/恢复演练任务。
type Job struct {
	ID          int64           `json:"id"`
	Type        string          `json:"type"`
	Status      string          `json:"status"`
	Modules     []string        `json:"modules"`
	Tables      []string        `json:"tables"`
	SourceKey   string          `json:"source_key,omitempty"`
	ManifestKey string          `json:"manifest_key,omitempty"`
	DataKey     string          `json:"data_key,omitempty"`
	Encrypted   bool            `json:"encrypted"`
	Checksum    string          `json:"checksum,omitempty"`
	TotalTables int             `json:"total_tables"`
	TotalRows   int64           `json:"total_rows"`
	TotalSize   int64           `json:"total_size"`
	Error       string          `json:"error,omitempty"`
	Report      json.RawMessage `json:"report,omitempty"`
	CreatedBy   string          `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
	StartedAt   *time.Time      `json:"started_at,omitempty"`
	FinishedAt  *time.Time      `json:"finished_at,omitempty"`
}

type JobFilter struct {
	Type     string `form:"type"`
	Status   string `form:"status"`
	Page     int    `form:"page"`
	PageSize int    `form:"page_size"`
}

func (f *JobFilter) Normalize() {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
}

func (f *JobFilter) Offset() int { return (f.Page - 1) * f.PageSize }

type JobListResp struct {
	Items    []Job `json:"items"`
	HasMore  bool  `json:"has_more"`
	Total    int   `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// ModuleCatalog 可导出的逻辑模块与表清单。
type ModuleCatalog struct {
	Name   string   `json:"name"`
	Tables []string `json:"tables"`
}

// ExportReq 创建模块化导出任务请求。Modules 为空表示全量导出；Password 非空时启用密码加密（至少 8 个字符）。
type ExportReq struct {
	Modules  []string `json:"modules"`
	Password string   `json:"password,omitempty"`
}

// TableManifest 单表导出清单。
type TableManifest struct {
	Name     string   `json:"name"`
	Module   string   `json:"module"`
	RowCount int64    `json:"row_count"`
	Columns  []string `json:"columns"`
	SHA256   string   `json:"sha256"`
}

// ModuleManifest 逻辑模块导出清单，包含模块级行数与校验和。
type ModuleManifest struct {
	Name     string   `json:"name"`
	Tables   []string `json:"tables"`
	RowCount int64    `json:"row_count"`
	SHA256   string   `json:"sha256"`
}

// ExportManifest 模块化导出包清单（manifest.json）。
type ExportManifest struct {
	SchemaVersion    string           `json:"schema_version"`
	Format           string           `json:"format"`
	CreatedAt        time.Time        `json:"created_at"`
	CreatedBy        string           `json:"created_by"`
	DBType           string           `json:"db_type"`
	MigrationVersion int              `json:"migration_version"`
	Modules          []string         `json:"modules"`
	ModuleSummaries  []ModuleManifest `json:"module_summaries"`
	Tables           []TableManifest  `json:"tables"`
	TotalTables      int              `json:"total_tables"`
	TotalRows        int64            `json:"total_rows"`
	ArchiveSize      int64            `json:"archive_size"`
	ArchiveSHA256    string           `json:"archive_sha256"`
	DataKey          string           `json:"data_key"`
	Encrypted        bool             `json:"encrypted"`
	EncryptionSalt   string           `json:"encryption_salt,omitempty"`
	// SignatureAlg 为 manifest 完整性签名算法（当前仅 hmac-sha256；旧未签名 manifest 为空）。
	SignatureAlg string `json:"signature_alg,omitempty"`
	// Signature 为对除 signature/signature_alg 外 manifest 规范 JSON 的 HMAC-SHA256 十六进制签名。
	Signature string `json:"signature,omitempty"`
}

// ColumnDiff 目标库表字段与备份 manifest 的差异。
type ColumnDiff struct {
	Table           string   `json:"table"`
	MissingInTarget []string `json:"missing_in_target,omitempty"`
	ExtraInTarget   []string `json:"extra_in_target,omitempty"`
}

// RestoreDryRunReq 恢复 dry-run 请求。
type RestoreDryRunReq struct {
	ManifestKey string `json:"manifest_key" binding:"required"`
	Password    string `json:"password"`
}

// RestoreDryRunReport 只读恢复演练报告；不写入业务数据。
type RestoreDryRunReport struct {
	ManifestKey            string       `json:"manifest_key"`
	DataKey                string       `json:"data_key"`
	BackupCreatedAt        time.Time    `json:"backup_created_at"`
	BackupMigrationVersion int          `json:"backup_migration_version"`
	TargetMigrationVersion int          `json:"target_migration_version"`
	MigrationCompatible    bool         `json:"migration_compatible"`
	ChecksumVerified       bool         `json:"checksum_verified"`
	SignatureVerified      bool         `json:"signature_verified"`
	ArchiveSize            int64        `json:"archive_size"`
	ArchiveSHA256          string       `json:"archive_sha256"`
	TotalTables            int          `json:"total_tables"`
	TotalRows              int64        `json:"total_rows"`
	Modules                []string     `json:"modules"`
	OK                     bool         `json:"ok"`
	MissingTables          []string     `json:"missing_tables,omitempty"`
	ColumnDiffs            []ColumnDiff `json:"column_diffs,omitempty"`
	Warnings               []string     `json:"warnings,omitempty"`
	Issues                 []string     `json:"issues,omitempty"`
	VerifiedAt             time.Time    `json:"verified_at"`
}

type DryRunResp struct {
	Job    *Job                 `json:"job"`
	Report *RestoreDryRunReport `json:"report"`
}

type ArtifactResp struct {
	URL           string `json:"url"`
	Key           string `json:"key"`
	ExpireSeconds int    `json:"expire_seconds"`
}
