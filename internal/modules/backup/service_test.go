package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Allinost/go-backend-core/internal/services/migrate"
	"github.com/Allinost/go-backend-core/internal/services/storage"
	"github.com/stretchr/testify/require"
)

type fakeAdapter struct {
	tables  map[string][]map[string]any
	columns map[string][]migrate.ColumnInfo
}

func newFakeAdapter() *fakeAdapter {
	return &fakeAdapter{tables: map[string][]map[string]any{}, columns: map[string][]migrate.ColumnInfo{}}
}

func (d *fakeAdapter) addTable(name string, columns []string, rows ...map[string]any) {
	cols := make([]migrate.ColumnInfo, 0, len(columns))
	for _, col := range columns {
		cols = append(cols, migrate.ColumnInfo{Name: col, Type: "TEXT", Nullable: true})
	}
	d.columns[name] = cols
	d.tables[name] = rows
}

func (d *fakeAdapter) Type() migrate.DBType           { return migrate.DBTypePostgres }
func (d *fakeAdapter) Ping(ctx context.Context) error { return nil }
func (d *fakeAdapter) GetTables(ctx context.Context) ([]string, error) {
	out := make([]string, 0, len(d.tables))
	for name := range d.tables {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}
func (d *fakeAdapter) GetTableSchema(ctx context.Context, table string) (*migrate.TableSchema, error) {
	return &migrate.TableSchema{Name: table, Columns: d.columns[table]}, nil
}
func (d *fakeAdapter) GetColumns(ctx context.Context, table string) ([]migrate.ColumnInfo, error) {
	cols, ok := d.columns[table]
	if !ok {
		return nil, errors.New("table not found: " + table)
	}
	return cols, nil
}
func (d *fakeAdapter) SelectAll(ctx context.Context, table string, columns []string, where string, batchSize int, fn func(rows []map[string]any) error) error {
	if len(columns) == 1 && strings.Contains(strings.ToUpper(columns[0]), "MAX(VERSION)") {
		maxVersion := 0
		for _, row := range d.tables["_migrations"] {
			if n, ok := toInt(row["version"]); ok && n > maxVersion {
				maxVersion = n
			}
		}
		return fn([]map[string]any{{"max_version": maxVersion}})
	}
	rows, ok := d.tables[table]
	if !ok {
		return errors.New("relation does not exist: " + table)
	}
	if len(rows) == 0 {
		return nil
	}
	return fn(rows)
}
func (d *fakeAdapter) InsertBatch(ctx context.Context, table string, columns []string, rows []map[string]any) error {
	d.tables[table] = append(d.tables[table], rows...)
	return nil
}
func (d *fakeAdapter) Exec(ctx context.Context, sql string, args ...any) error { return nil }
func (d *fakeAdapter) ExecRaw(ctx context.Context, sql string) error           { return nil }
func (d *fakeAdapter) Truncate(ctx context.Context, table string) error {
	delete(d.tables, table)
	return nil
}
func (d *fakeAdapter) CreateTableIfNotExists(ctx context.Context, s *migrate.TableSchema) error {
	d.columns[s.Name] = s.Columns
	return nil
}
func (d *fakeAdapter) Quote(name string) string { return `"` + name + `"` }

type memoryJobStore struct {
	mu    sync.Mutex
	seq   int64
	items map[int64]Job
}

func newMemoryJobStore() *memoryJobStore {
	return &memoryJobStore{items: map[int64]Job{}}
}

func cloneJob(job Job) Job {
	out := job
	out.Modules = append([]string(nil), job.Modules...)
	out.Tables = append([]string(nil), job.Tables...)
	out.Report = append([]byte(nil), job.Report...)
	if job.StartedAt != nil {
		t := *job.StartedAt
		out.StartedAt = &t
	}
	if job.FinishedAt != nil {
		t := *job.FinishedAt
		out.FinishedAt = &t
	}
	if out.Modules == nil {
		out.Modules = []string{}
	}
	if out.Tables == nil {
		out.Tables = []string{}
	}
	return out
}

func (s *memoryJobStore) Create(ctx context.Context, job *Job) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	job.ID = s.seq
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}
	if job.Status == "" {
		job.Status = StatusPending
	}
	saved := cloneJob(*job)
	s.items[saved.ID] = saved
	out := cloneJob(saved)
	return &out, nil
}

func (s *memoryJobStore) Get(ctx context.Context, id int64) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.items[id]
	if !ok {
		return nil, ErrJobNotFound
	}
	out := cloneJob(job)
	return &out, nil
}

func (s *memoryJobStore) Update(ctx context.Context, job *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[job.ID]; !ok {
		return ErrJobNotFound
	}
	s.items[job.ID] = cloneJob(*job)
	return nil
}

func (s *memoryJobStore) List(ctx context.Context, filter *JobFilter) ([]Job, bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if filter == nil {
		filter = &JobFilter{}
	}
	filter.Normalize()
	items := make([]Job, 0)
	for _, job := range s.items {
		if filter.Type != "" && job.Type != filter.Type {
			continue
		}
		if filter.Status != "" && job.Status != filter.Status {
			continue
		}
		items = append(items, cloneJob(job))
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID > items[j].ID })
	total := len(items)
	start := filter.Offset()
	if start > len(items) {
		start = len(items)
	}
	end := start + filter.PageSize
	hasMore := end < len(items)
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], hasMore, total, nil
}

