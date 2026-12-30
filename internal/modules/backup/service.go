package backup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	svcMigrate "github.com/Allinost/go-backend-core/internal/services/migrate"
	"github.com/Allinost/go-backend-core/internal/services/storage"
)

var (
	ErrInvalidModule      = errors.New("无效的导出模块")
	ErrInvalidRequest     = errors.New("请求参数无效")
	ErrManifestInvalid    = errors.New("备份清单无效")
	ErrServiceUnavailable = errors.New("备份服务未初始化")

	errObjectTooLarge = errors.New("备份对象超过大小上限")
)

const (
	exportJobTimeout = 30 * time.Minute

	maxManifestDownloadBytes int64 = 4 << 20 // 4 MiB
	maxArchiveDownloadBytes  int64 = 1 << 30 // 1 GiB
)

type Service struct {
	adapter        svcMigrate.DBAdapter
	store          storage.Storage
	jobs           JobStore
	signingKey     []byte   // manifest HMAC-SHA256 当前签名密钥（由服务端主密钥派生，仅内存）
	oldSigningKeys [][]byte // manifest 旧验签密钥（由 crypto.old_keys 派生，仅用于验签，仅内存）
	passwords      sync.Map // jobID(int64) -> 本次异步导出的加密密码（仅内存，不落库）
}

func NewService(adapter svcMigrate.DBAdapter, store storage.Storage, jobs JobStore) *Service {
	return &Service{adapter: adapter, store: store, jobs: jobs}
}

// SetManifestSigningKeyHex 配置 manifest 完整性当前签名密钥（源自 crypto.master_key_hex），
// 并清空旧验签密钥。空字符串表示不签名（兼容旧备份）；仅保存派生后的密钥，不记录密钥内容。
func (s *Service) SetManifestSigningKeyHex(masterKeyHex string) error {
	return s.SetManifestSigningKeys(masterKeyHex, nil)
}

// SetManifestSigningKeys 配置 manifest 当前签名密钥与旧验签密钥（源自 crypto.master_key_hex / crypto.old_keys）。
// 新导出仅使用当前密钥签名；dry-run 验签依次尝试当前密钥与各旧密钥。
// 当前主密钥为空时不允许配置 old_keys，避免无当前密钥却使用旧密钥验签的歧义配置。
// 仅保存派生后的密钥，不记录密钥内容；全部校验通过后才原子替换内存中的密钥。
func (s *Service) SetManifestSigningKeys(masterKeyHex string, oldMasterKeys map[int]string) error {
	if strings.TrimSpace(masterKeyHex) == "" && len(oldMasterKeys) > 0 {
		return fmt.Errorf("crypto.old_keys 已配置 %d 个旧密钥，但 crypto.master_key_hex 为空；请配置当前主密钥或清空 old_keys", len(oldMasterKeys))
	}
	currentKey, err := deriveManifestSigningKey(masterKeyHex)
	if err != nil {
		return err
	}
	versions := make([]int, 0, len(oldMasterKeys))
	for version := range oldMasterKeys {
		versions = append(versions, version)
	}
	sort.Ints(versions)
	oldKeys := make([][]byte, 0, len(versions))
	for _, version := range versions {
		rawKey := strings.TrimSpace(oldMasterKeys[version])
		field := fmt.Sprintf("crypto.old_keys[%d]", version)
		if rawKey == "" {
			return fmt.Errorf("%s 不能为空", field)
		}
		key, err := deriveManifestSigningKeyValue(field, rawKey)
		if err != nil {
			return err
		}
		oldKeys = append(oldKeys, key)
	}
	s.signingKey = currentKey
	s.oldSigningKeys = oldKeys
	return nil
}

