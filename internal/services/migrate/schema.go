package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// schemaNamePattern 只允许常规标识符，避免 CREATE SCHEMA 拼接注入。
var schemaNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type SchemaMigrator struct {
	adapter       DBAdapter
	migrationsDir string
	tableName     string
}

func NewSchemaMigrator(adapter DBAdapter, migrationsDir string) *SchemaMigrator {
	return &SchemaMigrator{
		adapter:       adapter,
		migrationsDir: migrationsDir,
		tableName:     "_migrations",
	}
}

// EnsureSchema 确保 PG 专用 schema 存在。应用账号通常无权在 public 建表，
// 但拥有数据库 CREATE 权限时可以创建并拥有自己的 schema。
func (m *SchemaMigrator) EnsureSchema(ctx context.Context, schema string) error {
	schema = strings.TrimSpace(schema)
	if schema == "" || schema == "public" {
		return nil
	}
	if m.adapter.Type() != DBTypePostgres {
		return nil
	}
	if !schemaNamePattern.MatchString(schema) {
		return fmt.Errorf("migrate: 非法 schema 名称 %q", schema)
	}
	query := fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s AUTHORIZATION CURRENT_USER`, m.adapter.Quote(schema))
	if err := m.adapter.ExecRaw(ctx, query); err != nil {
		return fmt.Errorf("migrate: 创建 schema %s 失败: %w", schema, err)
	}
	return nil
}

func (m *SchemaMigrator) Init(ctx context.Context) error {
	query := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
		version INT NOT NULL,
		name VARCHAR(255) NOT NULL,
		description TEXT,
		applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		checksum VARCHAR(64) NOT NULL,
		PRIMARY KEY (version)
	)`, m.adapter.Quote(m.tableName))

	if m.adapter.Type() == DBTypeMySQL {
		query += " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"
	}

	return m.adapter.Exec(ctx, query)
}

func (m *SchemaMigrator) Applied(ctx context.Context) ([]SchemaEntry, error) {
	entries := map[int]*SchemaEntry{}
	if err := m.adapter.SelectAll(ctx, m.tableName, nil, "", 1000, func(batch []map[string]any) error {
		for _, row := range batch {
			entry := &SchemaEntry{}
			if v, ok := row["version"]; ok {
				if n, ok := asInt(v); ok {
					entry.Version = n
				}
			}
			if v, ok := row["name"]; ok {
				entry.Name = fmt.Sprintf("%v", v)
			}
			if v, ok := row["description"]; ok {
				entry.Description = fmt.Sprintf("%v", v)
			}
			if v, ok := row["checksum"]; ok {
				entry.Checksum = fmt.Sprintf("%v", v)
			}
			if v, ok := row["applied_at"]; ok {
				if t, ok := asTime(v); ok {
					entry.AppliedAt = t
				}
			}
			entries[entry.Version] = entry
		}
		return nil
	}); err != nil {
		return nil, err
	}

	var result []SchemaEntry
	for _, e := range entries {
		result = append(result, *e)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Version < result[j].Version
	})
	return result, nil
}

func asTime(value any) (time.Time, bool) {
	switch v := value.(type) {
	case time.Time:
		return v, true
	case *time.Time:
		if v != nil {
			return *v, true
		}
	case []byte:
		return parseTimeValue(string(v))
	case string:
		return parseTimeValue(v)
	}
	return time.Time{}, false
}

func parseTimeValue(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// asInt 兼容 database/sql 与 pgx 返回的整数类型，避免 PG INT 被 int32 丢弃。
func asInt(value any) (int, bool) {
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
	case uint8:
		return int(v), true
	case uint16:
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
	case []byte:
		n, err := strconv.Atoi(string(v))
		return n, err == nil
	case string:
		n, err := strconv.Atoi(v)
		return n, err == nil
	default:
		return 0, false
	}
}

func (m *SchemaMigrator) Pending(ctx context.Context) ([]MigrationFile, error) {
	migrations, err := m.loadMigrations()
	if err != nil {
		return nil, err
	}

	applied, err := m.Applied(ctx)
	if err != nil {
		return nil, err
	}

	appliedMap := make(map[int]bool)
	for _, a := range applied {
		appliedMap[a.Version] = true
	}

	var pending []MigrationFile
	for _, mig := range migrations {
		if !appliedMap[mig.Version] {
			pending = append(pending, mig)
		}
	}

	return pending, nil
}

func (m *SchemaMigrator) Apply(ctx context.Context, mig MigrationFile) error {
	applied, err := m.Applied(ctx)
	if err != nil {
		return err
	}
	for _, a := range applied {
		if a.Version == mig.Version {
			return fmt.Errorf("migrate: 迁移 %d 已应用", mig.Version)
		}
	}

	if err := m.adapter.ExecRaw(ctx, mig.Content); err != nil {
		return fmt.Errorf("migrate: 应用迁移 %s 失败: %w", mig.Filename, err)
	}

	checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(mig.Content)))

	entry := map[string]any{
		"version":     mig.Version,
		"name":        mig.Filename,
		"description": mig.Description,
		"applied_at":  time.Now(),
		"checksum":    checksum,
	}

	return m.adapter.InsertBatch(ctx, m.tableName, []string{"version", "name", "description", "applied_at", "checksum"}, []map[string]any{entry})
}

