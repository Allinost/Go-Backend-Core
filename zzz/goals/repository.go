package goals

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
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

// ReplaceShares 在事务内锁定目标与关联账户后校验跨目标份额合计并替换份额，避免并发 TOCTOU 超配。
func (r *Repository) ReplaceShares(ctx context.Context, goalID int64, items []GoalShareItem) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var lockedGoalID int64
	if err = tx.QueryRowContext(ctx, dbutil.Rebind(`SELECT id FROM `+tableGoals+` WHERE id = ? AND deleted = false FOR UPDATE`), goalID).Scan(&lockedGoalID); err != nil {
		if err == sql.ErrNoRows {
			return newErr(ErrGoalNotFound, "理财目标不存在")
		}
		return err
	}
	type shareAccountLock struct {
		kind    string
		account string
		numeric int64
	}
	locks := make([]shareAccountLock, 0, len(items))
	seenLock := make(map[string]bool, len(items))
	for _, item := range items {
		key := item.AccountKind + "|" + item.AccountID
		if seenLock[key] {
			continue
		}
		seenLock[key] = true
		lock := shareAccountLock{kind: item.AccountKind, account: item.AccountID}
		if item.AccountKind == AccountKindAsset {
			id, perr := strconv.ParseInt(item.AccountID, 10, 64)
			if perr != nil || id <= 0 {
				return newErr(ErrAccountNotFound, "资产账户不存在")
			}
			lock.numeric = id
		}
		locks = append(locks, lock)
	}
	sort.Slice(locks, func(i, j int) bool {
		if locks[i].kind != locks[j].kind {
			return locks[i].kind < locks[j].kind
		}
		if locks[i].kind == AccountKindAsset {
			return locks[i].numeric < locks[j].numeric
		}
		return locks[i].account < locks[j].account
	})
	for _, lock := range locks {
		switch lock.kind {
		case AccountKindAsset:
			var id int64
			err = tx.QueryRowContext(ctx, dbutil.Rebind(`SELECT id FROM zzz_asset_account WHERE id = ? AND deleted = false FOR UPDATE`), lock.numeric).Scan(&id)
			if err == sql.ErrNoRows {
				return newErr(ErrAccountNotFound, "资产账户不存在")
			}
			if err != nil {
				return err
			}
		case AccountKindIA:
			var id string
			err = tx.QueryRowContext(ctx, dbutil.Rebind(`SELECT id FROM zzz_ia_accounts WHERE id = ? FOR UPDATE`), lock.account).Scan(&id)
			if err == sql.ErrNoRows {
				return newErr(ErrAccountNotFound, "投资分析账户不存在")
			}
			if err != nil {
				return err
			}
		default:
			return newErr(ErrInvalidAccountKind, "账户类型仅支持 asset 或 ia")
		}
	}
	for _, item := range items {
		var otherTotal float64
		err = tx.QueryRowContext(ctx, dbutil.Rebind(fmt.Sprintf(`SELECT COALESCE(SUM(s.share_percent), 0)
			FROM %s s JOIN %s g ON g.id = s.goal_id AND g.deleted = false
			WHERE s.account_kind = ? AND s.account_id = ? AND s.goal_id <> ?`, tableShares, tableGoals)),
			item.AccountKind, item.AccountID, goalID).Scan(&otherTotal)
		if err != nil {
			return err
		}
		if otherTotal+item.SharePercent > 100.0001 {
			// 不返回其他目标的份额合计，避免向当前调用者泄露其他目标数据。
			return newErrDetail(ErrShareExceeded,
				"账户 %s 在其他目标的已分配份额与本次 %.2f%% 合计将超过 100%%，请先调整其他目标份额",
				item.AccountID, item.SharePercent)
		}
	}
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
	SubjectID   *int64
}

func (r *Repository) GetAssetAccountForGoal(ctx context.Context, id int64) (*GoalAccountInfo, error) {
	return scanGoalAccountInfo(r.queryRow(ctx, `SELECT name, COALESCE(currency, 'CNY'), COALESCE(balance, 0), subject_id
		FROM zzz_asset_account WHERE id = ? AND deleted = false`, id), AccountKindAsset, strconv.FormatInt(id, 10))
}

func (r *Repository) GetIAAccountForGoal(ctx context.Context, id string) (*GoalAccountInfo, error) {
	return scanGoalAccountInfo(r.queryRow(ctx, `SELECT name, COALESCE(currency, 'CNY'), 0, subject_id
		FROM zzz_ia_accounts WHERE id = ?`, id), AccountKindIA, id)
}

