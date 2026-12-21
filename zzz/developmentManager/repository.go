package developmentmanager

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableProject  = "zzz_development_manager_project"
	tableRelation = "zzz_development_manager_project_relation"
	tableAsset    = "zzz_development_manager_project_asset"

	projectColumns = "id, project_key, name, type, COALESCE(description, '') AS description, " +
		"COALESCE(repo_url, '') AS repo_url, COALESCE(repo_path, '') AS repo_path, COALESCE(default_branch, '') AS default_branch, " +
		"COALESCE(tech_stack::text, '[]') AS tech_stack, COALESCE(status, '') AS status, deleted, deleted_at, " +
		"COALESCE(created_by, '') AS created_by, COALESCE(updated_by, '') AS updated_by, created_at, updated_at"

	relationColumns = "id, from_project_id, to_project_id, relation_type, note, deleted, deleted_at, " +
		"created_by, created_at, updated_at"

	assetColumns = "id, project_id, category, title, uri, format, version, size, checksum, note, " +
		"deleted, deleted_at, created_at, updated_at"
)

// Repository 数据访问层
type Repository struct {
	db *sql.DB
}

// NewRepository 创建 Repository
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(query), args...)
}

func (r *Repository) queryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, dbutil.Rebind(query), args...)
}

func (r *Repository) exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, dbutil.Rebind(query), args...)
}

func isDuplicateKey(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "duplicate key") || strings.Contains(s, "duplicate entry")
}

func execTx(ctx context.Context, tx *sql.Tx, query string, args ...any) (sql.Result, error) {
	return tx.ExecContext(ctx, dbutil.Rebind(query), args...)
}

func queryRowTx(ctx context.Context, tx *sql.Tx, query string, args ...any) *sql.Row {
	return tx.QueryRowContext(ctx, dbutil.Rebind(query), args...)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(row rowScanner) (*Project, error) {
	var p Project
	var techStack sql.NullString
	var deletedAt sql.NullTime
	err := row.Scan(&p.ID, &p.ProjectKey, &p.Name, &p.Type, &p.Description, &p.RepoURL, &p.RepoPath,
		&p.DefaultBranch, &techStack, &p.Status, &p.Deleted, &deletedAt, &p.CreatedBy, &p.UpdatedBy,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if techStack.Valid && techStack.String != "" {
		_ = json.Unmarshal([]byte(techStack.String), &p.TechStack)
	}
	if deletedAt.Valid {
		t := deletedAt.Time
		p.DeletedAt = &t
	}
	return &p, nil
}

func scanRelation(row rowScanner) (*ProjectRelation, error) {
	var r ProjectRelation
	var deletedAt sql.NullTime
	var fromKey, fromName, toKey, toName sql.NullString
	err := row.Scan(&r.ID, &r.FromProjectID, &r.ToProjectID, &r.RelationType, &r.Note, &r.Deleted,
		&deletedAt, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt, &fromKey, &fromName, &toKey, &toName)
	if err != nil {
		return nil, err
	}
	r.FromProjectKey = fromKey.String
	r.FromProjectName = fromName.String
	r.ToProjectKey = toKey.String
	r.ToProjectName = toName.String
	return &r, nil
}

func scanAsset(row rowScanner) (*ProjectAsset, error) {
	var a ProjectAsset
	var deletedAt sql.NullTime
	err := row.Scan(&a.ID, &a.ProjectID, &a.Category, &a.Title, &a.URI, &a.Format, &a.Version,
		&a.Size, &a.Checksum, &a.Note, &a.Deleted, &deletedAt, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ---------- 项目 ----------

// ListProjects 分页查询项目（默认仅未删除，deleted 参数可切换）
func (r *Repository) ListProjects(ctx context.Context, req *ListProjectsReq) ([]Project, bool, int, error) {
	req.Normalize()

	var conditions []string
	var args []any
	conditions = append(conditions, "1=1")

	if req.Deleted == nil || !*req.Deleted {
		conditions = append(conditions, "deleted = false")
	} else {
		conditions = append(conditions, "deleted = true")
	}
	if req.Type != "" {
		conditions = append(conditions, "type = ?")
		args = append(args, req.Type)
	}
	if req.Status != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, req.Status)
	}
	if req.Keyword != "" {
		conditions = append(conditions, "(name ILIKE ? OR project_key ILIKE ? OR description ILIKE ?)")
		like := "%" + req.Keyword + "%"
		args = append(args, like, like, like)
	}
	where := strings.Join(conditions, " AND ")

	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableProject+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}

	limit := req.PageSize + 1
	query := "SELECT " + projectColumns + " FROM " + tableProject + " WHERE " + where +
		" ORDER BY id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, query, append(args, limit, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()

	var items []Project
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}

	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

// GetProject 按 ID 查询项目（含已删除，由 deleted 字段区分）
func (r *Repository) GetProject(ctx context.Context, id int64) (*Project, error) {
	p, err := scanProject(r.queryRow(ctx,
		"SELECT "+projectColumns+" FROM "+tableProject+" WHERE id = ?", id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, NewDevelopmentManagerError(ErrProjectNotFound)
		}
		return nil, err
	}
	return p, nil
}

// GetProjectByKey 按唯一键查询项目（含已删除）
func (r *Repository) GetProjectByKey(ctx context.Context, key string) (*Project, error) {
	p, err := scanProject(r.queryRow(ctx,
		"SELECT "+projectColumns+" FROM "+tableProject+" WHERE project_key = ?", key))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, NewDevelopmentManagerError(ErrProjectNotFound)
		}
		return nil, err
	}
	return p, nil
}