func (m *SchemaMigrator) ApplyAll(ctx context.Context) ([]MigrationFile, error) {
	pending, err := m.Pending(ctx)
	if err != nil {
		return nil, err
	}

	var applied []MigrationFile
	for _, mig := range pending {
		if err := m.Apply(ctx, mig); err != nil {
			return applied, fmt.Errorf("migrate: 应用迁移 %d (%s) 失败: %w", mig.Version, mig.Filename, err)
		}
		applied = append(applied, mig)
	}

	return applied, nil
}

func (m *SchemaMigrator) Status(ctx context.Context) (*MigrateStatus, error) {
	allFiles, err := m.loadMigrations()
	if err != nil {
		return nil, err
	}

	applied, err := m.Applied(ctx)
	if err != nil {
		return nil, err
	}

	byVersion := make(map[int]MigrationStatus, len(allFiles)+len(applied))
	appliedCount := 0
	for i := range applied {
		entry := applied[i]
		appliedCount++
		byVersion[entry.Version] = MigrationStatus{
			Version:     entry.Version,
			Filename:    entry.Name,
			Description: entry.Description,
			Applied:     true,
			AppliedAt:   entry.AppliedAt,
			Checksum:    entry.Checksum,
			FileMissing: true,
		}
	}
	pendingCount := 0
	for _, f := range allFiles {
		if s, ok := byVersion[f.Version]; ok {
			s.Filename = f.Filename
			s.Description = f.Description
			s.FileMissing = false
			byVersion[f.Version] = s
			continue
		}
		pendingCount++
		byVersion[f.Version] = MigrationStatus{
			Version:     f.Version,
			Filename:    f.Filename,
			Description: f.Description,
			Applied:     false,
		}
	}
	versions := make([]int, 0, len(byVersion))
	for v := range byVersion {
		versions = append(versions, v)
	}
	sort.Ints(versions)
	migrations := make([]MigrationStatus, 0, len(versions))
	for _, v := range versions {
		migrations = append(migrations, byVersion[v])
	}

	status := &MigrateStatus{
		Total:      len(byVersion),
		Applied:    appliedCount,
		Pending:    pendingCount,
		Migrations: migrations,
	}

	return status, nil
}

type MigrationFile struct {
	Version     int
	Filename    string
	Description string
	Content     string
}

type MigrateStatus struct {
	Total      int               `json:"total"`
	Applied    int               `json:"applied"`
	Pending    int               `json:"pending"`
	Migrations []MigrationStatus `json:"migrations"`
}

type MigrationStatus struct {
	Version     int       `json:"version"`
	Filename    string    `json:"filename"`
	Description string    `json:"description"`
	Applied     bool      `json:"applied"`
	AppliedAt   time.Time `json:"applied_at,omitempty"`
	Checksum    string    `json:"checksum,omitempty"`
	FileMissing bool      `json:"file_missing,omitempty"`
}

func (m *SchemaMigrator) loadMigrations() ([]MigrationFile, error) {
	entries, err := os.ReadDir(m.migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("migrate: 读取迁移目录失败: %w", err)
	}

	var migrations []MigrationFile
	for _, entry := range entries {
		if entry.IsDir() || !stringsHasSuffix(entry.Name(), ".sql") {
			continue
		}

		content, err := os.ReadFile(filepath.Join(m.migrationsDir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("migrate: 读取迁移文件 %s 失败: %w", entry.Name(), err)
		}

		version, desc := parseMigrationFilename(entry.Name())

		migrations = append(migrations, MigrationFile{
			Version:     version,
			Filename:    entry.Name(),
			Description: desc,
			Content:     string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	return migrations, nil
}

func parseMigrationFilename(name string) (int, string) {
	name = strings.TrimSuffix(name, ".sql")
	parts := strings.SplitN(name, "_", 2)
	version := 0
	fmt.Sscanf(parts[0], "%d", &version)
	desc := ""
	if len(parts) > 1 {
		desc = strings.ReplaceAll(parts[1], "_", " ")
	}
	return version, desc
}

func (m *SchemaMigrator) CreateMigrationFile(name string) (string, error) {
	files, err := m.loadMigrations()
	if err != nil {
		return "", err
	}

	nextVer := 1
	for _, f := range files {
		if f.Version >= nextVer {
			nextVer = f.Version + 1
		}
	}

	safeName := strings.ReplaceAll(strings.ToLower(name), " ", "_")
	filename := fmt.Sprintf("%03d_%s.sql", nextVer, safeName)
	filepath := filepath.Join(m.migrationsDir, filename)

	content := fmt.Sprintf("-- Migration %d: %s\n-- Created at %s\n\n", nextVer, name, time.Now().Format(time.RFC3339))
	if err := os.WriteFile(filepath, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("migrate: 创建迁移文件失败: %w", err)
	}

	return filepath, nil
}

func SchemaDump(ctx context.Context, adapter DBAdapter) ([]byte, error) {
	tables, err := adapter.GetTables(ctx)
	if err != nil {
		return nil, err
	}

	var schemas []*TableSchema
	for _, table := range tables {
		schema, err := adapter.GetTableSchema(ctx, table)
		if err != nil {
			continue
		}
		schemas = append(schemas, schema)
	}

	return json.MarshalIndent(schemas, "", "  ")
}