func chattyAdapter() *fakeAdapter {
	db := newFakeAdapter()
	db.addTable("_migrations", []string{"version"}, map[string]any{"version": int64(32)})
	db.addTable("zzz_asset_account", []string{"id", "name"},
		map[string]any{"id": 1, "name": "招商银行"},
		map[string]any{"id": 2, "name": "现金"})
	db.addTable("users", []string{"id", "username"}, map[string]any{"id": 1, "username": "admin"})
	db.addTable("zzz_ia_positions", []string{"id"}, map[string]any{"id": "p1"})
	return db
}

func TestExportAndDryRun(t *testing.T) {
	ctx := context.Background()
	db := chattyAdapter()
	store := storage.NewMemoryStore()
	jobs := newMemoryJobStore()
	svc := NewService(db, store, jobs)

	catalog, err := svc.ModuleCatalog(ctx)
	require.NoError(t, err)
	byName := map[string]ModuleCatalog{}
	for _, item := range catalog {
		byName[item.Name] = item
	}
	require.Contains(t, byName["asset"].Tables, "zzz_asset_account")
	require.Contains(t, byName["auth"].Tables, "users")
	require.Contains(t, byName["ia"].Tables, "zzz_ia_positions")
	require.Contains(t, byName["system"].Tables, "_migrations")

	_, err = svc.CreateExportJob(ctx, &ExportReq{Modules: []string{"not-a-module"}}, "tester")
	require.True(t, errors.Is(err, ErrInvalidModule))

	job, err := svc.CreateExportJob(ctx, &ExportReq{Modules: []string{"auth", "asset"}}, "tester")
	require.NoError(t, err)
	require.Equal(t, []string{"asset", "auth"}, job.Modules)
	require.Equal(t, []string{"users", "zzz_asset_account"}, job.Tables)
	require.Equal(t, StatusPending, job.Status)

	require.NoError(t, svc.ExecuteJob(ctx, job.ID))
	saved, err := svc.GetJob(ctx, job.ID)
	require.NoError(t, err)
	require.Equal(t, StatusSuccess, saved.Status)
	require.NotNil(t, saved.StartedAt)
	require.NotNil(t, saved.FinishedAt)
	require.Equal(t, 2, saved.TotalTables)
	require.Equal(t, int64(3), saved.TotalRows)
	require.Len(t, saved.Checksum, 64)
	require.Equal(t, "backup/exports/1/manifest.json", saved.ManifestKey)
	require.Equal(t, "backup/exports/1/data.json", saved.DataKey)
	exists, err := store.Exists(ctx, saved.ManifestKey)
	require.NoError(t, err)
	require.True(t, exists)
	exists, err = store.Exists(ctx, saved.DataKey)
	require.NoError(t, err)
	require.True(t, exists)

	var manifest ExportManifest
	require.NoError(t, json.Unmarshal(saved.Report, &manifest))
	require.Equal(t, ManifestSchemaVersion, manifest.SchemaVersion)
	require.Equal(t, 32, manifest.MigrationVersion)
	require.Equal(t, []string{"asset", "auth"}, manifest.Modules)
	require.Len(t, manifest.ModuleSummaries, 2)
	require.Len(t, manifest.Tables, 2)
	for _, table := range manifest.Tables {
		require.NotEmpty(t, table.SHA256)
		require.NotEmpty(t, table.Columns)
	}

	dry, err := svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey}, "tester")
	require.NoError(t, err)
	require.NotNil(t, dry.Report)
	require.True(t, dry.Report.OK)
	require.True(t, dry.Report.ChecksumVerified)
	require.True(t, dry.Report.MigrationCompatible)
	require.Equal(t, manifest.ArchiveSHA256, dry.Report.ArchiveSHA256)
	require.Equal(t, 2, dry.Report.TotalTables)
	require.Equal(t, int64(3), dry.Report.TotalRows)
	require.Empty(t, dry.Report.Issues)
	require.Equal(t, StatusSuccess, dry.Job.Status)
	require.Equal(t, JobTypeRestoreDryRun, dry.Job.Type)
	require.NotEmpty(t, dry.Job.Report)

	// 篡改归档后校验和必须失败，并记录 failed 任务。
	dataBytes, err := svc.downloadObject(ctx, saved.DataKey)
	require.NoError(t, err)
	tampered := append([]byte(nil), dataBytes...)
	tampered[0] = ' '
	_, err = store.Upload(ctx, saved.DataKey, bytes.NewReader(tampered))
	require.NoError(t, err)
	_, err = svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "SHA256")
	list, err := svc.ListJobs(ctx, &JobFilter{Type: JobTypeRestoreDryRun})
	require.NoError(t, err)
	require.NotEmpty(t, list.Items)
	require.Equal(t, StatusFailed, list.Items[0].Status)
	require.Contains(t, list.Items[0].Error, "SHA256")
}