// CreateProject 新建项目
func (r *Repository) CreateProject(ctx context.Context, p *Project) (*Project, error) {
	techStack := "null"
	if len(p.TechStack) > 0 {
		b, _ := json.Marshal(p.TechStack)
		techStack = string(b)
	}
	status := p.Status
	if status == "" {
		status = ProjectStatusActive
	}
	var id int64
	err := r.queryRow(ctx,
		"INSERT INTO "+tableProject+
			" (project_key, name, type, description, repo_url, repo_path, default_branch, tech_stack, status, created_by, updated_by)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
		p.ProjectKey, p.Name, p.Type, p.Description, p.RepoURL, p.RepoPath, p.DefaultBranch,
		techStack, status, p.CreatedBy, p.UpdatedBy).Scan(&id)
	if err != nil {
		if isDuplicateKey(err) {
			return nil, NewDevelopmentManagerError(ErrDuplicateProjectKey)
		}
		return nil, err
	}
	return r.GetProject(ctx, id)
}

// UpdateProject 全量更新项目
func (r *Repository) UpdateProject(ctx context.Context, p *Project) (*Project, error) {
	techStack := "null"
	if len(p.TechStack) > 0 {
		b, _ := json.Marshal(p.TechStack)
		techStack = string(b)
	}
	res, err := r.exec(ctx,
		"UPDATE "+tableProject+
			" SET project_key=?, name=?, type=?, description=?, repo_url=?, repo_path=?, default_branch=?, "+
			"tech_stack=?, status=?, updated_by=? WHERE id=? AND deleted=false",
		p.ProjectKey, p.Name, p.Type, p.Description, p.RepoURL, p.RepoPath, p.DefaultBranch,
		techStack, p.Status, p.UpdatedBy, p.ID)
	if err != nil {
		if isDuplicateKey(err) {
			return nil, NewDevelopmentManagerError(ErrDuplicateProjectKey)
		}
		return nil, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		// 区分不存在与已删除
		if _, err := r.GetProject(ctx, p.ID); err != nil {
			return nil, err
		}
		return nil, NewDevelopmentManagerError(ErrProjectNotFound)
	}
	return r.GetProject(ctx, p.ID)
}

// ListDependents 查询引用了指定项目的启用中关联（被依赖方视角，用于删除前二次确认）
func (r *Repository) ListDependents(ctx context.Context, projectID int64) ([]ProjectRelation, error) {
	query := "SELECT r.id, r.from_project_id, r.to_project_id, r.relation_type, r.note, r.deleted, " +
		"r.deleted_at, r.created_by, r.created_at, r.updated_at, " +
		"fp.project_key, fp.name, tp.project_key, tp.name " +
		"FROM " + tableRelation + " r " +
		"LEFT JOIN " + tableProject + " fp ON fp.id = r.from_project_id " +
		"LEFT JOIN " + tableProject + " tp ON tp.id = r.to_project_id " +
		"WHERE r.to_project_id = ? AND r.deleted = false ORDER BY r.id DESC"
	rows, err := r.query(ctx, query, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ProjectRelation
	for rows.Next() {
		rel, err := scanRelation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *rel)
	}
	return items, rows.Err()
}