// classifyTable 将表归入逻辑导出模块，未识别表归入 system。
func classifyTable(table string) string {
	switch {
	case strings.HasPrefix(table, "zzz_asset_"), strings.HasPrefix(table, "zzz_insurance_"),
		strings.HasPrefix(table, "zzz_retirement_"), strings.HasPrefix(table, "zzz_rebalance_"),
		strings.HasPrefix(table, "zzz_goal"), strings.HasPrefix(table, "zzz_budget_"),
		strings.HasPrefix(table, "zzz_finance_health_"):
		return "asset"
	case strings.HasPrefix(table, "zzz_wellness_"):
		return "wellness"
	case strings.HasPrefix(table, "zzz_webhook_"):
		return "webhook"
	case strings.HasPrefix(table, "zzz_observability_"), strings.HasPrefix(table, "zzz_ops_"),
		strings.HasPrefix(table, "zzz_servicenav_"):
		return "ops"
	case strings.HasPrefix(table, "zzz_integration_"):
		return "integration"
	case strings.HasPrefix(table, "zzz_ia_"):
		return "ia"
	case strings.HasPrefix(table, "zzz_food_"):
		return "food"
	case strings.HasPrefix(table, "zzz_development_manager_"):
		return "development"
	case strings.HasPrefix(table, "zzz_fin_"), strings.HasPrefix(table, "zzz_finance_health_"):
		return "finance"
	case strings.HasPrefix(table, "zzz_login3rd_"):
		return "login3rd"
	case strings.HasPrefix(table, "zzz_shopchecker_"):
		return "shopchecker"
	case strings.HasPrefix(table, "zzz_geo_"):
		return "geo"
	case strings.HasPrefix(table, "zzz_goodser_"):
		return "goodser"
	}
	switch table {
	case "users", "roles", "permissions", "role_permissions", "user_roles", "api_keys":
		return "auth"
	case "_migrations", "scheduler_tasks", "scheduler_task_logs", "audit_log",
		"feature_flags", "file_references", "scan_targets":
		return "system"
	}
	return "system"
}

// ModuleCatalog 返回当前数据库表按逻辑模块分组后的导出目录。
func (s *Service) ModuleCatalog(ctx context.Context) ([]ModuleCatalog, error) {
	if s.adapter == nil {
		return nil, ErrServiceUnavailable
	}
	tables, err := s.adapter.GetTables(ctx)
	if err != nil {
		return nil, err
	}
	groups := make(map[string][]string)
	seen := make(map[string]bool, len(tables))
	for _, table := range tables {
		table = strings.TrimSpace(table)
		if table == "" || seen[table] {
			continue
		}
		seen[table] = true
		module := classifyTable(table)
		groups[module] = append(groups[module], table)
	}
	names := make([]string, 0, len(groups))
	for name, list := range groups {
		sort.Strings(list)
		groups[name] = list
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]ModuleCatalog, 0, len(names))
	for _, name := range names {
		out = append(out, ModuleCatalog{Name: name, Tables: groups[name]})
	}
	return out, nil
}