func TestStartExportJobEncryptedArchiveAndDryRun(t *testing.T) {
	ctx := context.Background()
	db := chattyAdapter()
	store := storage.NewMemoryStore()
	jobs := newMemoryJobStore()
	svc := NewService(db, store, jobs)

	_, err := svc.StartExportJob(ctx, &ExportReq{Modules: []string{"auth"}, Password: "short"}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrInvalidRequest))

	job, err := svc.StartExportJob(ctx, &ExportReq{
		Modules: []string{"auth"}, Password: "backup-pass-2026",
	}, "tester")
	require.NoError(t, err)

	var saved *Job
	deadline := time.Now().Add(10 * time.Second)
	for {
		saved, err = svc.GetJob(ctx, job.ID)
		require.NoError(t, err)
		if saved.Status == StatusSuccess || saved.Status == StatusFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("export job did not finish: %+v", saved)
		}
		time.Sleep(10 * time.Millisecond)
	}
	require.Equal(t, StatusSuccess, saved.Status, saved.Error)
	require.True(t, saved.Encrypted)
	require.NotEmpty(t, saved.Checksum)
	require.NotEmpty(t, saved.ManifestKey)
	require.NotEmpty(t, saved.DataKey)

	// 加密归档不应以明文 JSON 上传。
	raw, err := svc.downloadObject(ctx, saved.DataKey)
	require.NoError(t, err)
	require.False(t, json.Valid(raw))

	var manifest ExportManifest
	require.NoError(t, json.Unmarshal(saved.Report, &manifest))
	require.True(t, manifest.Encrypted)
	require.NotEmpty(t, manifest.EncryptionSalt)

	_, err = svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrInvalidRequest))

	_, err = svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey, Password: "wrong-password"}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))

	dry, err := svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey, Password: "backup-pass-2026"}, "tester")
	require.NoError(t, err)
	require.True(t, dry.Report.OK)
	require.True(t, dry.Report.ChecksumVerified)
	require.Equal(t, saved.Checksum, dry.Report.ArchiveSHA256)
	require.True(t, dry.Job.Encrypted)
}

func TestDryRunDetectsSchemaAndMigrationDrift(t *testing.T) {
	ctx := context.Background()
	db := chattyAdapter()
	store := storage.NewMemoryStore()
	jobs := newMemoryJobStore()
	svc := NewService(db, store, jobs)
	job, err := svc.CreateExportJob(ctx, &ExportReq{Modules: []string{"asset", "auth"}}, "tester")
	require.NoError(t, err)
	require.NoError(t, svc.ExecuteJob(ctx, job.ID))
	saved, err := svc.GetJob(ctx, job.ID)
	require.NoError(t, err)

	// 目标库版本更低、缺表、缺列、列更多。
	target := newFakeAdapter()
	target.addTable("_migrations", []string{"version"}, map[string]any{"version": int64(31)})
	target.addTable("zzz_asset_account", []string{"id", "extra_col"}, map[string]any{"id": 1})
	svc2 := NewService(target, store, newMemoryJobStore())
	report, err := svc2.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey}, "tester")
	require.NoError(t, err)
	require.False(t, report.Report.OK)
	require.False(t, report.Report.MigrationCompatible)
	require.True(t, report.Report.ChecksumVerified)
	require.Equal(t, []string{"users"}, report.Report.MissingTables)
	require.NotEmpty(t, report.Report.Issues)
	require.NotEmpty(t, report.Report.Warnings)
	foundColumnDiff := false
	for _, diff := range report.Report.ColumnDiffs {
		if diff.Table == "zzz_asset_account" {
			require.Equal(t, []string{"name"}, diff.MissingInTarget)
			require.Equal(t, []string{"extra_col"}, diff.ExtraInTarget)
			foundColumnDiff = true
		}
	}
	require.True(t, foundColumnDiff)
	// dry-run 不写入业务数据。
	require.Len(t, target.tables["zzz_asset_account"], 1)
}

func TestExportAllModulesAndJobList(t *testing.T) {
	ctx := context.Background()
	svc := NewService(chattyAdapter(), storage.NewMemoryStore(), newMemoryJobStore())
	job, err := svc.CreateExportJob(ctx, &ExportReq{}, "tester")
	require.NoError(t, err)
	require.Contains(t, job.Modules, "asset")
	require.Contains(t, job.Modules, "auth")
	require.Contains(t, job.Modules, "ia")
	require.Contains(t, job.Modules, "system")
	require.NoError(t, svc.ExecuteJob(ctx, job.ID))
	require.NoError(t, svc.ExecuteJob(ctx, job.ID)) // 幂等：已完成任务不重复执行
	list, err := svc.ListJobs(ctx, &JobFilter{Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, 1, list.Total)
	require.Equal(t, 1, len(list.Items))
	require.Equal(t, job.ID, list.Items[0].ID)
	_, err = svc.GetJob(ctx, 999)
	require.True(t, errors.Is(err, ErrJobNotFound))
}