// DeleteProjectTx 在事务中软删除项目并级联标记关联与资产
func (r *Repository) DeleteProjectTx(ctx context.Context, projectID int64, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := execTx(ctx, tx,
		"UPDATE "+tableProject+" SET deleted=true, deleted_at=? WHERE id=? AND deleted=false", now, projectID); err != nil {
		return err
	}
	if err := r.CascadeDeleteRelations(ctx, tx, projectID, now); err != nil {
		return err
	}
	if err := r.CascadeDeleteAssets(ctx, tx, projectID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// RestoreProjectTx 在事务中恢复软删除项目，并仅恢复与项目同一删除批次的关联与资产。
func (r *Repository) RestoreProjectTx(ctx context.Context, projectID int64, deletedAt, now time.Time, actor string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := execTx(ctx, tx,
		"UPDATE "+tableProject+" SET deleted=false, deleted_at=NULL, updated_by=?, updated_at=? WHERE id=? AND deleted=true AND deleted_at=?",
		actor, now, projectID, deletedAt)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return NewDevelopmentManagerError(ErrProjectNotFound)
	}
	if _, err := execTx(ctx, tx,
		"UPDATE "+tableRelation+" SET deleted=false, deleted_at=NULL, updated_at=? WHERE deleted=true AND deleted_at=? AND (from_project_id=? OR to_project_id=?)",
		now, deletedAt, projectID, projectID); err != nil {
		return err
	}
	if _, err := execTx(ctx, tx,
		"UPDATE "+tableAsset+" SET deleted=false, deleted_at=NULL, updated_at=? WHERE deleted=true AND deleted_at=? AND project_id=?",
		now, deletedAt, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// CascadeDeleteRelations 删除项目时级联标记其发出与收到的关联为已删除
func (r *Repository) CascadeDeleteRelations(ctx context.Context, exec execer, projectID int64, now time.Time) error {
	_, err := exec.ExecContext(ctx,
		dbutil.Rebind("UPDATE "+tableRelation+" SET deleted=true, deleted_at=? WHERE deleted=false AND (from_project_id=? OR to_project_id=?)"),
		now, projectID, projectID)
	return err
}

// CascadeDeleteAssets 删除项目时级联标记其资产索引为已删除
func (r *Repository) CascadeDeleteAssets(ctx context.Context, exec execer, projectID int64, now time.Time) error {
	_, err := exec.ExecContext(ctx,
		dbutil.Rebind("UPDATE "+tableAsset+" SET deleted=true, deleted_at=? WHERE deleted=false AND project_id=?"),
		now, projectID)
	return err
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// ---------- 关联 ----------

// ListRelations 查询项目关联（含两端项目 key/名称，from 与 to 任一端命中即返回）
func (r *Repository) ListRelations(ctx context.Context, projectID int64, req *ListRelationsReq) ([]ProjectRelation, bool, int, error) {
	req.Normalize()

	var conditions []string
	var args []any
	conditions = append(conditions, "(from_project_id = ? OR to_project_id = ?)")
	args = append(args, projectID, projectID)

	if req.Deleted == nil || !*req.Deleted {
		conditions = append(conditions, "r.deleted = false")
	} else {
		conditions = append(conditions, "r.deleted = true")
	}
	if req.Type != "" {
		conditions = append(conditions, "r.relation_type = ?")
		args = append(args, req.Type)
	}
	where := strings.Join(conditions, " AND ")

	var total int
	countQuery := "SELECT COUNT(*) FROM " + tableRelation + " r WHERE " + where
	if err := r.queryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}

	base := "FROM " + tableRelation + " r " +
		"LEFT JOIN " + tableProject + " fp ON fp.id = r.from_project_id " +
		"LEFT JOIN " + tableProject + " tp ON tp.id = r.to_project_id " +
		"WHERE " + where
	selectCols := "SELECT r.id, r.from_project_id, r.to_project_id, r.relation_type, r.note, r.deleted, " +
		"r.deleted_at, r.created_by, r.created_at, r.updated_at, fp.project_key, fp.name, tp.project_key, tp.name "

	query := selectCols + base + " ORDER BY r.id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, query, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()

	var items []ProjectRelation
	for rows.Next() {
		rel, err := scanRelation(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *rel)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}

	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

// GetRelation 查询单条关联
func (r *Repository) GetRelation(ctx context.Context, id int64) (*ProjectRelation, error) {
	query := "SELECT r.id, r.from_project_id, r.to_project_id, r.relation_type, r.note, r.deleted, " +
		"r.deleted_at, r.created_by, r.created_at, r.updated_at, " +
		"fp.project_key, fp.name, tp.project_key, tp.name " +
		"FROM " + tableRelation + " r " +
		"LEFT JOIN " + tableProject + " fp ON fp.id = r.from_project_id " +
		"LEFT JOIN " + tableProject + " tp ON tp.id = r.to_project_id " +
		"WHERE r.id = ?"
	rel, err := scanRelation(r.queryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, NewDevelopmentManagerError(ErrRelationNotFound)
		}
		return nil, err
	}
	return rel, nil
}

// RelationExists 判断同两端同类型的未删除关联是否已存在
func (r *Repository) RelationExists(ctx context.Context, fromID, toID int64, relType string) (bool, error) {
	var n int
	err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableRelation+
			" WHERE from_project_id=? AND to_project_id=? AND relation_type=? AND deleted=false",
		fromID, toID, relType).Scan(&n)
	return n > 0, err
}

// CreateRelation 新建关联
func (r *Repository) CreateRelation(ctx context.Context, rel *ProjectRelation) (*ProjectRelation, error) {
	var id int64
	err := r.queryRow(ctx,
		"INSERT INTO "+tableRelation+" (from_project_id, to_project_id, relation_type, note, created_by) VALUES (?, ?, ?, ?, ?) RETURNING id",
		rel.FromProjectID, rel.ToProjectID, rel.RelationType, rel.Note, rel.CreatedBy).Scan(&id)
	if err != nil {
		if isDuplicateKey(err) {
			return nil, NewDevelopmentManagerError(ErrDuplicateProjectKey)
		}
		return nil, err
	}
	return r.GetRelation(ctx, id)
}

// SoftDeleteRelation 软删除关联
func (r *Repository) SoftDeleteRelation(ctx context.Context, id int64, now time.Time) error {
	res, err := r.exec(ctx,
		"UPDATE "+tableRelation+" SET deleted=true, deleted_at=? WHERE id=? AND deleted=false", now, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		if _, err := r.GetRelation(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// ---------- 资产 ----------

// ListAssets 分页查询项目资产索引
func (r *Repository) ListAssets(ctx context.Context, projectID int64, req *ListAssetsReq) ([]ProjectAsset, bool, int, error) {
	req.Normalize()

	var conditions []string
	var args []any
	conditions = append(conditions, "project_id = ?")
	args = append(args, projectID)
	if req.Deleted == nil || !*req.Deleted {
		conditions = append(conditions, "deleted = false")
	} else {
		conditions = append(conditions, "deleted = true")
	}
	if req.Category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, req.Category)
	}
	where := strings.Join(conditions, " AND ")

	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableAsset+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}

	query := "SELECT " + assetColumns + " FROM " + tableAsset + " WHERE " + where +
		" ORDER BY id DESC LIMIT ? OFFSET ?"
	rows, err := r.query(ctx, query, append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()

	var items []ProjectAsset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, false, 0, err
	}

	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

// ListDirectoryAssets 查询项目下目录型资产（format=dir）
func (r *Repository) ListDirectoryAssets(ctx context.Context, projectID int64) ([]ProjectAsset, error) {
	rows, err := r.query(ctx,
		"SELECT "+assetColumns+" FROM "+tableAsset+
			" WHERE project_id = ? AND deleted = false AND format = 'dir' ORDER BY id ASC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ProjectAsset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *a)
	}
	return items, rows.Err()
}

// GetAsset 查询单条资产索引
func (r *Repository) GetAsset(ctx context.Context, id int64) (*ProjectAsset, error) {
	a, err := scanAsset(r.queryRow(ctx,
		"SELECT "+assetColumns+" FROM "+tableAsset+" WHERE id = ?", id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, NewDevelopmentManagerError(ErrAssetNotFound)
		}
		return nil, err
	}
	return a, nil
}

// AssetExists 判断同项目同 URI 的未删除资产是否已存在（seed 幂等用）
func (r *Repository) AssetExists(ctx context.Context, projectID int64, uri string) (bool, error) {
	var n int
	err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableAsset+" WHERE project_id=? AND uri=? AND deleted=false",
		projectID, uri).Scan(&n)
	return n > 0, err
}

// CreateAsset 新建资产索引
func (r *Repository) CreateAsset(ctx context.Context, a *ProjectAsset) (*ProjectAsset, error) {
	var id int64
	err := r.queryRow(ctx,
		"INSERT INTO "+tableAsset+
			" (project_id, category, title, uri, format, version, size, checksum, note) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
		a.ProjectID, a.Category, a.Title, a.URI, a.Format, a.Version, a.Size, a.Checksum, a.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetAsset(ctx, id)
}

// SoftDeleteAsset 软删除资产索引
func (r *Repository) SoftDeleteAsset(ctx context.Context, id int64, now time.Time) error {
	res, err := r.exec(ctx,
		"UPDATE "+tableAsset+" SET deleted=true, deleted_at=? WHERE id=? AND deleted=false", now, id)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		if _, err := r.GetAsset(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// ---------- 统计 ----------

// Stats 汇总仪表盘统计
func (r *Repository) Stats(ctx context.Context) (*StatsResp, error) {
	resp := &StatsResp{
		ProjectsByType:   map[string]int{},
		ProjectsByStatus: map[string]int{},
	}

	rows, err := r.query(ctx,
		"SELECT type, status, COUNT(*) FROM "+tableProject+" WHERE deleted=false GROUP BY type, status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t, s string
		var n int
		if err := rows.Scan(&t, &s, &n); err != nil {
			return nil, err
		}
		resp.ProjectsByType[t] += n
		resp.ProjectsByStatus[s] += n
		resp.ProjectsTotal += n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableProject+" WHERE deleted=true").Scan(&resp.ProjectsDeleted); err != nil {
		return nil, err
	}
	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableRelation+" WHERE deleted=false").Scan(&resp.RelationsActive); err != nil {
		return nil, err
	}
	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableAsset+" WHERE deleted=false").Scan(&resp.AssetsTotal); err != nil {
		return nil, err
	}

	taskRows, err := r.query(ctx,
		"SELECT status, COUNT(*) FROM "+tableTask+" WHERE deleted=false GROUP BY status")
	if err != nil {
		return nil, err
	}
	defer taskRows.Close()
	for taskRows.Next() {
		var status string
		var n int
		if err := taskRows.Scan(&status, &n); err != nil {
			return nil, err
		}
		resp.TasksTotal += n
		switch status {
		case "done":
			resp.TasksDone += n
		case "doing":
			resp.TasksDoing += n
		case "blocked":
			resp.TasksBlocked += n
		}
	}
	if err := taskRows.Err(); err != nil {
		return nil, err
	}

	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableMilestone+" WHERE deleted=false AND status='active'").Scan(&resp.MilestonesActive); err != nil {
		return nil, err
	}
	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableRisk+" WHERE deleted=false AND status IN ('open','mitigating')").Scan(&resp.RisksOpen); err != nil {
		return nil, err
	}
	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableRelease+" WHERE deleted=false").Scan(&resp.ReleasesTotal); err != nil {
		return nil, err
	}
	if err := r.queryRow(ctx,
		"SELECT COUNT(*) FROM "+tableRelease+" WHERE deleted=false AND status='deployed'").Scan(&resp.ReleasesDeployed); err != nil {
		return nil, err
	}
	return resp, nil
}
