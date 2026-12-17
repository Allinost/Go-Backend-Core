package goals

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

const (
	tableGoals  = "zzz_goal"
	tableShares = "zzz_goal_account_share"

	goalColumns = `id, subject_id, owner_user_id, name, description, goal_type,
		target_amount, to_char(target_date, 'YYYY-MM-DD'), currency, monthly_contribution,
		conservative_return, base_return, optimistic_return, status, note,
		deleted, deleted_at, created_by, updated_by, created_at, updated_at`

	shareColumns = `id, goal_id, account_kind, account_id, share_percent, created_at, updated_at`
)

// Repository 目标模块数据访问层。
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

func scanGoal(scanner interface{ Scan(dest ...any) error }) (*Goal, error) {
	var g Goal
	var subjectID sql.NullInt64
	var deletedAt sql.NullTime
	err := scanner.Scan(&g.ID, &subjectID, &g.OwnerUserID, &g.Name, &g.Description, &g.GoalType,
		&g.TargetAmount, &g.TargetDate, &g.Currency, &g.MonthlyContribution,
		&g.ConservativeReturn, &g.BaseReturn, &g.OptimisticReturn, &g.Status, &g.Note,
		&g.Deleted, &deletedAt, &g.CreatedBy, &g.UpdatedBy, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		g.SubjectID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time
		g.DeletedAt = &v
	}
	return &g, nil
}

func (r *Repository) ListGoals(ctx context.Context, req *ListGoalsReq, scope AccessScope) ([]Goal, error) {
	conds := []string{"deleted = false"}
	args := []any{}
	if req != nil && req.SubjectID != nil && *req.SubjectID > 0 {
		conds = append(conds, "subject_id = ?")
		args = append(args, *req.SubjectID)
	}
	if req != nil && strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Status)))
	}
	if req != nil && strings.TrimSpace(req.Keyword) != "" {
		kw := "%" + strings.TrimSpace(req.Keyword) + "%"
		conds = append(conds, "(name ILIKE ? OR description ILIKE ? OR goal_type ILIKE ?)")
		args = append(args, kw, kw, kw)
	}
	if !scope.All {
		conds = append(conds, `(owner_user_id = ? OR (subject_id IS NOT NULL AND EXISTS (
			SELECT 1 FROM zzz_fin_subject s
			WHERE s.id = subject_id AND s.deleted = false
			  AND (s.owner_user_id = ? OR EXISTS (
				SELECT 1 FROM zzz_fin_subject_member m WHERE m.subject_id = s.id AND m.user_id = ?
			  ))
		)))`)
		args = append(args, scope.UserID, scope.UserID, scope.UserID)
	}
	q := fmt.Sprintf(`SELECT %s FROM %s WHERE %s ORDER BY created_at DESC, id DESC`,
		goalColumns, tableGoals, strings.Join(conds, " AND "))
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Goal, 0)
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *g)
	}
	return items, rows.Err()
}

