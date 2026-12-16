package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

var ErrJobNotFound = errors.New("备份任务不存在")

type JobStore interface {
	Create(ctx context.Context, job *Job) (*Job, error)
	Get(ctx context.Context, id int64) (*Job, error)
	Update(ctx context.Context, job *Job) error
	List(ctx context.Context, filter *JobFilter) ([]Job, bool, int, error)
}

const tableBackupJob = "zzz_backup_job"

const jobColumns = `id, type, status, modules::text, tables::text, source_key, manifest_key, data_key,
	encrypted, checksum, total_tables, total_rows, total_size, error, report::text,
	created_by, created_at, started_at, finished_at`

type PostgresJobStore struct {
	db *sql.DB
}

func NewPostgresJobStore(db *sql.DB) *PostgresJobStore {
	return &PostgresJobStore{db: db}
}

func scanJob(scanner interface{ Scan(dest ...any) error }) (*Job, error) {
	var job Job
	var modulesText, tablesText, reportText string
	var startedAt, finishedAt sql.NullTime
	if err := scanner.Scan(
		&job.ID, &job.Type, &job.Status, &modulesText, &tablesText,
		&job.SourceKey, &job.ManifestKey, &job.DataKey,
		&job.Encrypted, &job.Checksum, &job.TotalTables, &job.TotalRows, &job.TotalSize,
		&job.Error, &reportText, &job.CreatedBy, &job.CreatedAt, &startedAt, &finishedAt,
	); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(modulesText), &job.Modules)
	_ = json.Unmarshal([]byte(tablesText), &job.Tables)
	if job.Modules == nil {
		job.Modules = []string{}
	}
	if job.Tables == nil {
		job.Tables = []string{}
	}
	if reportText != "" && reportText != "{}" {
		job.Report = json.RawMessage(reportText)
	}
	if startedAt.Valid {
		t := startedAt.Time
		job.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		job.FinishedAt = &t
	}
	return &job, nil
}

func marshalStringList(items []string) string {
	if items == nil {
		items = []string{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func marshalReport(report json.RawMessage) string {
	if len(report) == 0 {
		return "{}"
	}
	if !json.Valid(report) {
		return "{}"
	}
	return string(report)
}

func (s *PostgresJobStore) Create(ctx context.Context, job *Job) (*Job, error) {
	if job.Modules == nil {
		job.Modules = []string{}
	}
	if job.Tables == nil {
		job.Tables = []string{}
	}
	if job.Status == "" {
		job.Status = StatusPending
	}
	if job.Type == "" {
		return nil, errors.New("backup: 任务类型不能为空")
	}
	var id int64
	if err := s.db.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableBackupJob+`
		(type, status, modules, tables, source_key, manifest_key, data_key, encrypted, checksum,
		 total_tables, total_rows, total_size, error, report, created_by, started_at, finished_at)
		VALUES (?, ?, ?::jsonb, ?::jsonb, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, ?)
		RETURNING id`),
		job.Type, job.Status, marshalStringList(job.Modules), marshalStringList(job.Tables),
		job.SourceKey, job.ManifestKey, job.DataKey, job.Encrypted, job.Checksum,
		job.TotalTables, job.TotalRows, job.TotalSize, job.Error, marshalReport(job.Report),
		job.CreatedBy, job.StartedAt, job.FinishedAt).Scan(&id); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

func (s *PostgresJobStore) Get(ctx context.Context, id int64) (*Job, error) {
	row := s.db.QueryRowContext(ctx, dbutil.Rebind(`SELECT `+jobColumns+` FROM `+tableBackupJob+` WHERE id = ?`), id)
	job, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}
	return job, err
}

func (s *PostgresJobStore) Update(ctx context.Context, job *Job) error {
	res, err := s.db.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableBackupJob+` SET
		status = ?, modules = ?::jsonb, tables = ?::jsonb, source_key = ?, manifest_key = ?, data_key = ?,
		encrypted = ?, checksum = ?, total_tables = ?, total_rows = ?, total_size = ?, error = ?,
		report = ?::jsonb, started_at = ?, finished_at = ? WHERE id = ?`),
		job.Status, marshalStringList(job.Modules), marshalStringList(job.Tables),
		job.SourceKey, job.ManifestKey, job.DataKey, job.Encrypted, job.Checksum,
		job.TotalTables, job.TotalRows, job.TotalSize, job.Error, marshalReport(job.Report),
		job.StartedAt, job.FinishedAt, job.ID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrJobNotFound
	}
	return nil
}

func (s *PostgresJobStore) List(ctx context.Context, filter *JobFilter) ([]Job, bool, int, error) {
	if filter == nil {
		filter = &JobFilter{}
	}
	filter.Normalize()
	conditions := []string{"1 = 1"}
	args := []any{}
	if strings.TrimSpace(filter.Type) != "" {
		conditions = append(conditions, "type = ?")
		args = append(args, strings.TrimSpace(filter.Type))
	}
	if strings.TrimSpace(filter.Status) != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, strings.TrimSpace(filter.Status))
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, dbutil.Rebind(`SELECT COUNT(*) FROM `+tableBackupJob+` WHERE `+where), args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	query := `SELECT ` + jobColumns + ` FROM ` + tableBackupJob + ` WHERE ` + where + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, dbutil.Rebind(query), append(args, filter.PageSize+1, filter.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items := make([]Job, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > filter.PageSize
	if hasMore {
		items = items[:filter.PageSize]
	}
	return items, hasMore, total, nil
}

var _ JobStore = (*PostgresJobStore)(nil)