func scanGoalAccountInfo(row *sql.Row, kind, accountID string) (*GoalAccountInfo, error) {
	info := &GoalAccountInfo{AccountKind: kind, AccountID: accountID}
	var subjectID sql.NullInt64
	if err := row.Scan(&info.Name, &info.Currency, &info.Balance, &subjectID); err != nil {
		return nil, err
	}
	if subjectID.Valid {
		v := subjectID.Int64
		info.SubjectID = &v
	}
	return info, nil
}

// ListSharesByGoals 批量读取多个目标的账户份额，按目标与账户排序。
func (r *Repository) ListSharesByGoals(ctx context.Context, goalIDs []int64) (map[int64][]GoalAccountShare, error) {
	out := make(map[int64][]GoalAccountShare, len(goalIDs))
	if len(goalIDs) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(goalIDs)), ",")
	args := make([]any, len(goalIDs))
	for i, id := range goalIDs {
		args[i] = id
	}
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE goal_id IN (%s)
		ORDER BY goal_id ASC, account_kind ASC, account_id ASC`, shareColumns, tableShares, placeholders), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s GoalAccountShare
		if err := rows.Scan(&s.ID, &s.GoalID, &s.AccountKind, &s.AccountID, &s.SharePercent,
			&s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out[s.GoalID] = append(out[s.GoalID], s)
	}
	return out, rows.Err()
}

// GetAssetAccountsByIDs 批量读取未删除资产账户的基础信息与余额。
func (r *Repository) GetAssetAccountsByIDs(ctx context.Context, ids []int64) (map[int64]*GoalAccountInfo, error) {
	out := make(map[int64]*GoalAccountInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT id, name, COALESCE(currency, 'CNY'), COALESCE(balance, 0)
		FROM zzz_asset_account WHERE deleted = false AND id IN (%s)`, placeholders), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		info := &GoalAccountInfo{AccountKind: AccountKindAsset}
		if err := rows.Scan(&id, &info.Name, &info.Currency, &info.Balance); err != nil {
			return nil, err
		}
		info.AccountID = strconv.FormatInt(id, 10)
		out[id] = info
	}
	return out, rows.Err()
}

// GetIAAccountsByIDs 批量读取投资分析账户基础信息。
func (r *Repository) GetIAAccountsByIDs(ctx context.Context, ids []string) (map[string]*GoalAccountInfo, error) {
	out := make(map[string]*GoalAccountInfo, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT id, name, COALESCE(currency, 'CNY')
		FROM zzz_ia_accounts WHERE id IN (%s)`, placeholders), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		info := &GoalAccountInfo{AccountKind: AccountKindIA}
		if err := rows.Scan(&id, &info.Name, &info.Currency); err != nil {
			return nil, err
		}
		info.AccountID = id
		out[id] = info
	}
	return out, rows.Err()
}

// IAAccountValuesByCurrencyBatch 批量返回投资分析账户各币种持仓市值 + 现金余额（原币口径）。
func (r *Repository) IAAccountValuesByCurrencyBatch(ctx context.Context, accountIDs []string) (map[string]map[string]float64, error) {
	out := make(map[string]map[string]float64, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(accountIDs)), ",")
	args := make([]any, len(accountIDs))
	for i, id := range accountIDs {
		args[i] = id
	}
	add := func(accountID, ccy string, val float64) {
		values, ok := out[accountID]
		if !ok {
			values = map[string]float64{}
			out[accountID] = values
		}
		values[strings.ToUpper(ccy)] += val
	}
	posRows, err := r.query(ctx, fmt.Sprintf(`SELECT account_id, currency, COALESCE(SUM(shares * CASE
			WHEN COALESCE(last_price, 0) > 0 THEN last_price ELSE COALESCE(avg_cost, 0) END), 0)
		FROM zzz_ia_positions WHERE account_id IN (%s) AND status = 'holding'
		GROUP BY account_id, currency`, placeholders), args...)
	if err != nil {
		return nil, err
	}
	for posRows.Next() {
		var accountID, ccy string
		var val float64
		if err := posRows.Scan(&accountID, &ccy, &val); err != nil {
			posRows.Close()
			return nil, err
		}
		add(accountID, ccy, val)
	}
	if err := posRows.Err(); err != nil {
		posRows.Close()
		return nil, err
	}
	posRows.Close()

	cashRows, err := r.query(ctx, fmt.Sprintf(`SELECT account_id, currency, COALESCE(SUM(CASE
			WHEN flow_type IN ('deposit', 'transfer_in') THEN amount ELSE -amount END), 0)
		FROM zzz_ia_cash_flows WHERE account_id IN (%s) GROUP BY account_id, currency`, placeholders), args...)
	if err != nil {
		return nil, err
	}
	defer cashRows.Close()
	for cashRows.Next() {
		var accountID, ccy string
		var val float64
		if err := cashRows.Scan(&accountID, &ccy, &val); err != nil {
			return nil, err
		}
		add(accountID, ccy, val)
	}
	return out, cashRows.Err()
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