func (s *Service) resolveTables(ctx context.Context, modules []string) ([]string, []string, error) {
	catalog, err := s.ModuleCatalog(ctx)
	if err != nil {
		return nil, nil, err
	}
	byModule := make(map[string][]string, len(catalog))
	for _, item := range catalog {
		byModule[item.Name] = item.Tables
	}
	requested := make(map[string]bool)
	for _, raw := range modules {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || name == "all" {
			continue
		}
		if _, ok := byModule[name]; !ok {
			return nil, nil, fmt.Errorf("%w: %s", ErrInvalidModule, name)
		}
		requested[name] = true
	}
	if len(requested) == 0 {
		for name := range byModule {
			requested[name] = true
		}
	}
	moduleNames := make([]string, 0, len(requested))
	for name := range requested {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	allTables := make([]string, 0)
	seenTable := make(map[string]bool)
	for _, name := range moduleNames {
		for _, table := range byModule[name] {
			if !seenTable[table] {
				seenTable[table] = true
				allTables = append(allTables, table)
			}
		}
	}
	sort.Strings(allTables)
	return moduleNames, allTables, nil
}

// CreateExportJob 校验模块并创建 pending 导出任务。
func (s *Service) CreateExportJob(ctx context.Context, req *ExportReq, actor string) (*Job, error) {
	if s.adapter == nil || s.store == nil || s.jobs == nil {
		return nil, ErrServiceUnavailable
	}
	modules := []string{}
	if req != nil {
		modules = req.Modules
	}
	resolvedModules, tables, err := s.resolveTables(ctx, modules)
	if err != nil {
		return nil, err
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("%w: 没有可导出的表", ErrInvalidRequest)
	}
	job := &Job{
		Type: JobTypeExport, Status: StatusPending,
		Modules: resolvedModules, Tables: tables, CreatedBy: actor,
	}
	return s.jobs.Create(ctx, job)
}

// StartExportJob 创建并异步执行导出任务；若提供密码则仅在内存传递并在执行后清除。
func (s *Service) StartExportJob(ctx context.Context, req *ExportReq, actor string) (*Job, error) {
	password := ""
	if req != nil {
		password = req.Password
	}
	password, err := validateExportPassword(password)
	if err != nil {
		return nil, err
	}
	job, err := s.CreateExportJob(ctx, req, actor)
	if err != nil {
		return nil, err
	}
	if password != "" {
		s.passwords.Store(job.ID, password)
	}
	go func(jobID int64) { // #nosec G118 -- background export job must outlive the request context
		defer func() {
			if r := recover(); r != nil {
				logger.Error().Interface("panic", r).Int64("job_id", jobID).Msg("backup: 导出任务异常终止")
				finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if failed, err := s.jobs.Get(finishCtx, jobID); err == nil && failed.Status == StatusRunning {
					finish := time.Now()
					failed.Status = StatusFailed
					failed.FinishedAt = &finish
					failed.Error = fmt.Sprintf("导出任务异常终止: %v", r)
					_ = s.jobs.Update(finishCtx, failed)
				}
			}
		}()
		runCtx, cancel := context.WithTimeout(context.Background(), exportJobTimeout)
		defer cancel()
		if err := s.ExecuteJob(runCtx, jobID); err != nil {
			logger.Error().Err(err).Int64("job_id", jobID).Msg("backup: 导出任务执行失败")
		}
	}(job.ID)
	return job, nil
}

// ExecuteJob 执行 pending 导出任务，更新 running/success/failed 状态。
func (s *Service) ExecuteJob(ctx context.Context, jobID int64) error {
	defer s.passwords.Delete(jobID)
	if s.jobs == nil {
		return ErrServiceUnavailable
	}
	job, err := s.jobs.Get(ctx, jobID)
	if err != nil {
		return err
	}
	if job.Status != StatusPending {
		return nil
	}
	now := time.Now()
	job.Status = StatusRunning
	job.StartedAt = &now
	job.Error = ""
	if err := s.jobs.Update(ctx, job); err != nil {
		return err
	}
	finishFailed := func(job *Job, err error) {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		finish := time.Now()
		job.Status = StatusFailed
		job.FinishedAt = &finish
		job.Error = err.Error()
		_ = s.jobs.Update(finishCtx, job)
	}
	switch job.Type {
	case JobTypeExport:
		password := ""
		if v, ok := s.passwords.LoadAndDelete(job.ID); ok {
			if p, ok := v.(string); ok {
				password = p
			}
		}
		manifest, err := s.exportArchive(ctx, job, password)
		if err != nil {
			finishFailed(job, err)
			return err
		}
		report, _ := json.Marshal(manifest)
		finish := time.Now()
		job.Status = StatusSuccess
		job.FinishedAt = &finish
		job.Report = report
		job.ManifestKey = manifestDataKeyBase(job.ID) + "manifest.json"
		job.DataKey = manifest.DataKey
		job.Encrypted = manifest.Encrypted
		job.Checksum = manifest.ArchiveSHA256
		job.TotalTables = manifest.TotalTables
		job.TotalRows = manifest.TotalRows
		job.TotalSize = manifest.ArchiveSize
		job.Modules = manifest.Modules
		return s.jobs.Update(ctx, job)
	default:
		err := fmt.Errorf("%w: 不支持异步执行的任务类型 %s", ErrInvalidRequest, job.Type)
		finishFailed(job, err)
		return err
	}
}

func manifestDataKeyBase(jobID int64) string {
	return filepath.ToSlash(filepath.Join("backup", "exports", strconv.FormatInt(jobID, 10))) + "/"
}

// parseBackupObjectKey 校验固定形态的对象键 backup/exports/<job_id>/<filename>，
// 避免 dry-run 接受任意对象键或路径穿越。
func parseBackupObjectKey(key, filename string) (int64, bool) {
	parts := strings.Split(key, "/")
	if len(parts) != 4 || parts[0] != "backup" || parts[1] != "exports" || parts[3] != filename {
		return 0, false
	}
	idText := parts[2]
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != idText {
		return 0, false
	}
	return id, true
}

func validateManifestKey(key string) error {
	if _, ok := parseBackupObjectKey(key, "manifest.json"); !ok {
		return fmt.Errorf("manifest_key 必须匹配 backup/exports/<job_id>/manifest.json")
	}
	return nil
}

func validateDataKey(key string) error {
	if _, ok := parseBackupObjectKey(key, "data.json"); !ok {
		return fmt.Errorf("manifest data_key 必须匹配 backup/exports/<job_id>/data.json")
	}
	return nil
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// validateManifestModules 校验 modules、module_summaries 与 tables 的三方一致性。
func validateManifestModules(manifest *ExportManifest) error {
	if manifest == nil {
		return fmt.Errorf("manifest 为空")
	}
	seenTables := make(map[string]bool, len(manifest.Tables))
	moduleRows := make(map[string]int64)
	moduleTables := make(map[string][]string)
	moduleSeed := make(map[string]string)
	for _, table := range manifest.Tables {
		if strings.TrimSpace(table.Name) == "" {
			return fmt.Errorf("manifest 包含空表名")
		}
		if seenTables[table.Name] {
			return fmt.Errorf("manifest 包含重复表 %s", table.Name)
		}
		seenTables[table.Name] = true
		if strings.TrimSpace(table.Module) == "" {
			return fmt.Errorf("表 %s 缺少模块归属", table.Name)
		}
		moduleRows[table.Module] += table.RowCount
		moduleTables[table.Module] = append(moduleTables[table.Module], table.Name)
		moduleSeed[table.Module] += table.Name + ":" + table.SHA256 + "\n"
	}
	expectedModules := make([]string, 0, len(moduleTables))
	for name, tables := range moduleTables {
		sort.Strings(tables)
		moduleTables[name] = tables
		expectedModules = append(expectedModules, name)
	}
	sort.Strings(expectedModules)
	if !stringSlicesEqual(manifest.Modules, expectedModules) {
		return fmt.Errorf("manifest modules 与 tables 不一致")
	}
	if len(manifest.ModuleSummaries) != len(expectedModules) {
		return fmt.Errorf("manifest module_summaries 数量与 tables 不一致")
	}
	seenSummaries := make(map[string]bool, len(manifest.ModuleSummaries))
	for _, summary := range manifest.ModuleSummaries {
		if seenSummaries[summary.Name] {
			return fmt.Errorf("manifest module_summaries 包含重复模块 %s", summary.Name)
		}
		seenSummaries[summary.Name] = true
		tables, ok := moduleTables[summary.Name]
		if !ok {
			return fmt.Errorf("manifest module_summaries 包含未声明模块 %s", summary.Name)
		}
		if !stringSlicesEqual(summary.Tables, tables) {
			return fmt.Errorf("manifest 模块 %s 的表清单与 tables 不一致", summary.Name)
		}
		if summary.RowCount != moduleRows[summary.Name] {
			return fmt.Errorf("manifest 模块 %s 行数不一致", summary.Name)
		}
		wantSHA := sha256Hex([]byte(moduleSeed[summary.Name]))
		if summary.SHA256 != wantSHA {
			return fmt.Errorf("manifest 模块 %s 校验和不一致", summary.Name)
		}
	}
	return nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func tableRowsChecksum(rows []map[string]any) (string, error) {
	data, err := json.Marshal(rows)
	if err != nil {
		return "", err
	}
	return sha256Hex(data), nil
}

func (s *Service) tableColumns(ctx context.Context, table string) ([]string, error) {
	cols, err := s.adapter.GetColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(cols))
	for _, col := range cols {
		names = append(names, col.Name)
	}
	sort.Strings(names)
	return names, nil
}

func (s *Service) currentMigrationVersion(ctx context.Context) (int, error) {
	maxVersion := 0
	err := s.adapter.SelectAll(ctx, "_migrations", nil, "", 1000, func(rows []map[string]any) error {
		for _, row := range rows {
			if value, ok := row["version"]; ok {
				if n, ok := toInt(value); ok && n > maxVersion {
					maxVersion = n
				}
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("backup: 读取迁移版本失败: %w", err)
	}
	return maxVersion, nil
}

func toInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int8:
		return int(v), true
	case int16:
		return int(v), true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case uint:
		return int(v), true
	case uint32:
		return int(v), true
	case uint64:
		if v > math.MaxInt {
			return 0, false
		}
		return int(v), true // #nosec G115 -- range checked against MaxInt
	case float32:
		return int(v), true
	case float64:
		return int(v), true
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	case []byte:
		n, err := strconv.Atoi(string(v))
		return n, err == nil
	default:
		return 0, false
	}
}

func (s *Service) exportArchive(ctx context.Context, job *Job, password string) (*ExportManifest, error) {
	if s.adapter == nil || s.store == nil {
		return nil, ErrServiceUnavailable
	}
	tables := append([]string(nil), job.Tables...)
	sort.Strings(tables)
	dumpResult, err := svcMigrate.Dump(ctx, s.adapter, svcMigrate.DumpOptions{
		Tables: tables, Format: svcMigrate.FormatJSON, BatchSize: 1000,
	})
	if err != nil {
		return nil, fmt.Errorf("backup: 导出数据失败: %w", err)
	}
	var parsed map[string][]map[string]any
	if err := json.Unmarshal(dumpResult.Data, &parsed); err != nil {
		return nil, fmt.Errorf("backup: 解析导出数据失败: %w", err)
	}
	tableManifests := make([]TableManifest, 0, len(tables))
	totalRows := int64(0)
	moduleRows := make(map[string]int64)
	moduleTables := make(map[string][]string)
	moduleSeed := make(map[string]string)
	for _, table := range tables {
		rows, ok := parsed[table]
		if !ok {
			return nil, fmt.Errorf("backup: 导出数据缺少表 %s", table)
		}
		columns, err := s.tableColumns(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("backup: 读取表 %s 字段失败: %w", table, err)
		}
		checksum, err := tableRowsChecksum(rows)
		if err != nil {
			return nil, fmt.Errorf("backup: 计算表 %s 校验和失败: %w", table, err)
		}
		module := classifyTable(table)
		rowCount := int64(len(rows))
		totalRows += rowCount
		moduleRows[module] += rowCount
		moduleTables[module] = append(moduleTables[module], table)
		moduleSeed[module] += table + ":" + checksum + "\n"
		tableManifests = append(tableManifests, TableManifest{
			Name: table, Module: module, RowCount: rowCount, Columns: columns, SHA256: checksum,
		})
	}
	moduleMap := make(map[string]bool)
	for _, table := range tableManifests {
		moduleMap[table.Module] = true
	}
	moduleNames := make([]string, 0, len(moduleMap))
	for name := range moduleMap {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	moduleSummaries := make([]ModuleManifest, 0, len(moduleNames))
	for _, name := range moduleNames {
		tablesForModule := append([]string(nil), moduleTables[name]...)
		sort.Strings(tablesForModule)
		moduleSummaries = append(moduleSummaries, ModuleManifest{
			Name: name, Tables: tablesForModule, RowCount: moduleRows[name],
			SHA256: sha256Hex([]byte(moduleSeed[name])),
		})
	}
	migrationVersion, err := s.currentMigrationVersion(ctx)
	if err != nil {
		return nil, err
	}
	archiveData := dumpResult.Data
	uploadData := archiveData
	encrypted := false
	salt := ""
	if password != "" {
		var err error
		uploadData, salt, err = encryptBackupArchive(password, archiveData)
		if err != nil {
			return nil, fmt.Errorf("backup: 加密导出数据失败: %w", err)
		}
		encrypted = true
	}
	archiveChecksum := sha256Hex(uploadData)
	base := manifestDataKeyBase(job.ID)
	dataKey := base + "data.json"
	manifestKey := base + "manifest.json"
	now := time.Now()
	manifest := &ExportManifest{
		SchemaVersion: ManifestSchemaVersion, Format: string(svcMigrate.FormatJSON),
		CreatedAt: now, CreatedBy: job.CreatedBy, DBType: string(s.adapter.Type()),
		MigrationVersion: migrationVersion, Modules: moduleNames, ModuleSummaries: moduleSummaries,
		Tables: tableManifests, TotalTables: len(tableManifests), TotalRows: totalRows,
		ArchiveSize: int64(len(uploadData)), ArchiveSHA256: archiveChecksum,
		DataKey: dataKey, Encrypted: encrypted, EncryptionSalt: salt,
	}
	if len(s.signingKey) > 0 {
		if err := signManifest(s.signingKey, manifest); err != nil {
			return nil, fmt.Errorf("backup: 签名 manifest 失败: %w", err)
		}
	}
	dataMeta := map[string]string{
		"backup-job-id": strconv.FormatInt(job.ID, 10), "kind": "backup-data", "sha256": archiveChecksum,
	}
	contentType := "application/json"
	if encrypted {
		dataMeta["encrypted"] = "true"
		dataMeta["encryption"] = "scrypt-aes-256-gcm"
		contentType = "application/octet-stream"
	}
	if _, err := s.store.Upload(ctx, dataKey, bytes.NewReader(uploadData),
		storage.WithContentType(contentType),
		storage.WithMetadata(dataMeta)); err != nil {
		return nil, fmt.Errorf("backup: 上传导出数据失败: %w", err)
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = s.store.Delete(ctx, dataKey)
		return nil, fmt.Errorf("backup: 序列化 manifest 失败: %w", err)
	}
	if _, err := s.store.Upload(ctx, manifestKey, bytes.NewReader(manifestBytes),
		storage.WithContentType("application/json"),
		storage.WithMetadata(map[string]string{
			"backup-job-id": strconv.FormatInt(job.ID, 10), "kind": "backup-manifest",
		})); err != nil {
		_ = s.store.Delete(ctx, dataKey)
		return nil, fmt.Errorf("backup: 上传 manifest 失败: %w", err)
	}
	return manifest, nil
}

func (s *Service) downloadObject(ctx context.Context, key string) ([]byte, error) {
	limit := maxArchiveDownloadBytes
	if _, ok := parseBackupObjectKey(key, "manifest.json"); ok {
		limit = maxManifestDownloadBytes
	}
	return s.downloadObjectLimited(ctx, key, limit)
}

func (s *Service) downloadObjectLimited(ctx context.Context, key string, limit int64) ([]byte, error) {
	if s.store == nil {
		return nil, ErrServiceUnavailable
	}
	reader, err := s.store.Download(ctx, key)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	if limit <= 0 {
		limit = maxArchiveDownloadBytes
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: 超过 %d 字节上限", errObjectTooLarge, limit)
	}
	return data, nil
}

// DryRunRestore 校验 manifest/归档校验和/迁移版本/表字段兼容性并生成演练报告，不写入业务数据。
func (s *Service) DryRunRestore(ctx context.Context, req *RestoreDryRunReq, actor string) (*DryRunResp, error) {
	if s.adapter == nil || s.store == nil || s.jobs == nil {
		return nil, ErrServiceUnavailable
	}
	manifestKey := ""
	if req != nil {
		manifestKey = strings.TrimSpace(req.ManifestKey)
	}
	if manifestKey == "" {
		return nil, fmt.Errorf("%w: manifest_key 不能为空", ErrInvalidRequest)
	}
	if err := validateManifestKey(manifestKey); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	now := time.Now()
	job := &Job{
		Type: JobTypeRestoreDryRun, Status: StatusRunning, SourceKey: manifestKey,
		Modules: []string{}, Tables: []string{}, CreatedBy: actor, StartedAt: &now,
	}
	created, err := s.jobs.Create(ctx, job)
	if err != nil {
		return nil, err
	}
	report, manifest, err := s.dryRun(ctx, manifestKey, req.Password)
	if err != nil {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		finish := time.Now()
		created.Status = StatusFailed
		created.FinishedAt = &finish
		created.Error = err.Error()
		_ = s.jobs.Update(finishCtx, created)
		return nil, err
	}
	reportJSON, _ := json.Marshal(report)
	finish := time.Now()
	created.Status = StatusSuccess
	created.FinishedAt = &finish
	created.ManifestKey = manifestKey
	created.DataKey = manifest.DataKey
	created.Checksum = manifest.ArchiveSHA256
	created.Encrypted = manifest.Encrypted
	created.TotalTables = manifest.TotalTables
	created.TotalRows = manifest.TotalRows
	created.TotalSize = manifest.ArchiveSize
	created.Modules = append([]string(nil), manifest.Modules...)
	created.Tables = make([]string, 0, len(manifest.Tables))
	for _, item := range manifest.Tables {
		created.Tables = append(created.Tables, item.Name)
	}
	created.Report = reportJSON
	if err := s.jobs.Update(ctx, created); err != nil {
		return nil, err
	}
	return &DryRunResp{Job: created, Report: report}, nil
}

func (s *Service) dryRun(ctx context.Context, manifestKey, password string) (*RestoreDryRunReport, *ExportManifest, error) {
	if err := validateManifestKey(manifestKey); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	manifestBytes, err := s.downloadObject(ctx, manifestKey)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: 读取 manifest 失败: %v", ErrManifestInvalid, err)
	}
	var manifest ExportManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return nil, nil, fmt.Errorf("%w: manifest JSON 解析失败: %v", ErrManifestInvalid, err)
	}
	if manifest.SchemaVersion != ManifestSchemaVersion {
		return nil, nil, fmt.Errorf("%w: 不支持的 manifest 版本 %s", ErrManifestInvalid, manifest.SchemaVersion)
	}
	signatureVerified, err := verifyManifestWithKeys(s.signingKey, s.oldSigningKeys, &manifest)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if !signatureVerified && len(s.signingKey) == 0 {
		logger.Warn().Str("manifest_key", manifestKey).
			Msg("backup: 服务端未配置 manifest 签名密钥，跳过签名校验（旧无签名 manifest 兼容）")
	}
	if strings.TrimSpace(manifest.DataKey) == "" {
		return nil, nil, fmt.Errorf("%w: manifest 缺少 data_key", ErrManifestInvalid)
	}
	if err := validateDataKey(manifest.DataKey); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if err := validateManifestModules(&manifest); err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if manifest.Encrypted && strings.TrimSpace(password) == "" {
		return nil, nil, fmt.Errorf("%w: 加密备份需要提供 password", ErrInvalidRequest)
	}
	archiveBytes, err := s.downloadObject(ctx, manifest.DataKey)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: 读取归档数据失败: %v", ErrManifestInvalid, err)
	}
	if int64(len(archiveBytes)) != manifest.ArchiveSize {
		return nil, nil, fmt.Errorf("%w: 归档大小不一致，期望 %d 实际 %d", ErrManifestInvalid, manifest.ArchiveSize, len(archiveBytes))
	}
	actualChecksum := sha256Hex(archiveBytes)
	if actualChecksum != manifest.ArchiveSHA256 {
		return nil, nil, fmt.Errorf("%w: 归档 SHA256 校验失败，期望 %s 实际 %s", ErrManifestInvalid, manifest.ArchiveSHA256, actualChecksum)
	}
	dataBytes := archiveBytes
	if manifest.Encrypted {
		plain, err := decryptBackupArchive(password, manifest.EncryptionSalt, archiveBytes)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
		}
		dataBytes = plain
	}
	var parsed map[string][]map[string]any
	if err := json.Unmarshal(dataBytes, &parsed); err != nil {
		return nil, nil, fmt.Errorf("%w: 归档 JSON 解析失败: %v", ErrManifestInvalid, err)
	}
	declared := make(map[string]TableManifest, len(manifest.Tables))
	var totalRows int64
	for _, table := range manifest.Tables {
		declared[table.Name] = table
		rows, ok := parsed[table.Name]
		if !ok {
			return nil, nil, fmt.Errorf("%w: 归档缺少表 %s", ErrManifestInvalid, table.Name)
		}
		if int64(len(rows)) != table.RowCount {
			return nil, nil, fmt.Errorf("%w: 表 %s 行数不一致，manifest=%d 实际=%d",
				ErrManifestInvalid, table.Name, table.RowCount, len(rows))
		}
		checksum, err := tableRowsChecksum(rows)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: 计算表 %s 校验和失败: %v", ErrManifestInvalid, table.Name, err)
		}
		if checksum != table.SHA256 {
			return nil, nil, fmt.Errorf("%w: 表 %s 校验和失败，期望 %s 实际 %s",
				ErrManifestInvalid, table.Name, table.SHA256, checksum)
		}
		totalRows += int64(len(rows))
	}
	for tableName := range parsed {
		if _, ok := declared[tableName]; !ok {
			return nil, nil, fmt.Errorf("%w: 归档包含未声明的表 %s", ErrManifestInvalid, tableName)
		}
	}
	if manifest.TotalTables != len(manifest.Tables) || manifest.TotalRows != totalRows {
		return nil, nil, fmt.Errorf("%w: manifest 汇总与实际不一致", ErrManifestInvalid)
	}

	currentTables, err := s.adapter.GetTables(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("backup: 读取目标库表列表失败: %w", err)
	}
	existingTables := make(map[string]bool, len(currentTables))
	for _, table := range currentTables {
		existingTables[table] = true
	}
	targetVersion, err := s.currentMigrationVersion(ctx)
	if err != nil {
		return nil, nil, err
	}
	issues := make([]string, 0)
	warnings := make([]string, 0)
	missingTables := make([]string, 0)
	columnDiffs := make([]ColumnDiff, 0)
	for _, table := range manifest.Tables {
		if !existingTables[table.Name] {
			missingTables = append(missingTables, table.Name)
			issues = append(issues, "目标库缺少表: "+table.Name)
			continue
		}
		cols, err := s.adapter.GetColumns(ctx, table.Name)
		if err != nil {
			return nil, nil, fmt.Errorf("backup: 读取目标表 %s 字段失败: %w", table.Name, err)
		}
		targetCols := make(map[string]bool, len(cols))
		for _, col := range cols {
			targetCols[col.Name] = true
		}
		backupCols := make(map[string]bool, len(table.Columns))
		for _, col := range table.Columns {
			backupCols[col] = true
		}
		missingCols := make([]string, 0)
		for _, col := range table.Columns {
			if !targetCols[col] {
				missingCols = append(missingCols, col)
			}
		}
		extraCols := make([]string, 0)
		for _, col := range cols {
			if !backupCols[col.Name] {
				extraCols = append(extraCols, col.Name)
			}
		}
		sort.Strings(missingCols)
		sort.Strings(extraCols)
		if len(missingCols) > 0 || len(extraCols) > 0 {
			columnDiffs = append(columnDiffs, ColumnDiff{
				Table: table.Name, MissingInTarget: missingCols, ExtraInTarget: extraCols,
			})
		}
		if len(missingCols) > 0 {
			issues = append(issues, fmt.Sprintf("表 %s 缺少列: %s", table.Name, strings.Join(missingCols, ", ")))
		}
		if len(extraCols) > 0 {
			warnings = append(warnings, fmt.Sprintf("表 %s 存在额外列: %s", table.Name, strings.Join(extraCols, ", ")))
		}
	}
	migrationCompatible := targetVersion >= manifest.MigrationVersion
	if !migrationCompatible {
		issues = append(issues, fmt.Sprintf("目标库迁移版本 %d 低于备份版本 %d", targetVersion, manifest.MigrationVersion))
	} else if targetVersion > manifest.MigrationVersion {
		warnings = append(warnings, fmt.Sprintf("目标库迁移版本 %d 高于备份版本 %d，恢复后可能需要重新执行迁移",
			targetVersion, manifest.MigrationVersion))
	}
	report := &RestoreDryRunReport{
		ManifestKey: manifestKey, DataKey: manifest.DataKey,
		BackupCreatedAt:        manifest.CreatedAt,
		BackupMigrationVersion: manifest.MigrationVersion, TargetMigrationVersion: targetVersion,
		MigrationCompatible: migrationCompatible, ChecksumVerified: true,
		SignatureVerified: signatureVerified,
		ArchiveSize:       manifest.ArchiveSize, ArchiveSHA256: actualChecksum,
		TotalTables: manifest.TotalTables, TotalRows: manifest.TotalRows,
		Modules: append([]string(nil), manifest.Modules...),
		OK:      len(issues) == 0, MissingTables: missingTables, ColumnDiffs: columnDiffs,
		Warnings: warnings, Issues: issues, VerifiedAt: time.Now(),
	}
	return report, &manifest, nil
}

