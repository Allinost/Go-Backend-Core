package wellness

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

const (
	tableProfile  = "zzz_wellness_profile"
	tableBudget   = "zzz_wellness_budget"
	tableScenario = "zzz_wellness_scenario"

	profileColumns = `id, subject_id, owner_user_id, name, birth_year, gender, basic_coverage_note, note,
		deleted, deleted_at, created_by, updated_by, created_at, updated_at`
	budgetColumns = `b.id, b.profile_id, b.name, b.medical_expense_monthly::text, b.long_term_care_monthly::text,
		b.long_term_care_start_age, b.medical_inflation_rate::float8, b.long_term_care_inflation_rate::float8,
		to_char(b.as_of, 'YYYY-MM-DD'), b.data_quality, b.source, b.note,
		b.deleted, b.deleted_at, b.created_by, b.updated_by, b.created_at, b.updated_at`
	scenarioColumns = `s.id, s.profile_id, s.name, s.health_span_years, s.care_duration_years,
		s.enabled, s.is_default, s.note, s.deleted, s.deleted_at, s.created_by, s.updated_by,
		s.created_at, s.updated_at`
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(q), args...)
}

func (r *Repository) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	return r.db.QueryRowContext(ctx, dbutil.Rebind(q), args...)
}

func (r *Repository) exec(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, dbutil.Rebind(q), args...)
}

func scopeCondition(scope AccessScope, ownerCol, subjectCol string) (string, []any) {
	if scope.All {
		return "TRUE", nil
	}
	cond := "((" + ownerCol + " = ?) OR (" + subjectCol + " IS NOT NULL AND EXISTS (SELECT 1 FROM zzz_fin_subject s WHERE s.id = " + subjectCol + " AND s.deleted = false AND (s.owner_user_id = ? OR EXISTS (SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?)))))"
	return cond, []any{scope.UserID, scope.UserID, scope.UserID}
}

func scanProfile(scanner interface{ Scan(dest ...any) error }) (*Profile, error) {
	var p Profile
	var subjectID sql.NullInt64
	var birthYear sql.NullInt64
	var deletedAt sql.NullTime
	if err := scanner.Scan(&p.ID, &subjectID, &p.OwnerUserID, &p.Name, &birthYear, &p.Gender,
		&p.BasicCoverageNote, &p.Note, &p.Deleted, &deletedAt,
		&p.CreatedBy, &p.UpdatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		p.SubjectID = &v
	}
	if birthYear.Valid {
		p.BirthYear = int(birthYear.Int64)
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		p.DeletedAt = &v
	}
	return &p, nil
}