func (r *Repository) GetGoal(ctx context.Context, id int64) (*Goal, error) {
	row := r.queryRow(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE id = ? AND deleted = false`, goalColumns, tableGoals), id)
	return scanGoal(row)
}

func (r *Repository) CreateGoal(ctx context.Context, g *Goal) (*Goal, error) {
	var id int64
	err := r.queryRow(ctx, fmt.Sprintf(`INSERT INTO %s
		(subject_id, owner_user_id, name, description, goal_type, target_amount, target_date,
		 currency, monthly_contribution, conservative_return, base_return, optimistic_return,
		 status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?::date, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`, tableGoals),
		g.SubjectID, g.OwnerUserID, g.Name, g.Description, g.GoalType, g.TargetAmount, g.TargetDate,
		g.Currency, g.MonthlyContribution, g.ConservativeReturn, g.BaseReturn, g.OptimisticReturn,
		g.Status, g.Note, g.CreatedBy, g.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetGoal(ctx, id)
}

func (r *Repository) UpdateGoal(ctx context.Context, g *Goal) error {
	res, err := r.exec(ctx, fmt.Sprintf(`UPDATE %s SET
		subject_id = ?, name = ?, description = ?, goal_type = ?, target_amount = ?, target_date = ?::date,
		currency = ?, monthly_contribution = ?, conservative_return = ?, base_return = ?, optimistic_return = ?,
		status = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`, tableGoals),
		g.SubjectID, g.Name, g.Description, g.GoalType, g.TargetAmount, g.TargetDate,
		g.Currency, g.MonthlyContribution, g.ConservativeReturn, g.BaseReturn, g.OptimisticReturn,
		g.Status, g.Note, g.UpdatedBy, g.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteGoal(ctx context.Context, id int64, actor string) error {
	res, err := r.exec(ctx, fmt.Sprintf(`UPDATE %s SET deleted = true, deleted_at = now(),
		updated_by = ?, updated_at = now() WHERE id = ? AND deleted = false`, tableGoals), actor, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) ListShares(ctx context.Context, goalID int64) ([]GoalAccountShare, error) {
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE goal_id = ?
		ORDER BY account_kind ASC, account_id ASC`, shareColumns, tableShares), goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]GoalAccountShare, 0)
	for rows.Next() {
		var s GoalAccountShare
		if err := rows.Scan(&s.ID, &s.GoalID, &s.AccountKind, &s.AccountID, &s.SharePercent,
			&s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (r *Repository) ReplaceShares(ctx context.Context, goalID int64, items []GoalShareItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, dbutil.Rebind(fmt.Sprintf(`DELETE FROM %s WHERE goal_id = ?`, tableShares)), goalID); err != nil {
		return err
	}
	for _, item := range items {
		if _, err = tx.ExecContext(ctx, dbutil.Rebind(fmt.Sprintf(`INSERT INTO %s
			(goal_id, account_kind, account_id, share_percent) VALUES (?, ?, ?, ?)`, tableShares)),
			goalID, item.AccountKind, item.AccountID, item.SharePercent); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repository) ShareTotalExcludingGoal(ctx context.Context, goalID int64, accountKind, accountID string) (float64, error) {
	var total float64
	err := r.queryRow(ctx, fmt.Sprintf(`SELECT COALESCE(SUM(s.share_percent), 0)
		FROM %s s JOIN %s g ON g.id = s.goal_id AND g.deleted = false
		WHERE s.account_kind = ? AND s.account_id = ? AND s.goal_id <> ?`, tableShares, tableGoals),
		accountKind, accountID, goalID).Scan(&total)
	return total, err
}

// SubjectAccessible 返回主体是否存在以及当前用户是否可访问（所有者或成员，或管理员）。
func (r *Repository) SubjectAccessible(ctx context.Context, subjectID, userID int64, all bool) (bool, bool, error) {
	var owner sql.NullInt64
	err := r.queryRow(ctx, `SELECT owner_user_id FROM zzz_fin_subject WHERE id = ? AND deleted = false`, subjectID).Scan(&owner)
	if err == sql.ErrNoRows {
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

// GoalAccountInfo 目标关联账户的基础信息与资产账户余额。
type GoalAccountInfo struct {
	AccountKind string
	AccountID   string
	Name        string
	Currency    string
	Balance     float64
}

func (r *Repository) GetAssetAccountForGoal(ctx context.Context, id int64) (*GoalAccountInfo, error) {
	info := &GoalAccountInfo{AccountKind: AccountKindAsset, AccountID: strconv.FormatInt(id, 10)}
	err := r.queryRow(ctx, `SELECT name, COALESCE(currency, 'CNY'), COALESCE(balance, 0)
		FROM zzz_asset_account WHERE id = ? AND deleted = false`, id).Scan(&info.Name, &info.Currency, &info.Balance)
	if err != nil {
		return nil, err
	}
	return info, nil
}

func (r *Repository) GetIAAccountForGoal(ctx context.Context, id string) (*GoalAccountInfo, error) {
	info := &GoalAccountInfo{AccountKind: AccountKindIA, AccountID: id}
	err := r.queryRow(ctx, `SELECT name, COALESCE(currency, 'CNY') FROM zzz_ia_accounts WHERE id = ?`, id).
		Scan(&info.Name, &info.Currency)
	if err != nil {
		return nil, err
	}
	return info, nil
}

// AssetFxRatesToCNY 返回资产模块各币种最新汇率：1 单位币种 = rate_to_cny CNY。
func (r *Repository) AssetFxRatesToCNY(ctx context.Context) (map[string]float64, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT ON (currency) currency, rate_to_cny
		FROM zzz_asset_fx_rate ORDER BY currency, rate_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var currency string
		var rate float64
		if err := rows.Scan(&currency, &rate); err != nil {
			return nil, err
		}
		out[strings.ToUpper(currency)] = rate
	}
	return out, rows.Err()
}

// IAFxRates 返回投资分析模块各币对最新汇率，key 为 "BASE->QUOTE"。
func (r *Repository) IAFxRates(ctx context.Context) (map[string]float64, error) {
	rows, err := r.query(ctx, `SELECT f.base_ccy, f.quote_ccy, f.rate FROM zzz_ia_fx_rates f
		JOIN (
			SELECT base_ccy, quote_ccy, MAX(CONCAT(rate_date, LPAD(id::text, 10, '0'))) AS mk
			FROM zzz_ia_fx_rates GROUP BY base_ccy, quote_ccy
		) m ON f.base_ccy = m.base_ccy AND f.quote_ccy = m.quote_ccy
			AND CONCAT(f.rate_date, LPAD(f.id::text, 10, '0')) = m.mk`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var base, quote string
		var rate float64
		if err := rows.Scan(&base, &quote, &rate); err != nil {
			return nil, err
		}
		out[strings.ToUpper(base)+"->"+strings.ToUpper(quote)] = rate
	}
	return out, rows.Err()
}

// IAAccountValuesByCurrency 返回投资分析账户各币种持仓市值 + 现金余额（原币口径）。
func (r *Repository) IAAccountValuesByCurrency(ctx context.Context, accountID string) (map[string]float64, error) {
	out := map[string]float64{}
	rows, err := r.query(ctx, `SELECT currency, COALESCE(SUM(shares * CASE
			WHEN COALESCE(last_price, 0) > 0 THEN last_price ELSE COALESCE(avg_cost, 0) END), 0)
		FROM zzz_ia_positions WHERE account_id = ? AND status = 'holding' GROUP BY currency`, accountID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var ccy string
		var val float64
		if err := rows.Scan(&ccy, &val); err != nil {
			rows.Close()
			return nil, err
		}
		out[strings.ToUpper(ccy)] += val
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	cashRows, err := r.query(ctx, `SELECT currency, COALESCE(SUM(CASE
			WHEN flow_type IN ('deposit', 'transfer_in') THEN amount ELSE -amount END), 0)
		FROM zzz_ia_cash_flows WHERE account_id = ? GROUP BY currency`, accountID)
	if err != nil {
		return nil, err
	}
	defer cashRows.Close()
	for cashRows.Next() {
		var ccy string
		var val float64
		if err := cashRows.Scan(&ccy, &val); err != nil {
			return nil, err
		}
		out[strings.ToUpper(ccy)] += val
	}
	return out, cashRows.Err()
}