func (s *Service) ListJobs(ctx context.Context, filter *JobFilter) (*JobListResp, error) {
	if s.jobs == nil {
		return nil, ErrServiceUnavailable
	}
	if filter == nil {
		filter = &JobFilter{}
	}
	filter.Normalize()
	items, hasMore, total, err := s.jobs.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &JobListResp{Items: items, HasMore: hasMore, Total: total, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func (s *Service) GetJob(ctx context.Context, id int64) (*Job, error) {
	if s.jobs == nil {
		return nil, ErrServiceUnavailable
	}
	if id <= 0 {
		return nil, fmt.Errorf("%w: 任务 ID 必须是正整数", ErrInvalidRequest)
	}
	return s.jobs.Get(ctx, id)
}

func (s *Service) ArtifactURL(ctx context.Context, id int64, part string, expire time.Duration) (*ArtifactResp, error) {
	if s.store == nil {
		return nil, ErrServiceUnavailable
	}
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	part = strings.ToLower(strings.TrimSpace(part))
	var key string
	switch part {
	case "", "manifest":
		key = job.ManifestKey
	case "data":
		key = job.DataKey
	default:
		return nil, fmt.Errorf("%w: part 只支持 manifest 或 data", ErrInvalidRequest)
	}
	if key == "" {
		return nil, fmt.Errorf("%w: 任务尚未生成 %s 产物", ErrInvalidRequest, part)
	}
	if expire <= 0 || expire > time.Hour {
		expire = 15 * time.Minute
	}
	url, err := s.store.SignedURL(ctx, key, expire)
	if err != nil {
		return nil, err
	}
	return &ArtifactResp{URL: url, Key: key, ExpireSeconds: int(expire.Seconds())}, nil
}