func scanBudget(scanner interface{ Scan(dest ...any) error }) (*Budget, error) {
	var b Budget
	var medStr, careStr string
	var deletedAt sql.NullTime
	if err := scanner.Scan(&b.ID, &b.ProfileID, &b.Name, &medStr, &careStr,
		&b.LongTermCareStartAge, &b.MedicalInflationRate, &b.LongTermCareInflationRate,
		&b.AsOf, &b.DataQuality, &b.Source, &b.Note,
		&b.Deleted, &deletedAt, &b.CreatedBy, &b.UpdatedBy, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	var err error
	if b.MedicalExpenseMonthly, err = engine.ParseMoney(medStr); err != nil {
		return nil, fmt.Errorf("wellness: 解析医疗预算失败: %w", err)
	}
	if b.LongTermCareMonthly, err = engine.ParseMoney(careStr); err != nil {
		return nil, fmt.Errorf("wellness: 解析长期照护预算失败: %w", err)
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		b.DeletedAt = &v
	}
	return &b, nil
}

func scanScenario(scanner interface{ Scan(dest ...any) error }) (*Scenario, error) {
	var s Scenario
	var deletedAt sql.NullTime
	if err := scanner.Scan(&s.ID, &s.ProfileID, &s.Name, &s.HealthSpanYears, &s.CareDurationYears,
		&s.Enabled, &s.IsDefault, &s.Note, &s.Deleted, &deletedAt,
		&s.CreatedBy, &s.UpdatedBy, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		s.DeletedAt = &v
	}
	return &s, nil
}

// SubjectAccessible 返回主体是否存在及当前用户是否可访问。
func (r *Repository) SubjectAccessible(ctx context.Context, subjectID, userID int64, all bool) (bool, bool, error) {
	var owner sql.NullInt64
	err := r.queryRow(ctx, `SELECT owner_user_id FROM zzz_fin_subject WHERE id = ? AND deleted = false`, subjectID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if all || (owner.Valid && owner.Int64 == userID) {
		return true, true, nil
	}
	var member bool
	if err := r.queryRow(ctx, `SELECT EXISTS(SELECT 1 FROM zzz_fin_subject_member WHERE subject_id = ? AND user_id = ?)`,
		subjectID, userID).Scan(&member); err != nil {
		return true, false, err
	}
	return true, member, nil
}

func (r *Repository) ListProfiles(ctx context.Context, req *ProfileListReq, scope AccessScope) ([]Profile, int, error) {
	conds := []string{"deleted = false"}
	args := []any{}
	if !scope.All {
		cond, scopeArgs := scopeCondition(scope, "owner_user_id", "subject_id")
		conds = append(conds, cond)
		args = append(args, scopeArgs...)
	}
	if req.SubjectID != nil && *req.SubjectID > 0 {
		conds = append(conds, "subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conds = append(conds, "(name ILIKE ? OR note ILIKE ? OR basic_coverage_note ILIKE ?)")
		args = append(args, like, like, like)
	}
	where := strings.Join(conds, " AND ")
	var total int
	if err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+tableProfile+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (req.Page - 1) * req.PageSize
	q := `SELECT ` + profileColumns + ` FROM ` + tableProfile + ` WHERE ` + where + ` ORDER BY updated_at DESC, id DESC LIMIT ? OFFSET ?`
	rows, err := r.query(ctx, q, append(args, req.PageSize, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Profile, 0)
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *p)
	}
	return items, total, rows.Err()
}

func (r *Repository) GetProfile(ctx context.Context, id int64) (*Profile, error) {
	return scanProfile(r.queryRow(ctx, `SELECT `+profileColumns+` FROM `+tableProfile+` WHERE id = ? AND deleted = false`, id))
}

func (r *Repository) CreateProfile(ctx context.Context, p *Profile) (*Profile, error) {
	var id int64
	var birthYear any
	if p.BirthYear > 0 {
		birthYear = p.BirthYear
	}
	err := r.queryRow(ctx, `INSERT INTO `+tableProfile+`
		(subject_id, owner_user_id, name, birth_year, gender, basic_coverage_note, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		p.SubjectID, p.OwnerUserID, p.Name, birthYear, p.Gender, p.BasicCoverageNote, p.Note, p.CreatedBy, p.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetProfile(ctx, id)
}

func (r *Repository) UpdateProfile(ctx context.Context, p *Profile) error {
	var birthYear any
	if p.BirthYear > 0 {
		birthYear = p.BirthYear
	}
	res, err := r.exec(ctx, `UPDATE `+tableProfile+` SET
		subject_id = ?, name = ?, birth_year = ?, gender = ?, basic_coverage_note = ?, note = ?,
		updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		p.SubjectID, p.Name, birthYear, p.Gender, p.BasicCoverageNote, p.Note, p.UpdatedBy, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteProfile(ctx context.Context, id int64, actor string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableBudget+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE profile_id = ? AND deleted = false`), actor, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableScenario+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE profile_id = ? AND deleted = false`), actor, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableProfile+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`), actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (r *Repository) ListBudgets(ctx context.Context, req *BudgetListReq, scope AccessScope) ([]Budget, int, error) {
	conds := []string{"b.deleted = false", "p.deleted = false"}
	args := []any{}
	if !scope.All {
		cond, scopeArgs := scopeCondition(scope, "p.owner_user_id", "p.subject_id")
		conds = append(conds, cond)
		args = append(args, scopeArgs...)
	}
	if req.ProfileID != nil && *req.ProfileID > 0 {
		conds = append(conds, "b.profile_id = ?")
		args = append(args, *req.ProfileID)
	}
	if req.SubjectID != nil && *req.SubjectID > 0 {
		conds = append(conds, "p.subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	where := strings.Join(conds, " AND ")
	from := tableBudget + ` b JOIN ` + tableProfile + ` p ON p.id = b.profile_id`
	var total int
	if err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+from+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (req.Page - 1) * req.PageSize
	q := `SELECT ` + budgetColumns + ` FROM ` + from + ` WHERE ` + where + ` ORDER BY b.as_of DESC, b.updated_at DESC, b.id DESC LIMIT ? OFFSET ?`
	rows, err := r.query(ctx, q, append(args, req.PageSize, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Budget, 0)
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *b)
	}
	return items, total, rows.Err()
}

func (r *Repository) GetBudget(ctx context.Context, id int64) (*Budget, error) {
	return scanBudget(r.queryRow(ctx, `SELECT `+budgetColumns+` FROM `+tableBudget+` b JOIN `+tableProfile+` p ON p.id = b.profile_id
		WHERE b.id = ? AND b.deleted = false AND p.deleted = false`, id))
}

func (r *Repository) CreateBudget(ctx context.Context, b *Budget) (*Budget, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableBudget+`
		(profile_id, name, medical_expense_monthly, long_term_care_monthly, long_term_care_start_age,
		 medical_inflation_rate, long_term_care_inflation_rate, as_of, data_quality, source, note, created_by, updated_by)
		VALUES (?, ?, ?::numeric, ?::numeric, ?, ?, ?, ?::date, ?, ?, ?, ?, ?) RETURNING id`,
		b.ProfileID, b.Name, b.MedicalExpenseMonthly.String(), b.LongTermCareMonthly.String(), b.LongTermCareStartAge,
		b.MedicalInflationRate, b.LongTermCareInflationRate, b.AsOf, b.DataQuality, b.Source, b.Note, b.CreatedBy, b.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetBudget(ctx, id)
}

func (r *Repository) UpdateBudget(ctx context.Context, b *Budget) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudget+` SET
		name = ?, medical_expense_monthly = ?::numeric, long_term_care_monthly = ?::numeric,
		long_term_care_start_age = ?, medical_inflation_rate = ?, long_term_care_inflation_rate = ?,
		as_of = ?::date, data_quality = ?, source = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		b.Name, b.MedicalExpenseMonthly.String(), b.LongTermCareMonthly.String(),
		b.LongTermCareStartAge, b.MedicalInflationRate, b.LongTermCareInflationRate,
		b.AsOf, b.DataQuality, b.Source, b.Note, b.UpdatedBy, b.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteBudget(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, `UPDATE `+tableBudget+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`, actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListScenarios(ctx context.Context, req *ScenarioListReq, scope AccessScope) ([]Scenario, int, error) {
	conds := []string{"s.deleted = false", "p.deleted = false"}
	args := []any{}
	if !scope.All {
		cond, scopeArgs := scopeCondition(scope, "p.owner_user_id", "p.subject_id")
		conds = append(conds, cond)
		args = append(args, scopeArgs...)
	}
	if req.ProfileID != nil && *req.ProfileID > 0 {
		conds = append(conds, "s.profile_id = ?")
		args = append(args, *req.ProfileID)
	}
	if req.SubjectID != nil && *req.SubjectID > 0 {
		conds = append(conds, "p.subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	where := strings.Join(conds, " AND ")
	from := tableScenario + ` s JOIN ` + tableProfile + ` p ON p.id = s.profile_id`
	var total int
	if err := r.queryRow(ctx, `SELECT COUNT(*) FROM `+from+` WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (req.Page - 1) * req.PageSize
	q := `SELECT ` + scenarioColumns + ` FROM ` + from + ` WHERE ` + where + ` ORDER BY s.is_default DESC, s.updated_at DESC, s.id DESC LIMIT ? OFFSET ?`
	rows, err := r.query(ctx, q, append(args, req.PageSize, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Scenario, 0)
	for rows.Next() {
		s, err := scanScenario(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *s)
	}
	return items, total, rows.Err()
}

func (r *Repository) GetScenario(ctx context.Context, id int64) (*Scenario, error) {
	return scanScenario(r.queryRow(ctx, `SELECT `+scenarioColumns+` FROM `+tableScenario+` s JOIN `+tableProfile+` p ON p.id = s.profile_id
		WHERE s.id = ? AND s.deleted = false AND p.deleted = false`, id))
}

func (r *Repository) CreateScenario(ctx context.Context, s *Scenario) (*Scenario, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableScenario+`
		(profile_id, name, health_span_years, care_duration_years, enabled, is_default, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		s.ProfileID, s.Name, s.HealthSpanYears, s.CareDurationYears, s.Enabled, s.IsDefault, s.Note, s.CreatedBy, s.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetScenario(ctx, id)
}

func (r *Repository) UpdateScenario(ctx context.Context, s *Scenario) error {
	res, err := r.exec(ctx, `UPDATE `+tableScenario+` SET
		name = ?, health_span_years = ?, care_duration_years = ?, enabled = ?, is_default = ?, note = ?,
		updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		s.Name, s.HealthSpanYears, s.CareDurationYears, s.Enabled, s.IsDefault, s.Note, s.UpdatedBy, s.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteScenario(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, `UPDATE `+tableScenario+`
		SET deleted = true, deleted_at = now(), updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`, actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ClearDefaultScenarios(ctx context.Context, profileID, excludeID int64) error {
	if excludeID > 0 {
		_, err := r.exec(ctx, `UPDATE `+tableScenario+` SET is_default = false, updated_at = now()
			WHERE profile_id = ? AND deleted = false AND id <> ?`, profileID, excludeID)
		return err
	}
	_, err := r.exec(ctx, `UPDATE `+tableScenario+` SET is_default = false, updated_at = now()
		WHERE profile_id = ? AND deleted = false`, profileID)
	return err
}

// LatestBudgetByProfile 查询指定档案最新的非删除预算（调用方需先校验档案访问权限）。
func (r *Repository) LatestBudgetByProfile(ctx context.Context, profileID int64) (*Budget, error) {
	b, err := scanBudget(r.queryRow(ctx, `SELECT `+budgetColumns+` FROM `+tableBudget+` b JOIN `+tableProfile+` p ON p.id = b.profile_id
		WHERE b.profile_id = ? AND b.deleted = false AND p.deleted = false
		ORDER BY b.as_of DESC, b.updated_at DESC, b.id DESC LIMIT 1`, profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// LatestScenarioByProfile 查询指定档案最新启用且默认优先的健康寿命情景（调用方需先校验档案访问权限）。
func (r *Repository) LatestScenarioByProfile(ctx context.Context, profileID int64) (*Scenario, error) {
	s, err := scanScenario(r.queryRow(ctx, `SELECT `+scenarioColumns+` FROM `+tableScenario+` s JOIN `+tableProfile+` p ON p.id = s.profile_id
		WHERE s.profile_id = ? AND s.deleted = false AND s.enabled = true AND p.deleted = false
		ORDER BY s.is_default DESC, s.updated_at DESC, s.id DESC LIMIT 1`, profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// LatestAccessibleBudget 查询当前用户可访问档案中最新的预算（按 as_of/updated_at 倒序）。
func (r *Repository) LatestAccessibleBudget(ctx context.Context, subjectID *int64, scope AccessScope) (*Budget, error) {
	conds := []string{"b.deleted = false", "p.deleted = false"}
	args := []any{}
	if !scope.All {
		cond, scopeArgs := scopeCondition(scope, "p.owner_user_id", "p.subject_id")
		conds = append(conds, cond)
		args = append(args, scopeArgs...)
	}
	if subjectID != nil && *subjectID > 0 {
		conds = append(conds, "p.subject_id = ?")
		args = append(args, *subjectID)
	}
	q := `SELECT ` + budgetColumns + ` FROM ` + tableBudget + ` b JOIN ` + tableProfile + ` p ON p.id = b.profile_id
		WHERE ` + strings.Join(conds, " AND ") + ` ORDER BY b.as_of DESC, b.updated_at DESC, b.id DESC LIMIT 1`
	b, err := scanBudget(r.queryRow(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

// LatestAccessibleScenario 查询当前用户可访问档案中最新的启用情景；profileID 非 nil 时限定指定档案。
func (r *Repository) LatestAccessibleScenario(ctx context.Context, subjectID *int64, scope AccessScope, profileID *int64) (*Scenario, error) {
	conds := []string{"s.deleted = false", "p.deleted = false", "s.enabled = true"}
	args := []any{}
	if !scope.All {
		cond, scopeArgs := scopeCondition(scope, "p.owner_user_id", "p.subject_id")
		conds = append(conds, cond)
		args = append(args, scopeArgs...)
	}
	if subjectID != nil && *subjectID > 0 {
		conds = append(conds, "p.subject_id = ?")
		args = append(args, *subjectID)
	}
	if profileID != nil && *profileID > 0 {
		conds = append(conds, "s.profile_id = ?")
		args = append(args, *profileID)
	}
	q := `SELECT ` + scenarioColumns + ` FROM ` + tableScenario + ` s JOIN ` + tableProfile + ` p ON p.id = s.profile_id
		WHERE ` + strings.Join(conds, " AND ") + ` ORDER BY s.is_default DESC, s.updated_at DESC, s.id DESC LIMIT 1`
	s, err := scanScenario(r.queryRow(ctx, q, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}
