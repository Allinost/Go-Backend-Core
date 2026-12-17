package asset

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
	tableCategory   = "zzz_asset_category"
	tableAccount    = "zzz_asset_account"
	tableItem       = "zzz_asset_item"
	tableValuation  = "zzz_asset_valuation"
	tableLedger     = "zzz_asset_ledger"
	tableFxRate     = "zzz_asset_fx_rate"
	tableChartPref  = "zzz_asset_chart_pref"
	tableRetirement = "zzz_asset_retirement_plan"
	tableSnapshot   = "zzz_asset_snapshot"

	categoryColumns = `id, parent_id, kind, name, sort_order, COALESCE(color, ''), include_in_stats,
		deleted, deleted_at, created_at, updated_at`
	accountColumns = `id, name, account_type, COALESCE(institution, ''), currency, COALESCE(last4, ''),
		balance, available_balance, credit_limit, bill_day, repay_day, include_in_assets, liquidity_class,
		COALESCE(asset_class, ''), ia_account_id, subject_id, COALESCE(ownership, 'own'), COALESCE(include_in_stats, true),
		COALESCE(share_scope, 'private'), linked_account_id, COALESCE(bill_currency, 'CNY'),
		status, COALESCE(note, ''), deleted, deleted_at,
		COALESCE(created_by, ''), COALESCE(updated_by, ''), created_at, updated_at`
	itemColumns = `id, category_id, name, item_type, COALESCE(currency, 'CNY'), account_id, food_card_id,
		COALESCE(funding_type, ''), funding_id, COALESCE(vendor, ''), amount, balance, cycle,
		next_renew_at, expire_at, auto_renew, include_in_assets, liquidity_class, COALESCE(asset_class, ''), source_type, COALESCE(source_ref, ''),
		COALESCE(note, ''), deleted, deleted_at, COALESCE(created_by, ''), COALESCE(updated_by, ''), created_at, updated_at`
	ledgerColumns = `id, account_id, item_id, entry_type, category_id, amount, currency, occurred_at,
		COALESCE(source, ''), COALESCE(external_id, ''), COALESCE(note, ''), created_at`
)

type rowScanner interface {
	Scan(dest ...any) error
}

// Repository 资产管理数据访问。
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
func isNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }

// ---------- 分类 ----------

func (r *Repository) ListCategories(ctx context.Context, req *ListCategoriesReq) ([]Category, error) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "deleted = false")
	}
	if req.Kind != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, req.Kind)
	}
	if len(conditions) == 0 {
		conditions = append(conditions, "1=1")
	}
	rows, err := r.query(ctx, "SELECT "+categoryColumns+" FROM "+tableCategory+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY parent_id NULLS FIRST, sort_order, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Category
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *c)
	}
	return items, rows.Err()
}

func scanCategory(row rowScanner) (*Category, error) {
	var c Category
	var parent sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&c.ID, &parent, &c.Kind, &c.Name, &c.SortOrder, &c.Color, &c.IncludeInStats,
		&c.Deleted, &deletedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if parent.Valid {
		c.ParentID = &parent.Int64
	}
	if deletedAt.Valid {
		c.DeletedAt = &deletedAt.Time
	}
	return &c, nil
}

func (r *Repository) GetCategory(ctx context.Context, id int64) (*Category, error) {
	return scanCategory(r.queryRow(ctx, "SELECT "+categoryColumns+" FROM "+tableCategory+" WHERE id = ?", id))
}

func (r *Repository) CreateCategory(ctx context.Context, c *Category) (*Category, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableCategory+`
		(parent_id, kind, name, sort_order, color, include_in_stats) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		c.ParentID, c.Kind, c.Name, c.SortOrder, c.Color, c.IncludeInStats).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetCategory(ctx, id)
}

func (r *Repository) UpdateCategory(ctx context.Context, c *Category) error {
	res, err := r.exec(ctx, `UPDATE `+tableCategory+`
		SET parent_id = ?, name = ?, sort_order = ?, color = ?, include_in_stats = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		c.ParentID, c.Name, c.SortOrder, c.Color, c.IncludeInStats, c.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteCategory(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableCategory+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CountCategoryRefs 统计分类被条目/流水/凭证/预算/规则引用次数。
func (r *Repository) CountCategoryRefs(ctx context.Context, id int64) (int, error) {
	var count int
	err := r.queryRow(ctx, `SELECT
		(SELECT COUNT(*) FROM `+tableItem+` WHERE category_id = ? AND deleted = false) +
		(SELECT COUNT(*) FROM `+tableLedger+` WHERE category_id = ?) +
		(SELECT COUNT(*) FROM `+tableJournal+` WHERE category_id = ?) +
		(SELECT COUNT(*) FROM `+tablePosting+` WHERE category_id = ?) +
		(SELECT COUNT(*) FROM `+tableBudget+` WHERE category_id = ? AND deleted = false) +
		(SELECT COUNT(*) FROM `+tableRule+` WHERE category_id = ? AND deleted = false)`,
		id, id, id, id, id, id).Scan(&count)
	return count, err
}

// ---------- 账户 ----------

func (r *Repository) ListAccounts(ctx context.Context, req *ListAccountsReq) ([]Account, error) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "deleted = false")
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions, "(name ILIKE ? OR institution ILIKE ? OR note ILIKE ?)")
		args = append(args, like, like, like)
	}
	if req.AccountType != "" {
		conditions = append(conditions, "account_type = ?")
		args = append(args, req.AccountType)
	}
	if req.Liquidity != "" {
		conditions = append(conditions, "liquidity_class = ?")
		args = append(args, req.Liquidity)
	}
	if len(conditions) == 0 {
		conditions = append(conditions, "1=1")
	}
	rows, err := r.query(ctx, "SELECT "+accountColumns+" FROM "+tableAccount+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *a)
	}
	return items, rows.Err()
}

func scanAccount(row rowScanner) (*Account, error) {
	var a Account
	var available, limit sql.NullFloat64
	var billDay, repayDay sql.NullInt64
	var iaID sql.NullString
	var subjectID, linkedID sql.NullInt64
	var deletedAt sql.NullTime
	if err := row.Scan(&a.ID, &a.Name, &a.AccountType, &a.Institution, &a.Currency, &a.Last4,
		&a.Balance, &available, &limit, &billDay, &repayDay, &a.IncludeInAssets, &a.LiquidityClass, &a.AssetClass,
		&iaID, &subjectID, &a.Ownership, &a.IncludeInStats, &a.ShareScope, &linkedID, &a.BillCurrency,
		&a.Status, &a.Note, &a.Deleted, &deletedAt, &a.CreatedBy, &a.UpdatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	if available.Valid {
		a.AvailableBalance = &available.Float64
	}
	if limit.Valid {
		a.CreditLimit = &limit.Float64
	}
	if billDay.Valid {
		v := int(billDay.Int64)
		a.BillDay = &v
	}
	if repayDay.Valid {
		v := int(repayDay.Int64)
		a.RepayDay = &v
	}
	if iaID.Valid {
		a.IAAccountID = &iaID.String
	}
	if subjectID.Valid {
		a.SubjectID = &subjectID.Int64
	}
	if linkedID.Valid {
		a.LinkedAccountID = &linkedID.Int64
	}
	if deletedAt.Valid {
		a.DeletedAt = &deletedAt.Time
	}
	return &a, nil
}

func (r *Repository) GetAccount(ctx context.Context, id int64) (*Account, error) {
	return scanAccount(r.queryRow(ctx, "SELECT "+accountColumns+" FROM "+tableAccount+" WHERE id = ?", id))
}

func (r *Repository) CreateAccount(ctx context.Context, a *Account) (*Account, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableAccount+`
		(name, account_type, institution, currency, last4, balance, available_balance, credit_limit, bill_day, repay_day,
		 include_in_assets, liquidity_class, asset_class, ia_account_id, subject_id, ownership, include_in_stats, share_scope,
		 linked_account_id, bill_currency, status, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		a.Name, a.AccountType, a.Institution, a.Currency, a.Last4, a.Balance, a.AvailableBalance, a.CreditLimit,
		a.BillDay, a.RepayDay, a.IncludeInAssets, a.LiquidityClass, a.AssetClass, a.IAAccountID, a.SubjectID, a.Ownership,
		a.IncludeInStats, a.ShareScope, a.LinkedAccountID, a.BillCurrency, a.Status, a.Note, a.CreatedBy, a.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetAccount(ctx, id)
}

func (r *Repository) UpdateAccount(ctx context.Context, a *Account) error {
	res, err := r.exec(ctx, `UPDATE `+tableAccount+`
		SET name = ?, account_type = ?, institution = ?, currency = ?, last4 = ?, balance = ?, available_balance = ?,
		    credit_limit = ?, bill_day = ?, repay_day = ?, include_in_assets = ?, liquidity_class = ?, asset_class = ?, ia_account_id = ?,
		    subject_id = ?, ownership = ?, include_in_stats = ?, share_scope = ?, linked_account_id = ?,
		    bill_currency = ?, status = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		a.Name, a.AccountType, a.Institution, a.Currency, a.Last4, a.Balance, a.AvailableBalance, a.CreditLimit,
		a.BillDay, a.RepayDay, a.IncludeInAssets, a.LiquidityClass, a.AssetClass, a.IAAccountID, a.SubjectID, a.Ownership,
		a.IncludeInStats, a.ShareScope, a.LinkedAccountID, a.BillCurrency, a.Status, a.Note, a.UpdatedBy, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CountPostingsByAccount 返回账户分录数。
func (r *Repository) CountPostingsByAccount(ctx context.Context, id int64) (int, error) {
	var count int
	err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tablePosting+" WHERE account_id = ?", id).Scan(&count)
	return count, err
}

// CountLinkedAccounts 返回引用该账户为资金链主账户的数量。
func (r *Repository) CountLinkedAccounts(ctx context.Context, id int64) (int, error) {
	var count int
	err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableAccount+" WHERE linked_account_id = ? AND deleted = false", id).Scan(&count)
	return count, err
}

func (r *Repository) DeleteAccount(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableAccount+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 条目 ----------

func (r *Repository) ListItems(ctx context.Context, req *ListItemsReq) ([]Item, error) {
	conditions := []string{}
	args := []any{}
	if !req.IncludeDeleted {
		conditions = append(conditions, "deleted = false")
	}
	if req.CategoryID > 0 {
		conditions = append(conditions, "category_id = ?")
		args = append(args, req.CategoryID)
	}
	if req.ItemType != "" {
		conditions = append(conditions, "item_type = ?")
		args = append(args, req.ItemType)
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		like := "%" + kw + "%"
		conditions = append(conditions, "(name ILIKE ? OR vendor ILIKE ? OR note ILIKE ?)")
		args = append(args, like, like, like)
	}
	if len(conditions) == 0 {
		conditions = append(conditions, "1=1")
	}
	rows, err := r.query(ctx, "SELECT "+itemColumns+" FROM "+tableItem+" WHERE "+
		strings.Join(conditions, " AND ")+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *it)
	}
	return items, rows.Err()
}

func scanItem(row rowScanner) (*Item, error) {
	var it Item
	var categoryID, accountID, foodCardID, fundingID sql.NullInt64
	var nextRenew, expire, deletedAt sql.NullTime
	if err := row.Scan(&it.ID, &categoryID, &it.Name, &it.ItemType, &it.Currency, &accountID, &foodCardID,
		&it.FundingType, &fundingID, &it.Vendor, &it.Amount, &it.Balance,
		&it.Cycle, &nextRenew, &expire, &it.AutoRenew, &it.IncludeInAssets, &it.LiquidityClass, &it.AssetClass, &it.SourceType,
		&it.SourceRef, &it.Note, &it.Deleted, &deletedAt, &it.CreatedBy, &it.UpdatedBy, &it.CreatedAt, &it.UpdatedAt); err != nil {
		return nil, err
	}
	if categoryID.Valid {
		it.CategoryID = &categoryID.Int64
	}
	if accountID.Valid {
		it.AccountID = &accountID.Int64
	}
	if foodCardID.Valid {
		it.FoodCardID = &foodCardID.Int64
	}
	if fundingID.Valid {
		it.FundingID = &fundingID.Int64
	}
	if nextRenew.Valid {
		it.NextRenewAt = &nextRenew.Time
	}
	if expire.Valid {
		it.ExpireAt = &expire.Time
	}
	if deletedAt.Valid {
		it.DeletedAt = &deletedAt.Time
	}
	return &it, nil
}

func (r *Repository) GetItem(ctx context.Context, id int64) (*Item, error) {
	return scanItem(r.queryRow(ctx, "SELECT "+itemColumns+" FROM "+tableItem+" WHERE id = ?", id))
}

// GetFoodCardSnapshot 查询美食储值卡快照，用于资产条目关联。
func (r *Repository) GetFoodCardSnapshot(ctx context.Context, id int64) (*FoodCardSnapshot, error) {
	var s FoodCardSnapshot
	err := r.queryRow(ctx, `SELECT s.id, s.card_name, COALESCE(m.name, ''), s.balance, s.principal, s.bonus, s.currency
		FROM zzz_food_stored_value s
		LEFT JOIN zzz_food_merchant m ON m.id = s.merchant_id
		WHERE s.id = ? AND s.deleted = false`, id).Scan(&s.ID, &s.CardName, &s.MerchantName, &s.Balance, &s.Principal, &s.Bonus, &s.Currency)
	if err != nil {
		return nil, err
	}
	if s.Currency == "" {
		s.Currency = "CNY"
	}
	return &s, nil
}

func (r *Repository) CreateItem(ctx context.Context, it *Item) (*Item, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableItem+`
		(category_id, name, item_type, currency, account_id, food_card_id, funding_type, funding_id,
		 vendor, amount, balance, cycle, next_renew_at, expire_at, auto_renew, include_in_assets,
		 liquidity_class, asset_class, source_type, source_ref, note, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		it.CategoryID, it.Name, it.ItemType, it.Currency, it.AccountID, it.FoodCardID, it.FundingType, it.FundingID,
		it.Vendor, it.Amount, it.Balance, it.Cycle, it.NextRenewAt, it.ExpireAt, it.AutoRenew, it.IncludeInAssets,
		it.LiquidityClass, it.AssetClass, it.SourceType, it.SourceRef, it.Note, it.CreatedBy, it.UpdatedBy).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetItem(ctx, id)
}

func (r *Repository) UpdateItem(ctx context.Context, it *Item) error {
	res, err := r.exec(ctx, `UPDATE `+tableItem+`
		SET category_id = ?, name = ?, item_type = ?, currency = ?, account_id = ?, food_card_id = ?,
		    funding_type = ?, funding_id = ?, vendor = ?, amount = ?, balance = ?, cycle = ?,
		    next_renew_at = ?, expire_at = ?, auto_renew = ?, include_in_assets = ?, liquidity_class = ?, asset_class = ?,
		    source_type = ?, source_ref = ?, note = ?, updated_by = ?, updated_at = now()
		WHERE id = ? AND deleted = false`,
		it.CategoryID, it.Name, it.ItemType, it.Currency, it.AccountID, it.FoodCardID,
		it.FundingType, it.FundingID, it.Vendor, it.Amount, it.Balance, it.Cycle,
		it.NextRenewAt, it.ExpireAt, it.AutoRenew, it.IncludeInAssets, it.LiquidityClass, it.AssetClass, it.SourceType,
		it.SourceRef, it.Note, it.UpdatedBy, it.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteItem(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `UPDATE `+tableItem+` SET deleted = true, deleted_at = now(), updated_at = now() WHERE id = ? AND deleted = false`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 估值 ----------

func (r *Repository) ListValuations(ctx context.Context, req *ListValuationsReq) ([]Valuation, error) {
	conditions := []string{"1=1"}
	args := []any{}
	if req.AccountID > 0 {
		conditions = append(conditions, "account_id = ?")
		args = append(args, req.AccountID)
	}
	if req.ItemID > 0 {
		conditions = append(conditions, "item_id = ?")
		args = append(args, req.ItemID)
	}
	if req.From != "" {
		conditions = append(conditions, "valuation_date >= ?::date")
		args = append(args, req.From)
	}
	if req.To != "" {
		conditions = append(conditions, "valuation_date <= ?::date")
		args = append(args, req.To)
	}
	rows, err := r.query(ctx, `SELECT id, account_id, item_id, value, currency, valuation_date, source, COALESCE(note, ''), created_at
		FROM `+tableValuation+` WHERE `+strings.Join(conditions, " AND ")+` ORDER BY valuation_date DESC, id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Valuation
	for rows.Next() {
		var v Valuation
		var accountID, itemID sql.NullInt64
		if err := rows.Scan(&v.ID, &accountID, &itemID, &v.Value, &v.Currency, &v.ValuationDate, &v.Source, &v.Note, &v.CreatedAt); err != nil {
			return nil, err
		}
		if accountID.Valid {
			v.AccountID = &accountID.Int64
		}
		if itemID.Valid {
			v.ItemID = &itemID.Int64
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (r *Repository) CreateValuation(ctx context.Context, v *Valuation) (*Valuation, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableValuation+`
		(account_id, item_id, value, currency, valuation_date, source, note)
		VALUES (?, ?, ?, ?, ?::date, ?, ?) RETURNING id`,
		v.AccountID, v.ItemID, v.Value, v.Currency, v.ValuationDate.Format("2006-01-02"), v.Source, v.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	v.ID = id
	return v, nil
}

// ---------- 流水 ----------

func (r *Repository) ListLedger(ctx context.Context, req *ListLedgerReq) ([]Ledger, bool, int, error) {
	req.Normalize()
	where, args := ledgerWhere(req)
	var total int
	if err := r.queryRow(ctx, "SELECT COUNT(*) FROM "+tableLedger+" WHERE "+where, args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	rows, err := r.query(ctx, "SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE "+where+
		" ORDER BY occurred_at DESC, id DESC LIMIT ? OFFSET ?", append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	var items []Ledger
	for rows.Next() {
		l, err := scanLedger(rows)
		if err != nil {
			return nil, false, 0, err
		}
		items = append(items, *l)
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, rows.Err()
}

func (r *Repository) ExportLedger(ctx context.Context, req *ListLedgerReq) ([]Ledger, error) {
	where, args := ledgerWhere(req)
	rows, err := r.query(ctx, "SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE "+where+
		" ORDER BY occurred_at DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Ledger
	for rows.Next() {
		l, err := scanLedger(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *l)
	}
	return items, rows.Err()
}

func ledgerWhere(req *ListLedgerReq) (string, []any) {
	conditions := []string{"1=1"}
	args := []any{}
	if req.From != "" {
		conditions = append(conditions, "occurred_at >= ?::date")
		args = append(args, req.From)
	}
	if req.To != "" {
		conditions = append(conditions, "occurred_at < (?::date + interval '1 day')")
		args = append(args, req.To)
	}
	if req.CategoryID > 0 {
		conditions = append(conditions, "category_id = ?")
		args = append(args, req.CategoryID)
	}
	if req.AccountID > 0 {
		conditions = append(conditions, "account_id = ?")
		args = append(args, req.AccountID)
	}
	if req.EntryType != "" {
		conditions = append(conditions, "entry_type = ?")
		args = append(args, req.EntryType)
	}
	if req.Source != "" {
		conditions = append(conditions, "source = ?")
		args = append(args, req.Source)
	}
	if kw := strings.TrimSpace(req.Keyword); kw != "" {
		conditions = append(conditions, "note ILIKE ?")
		args = append(args, "%"+kw+"%")
	}
	return strings.Join(conditions, " AND "), args
}

func scanLedger(row rowScanner) (*Ledger, error) {
	var l Ledger
	var accountID, itemID, categoryID sql.NullInt64
	if err := row.Scan(&l.ID, &accountID, &itemID, &l.EntryType, &categoryID, &l.Amount, &l.Currency,
		&l.OccurredAt, &l.Source, &l.ExternalID, &l.Note, &l.CreatedAt); err != nil {
		return nil, err
	}
	if accountID.Valid {
		l.AccountID = &accountID.Int64
	}
	if itemID.Valid {
		l.ItemID = &itemID.Int64
	}
	if categoryID.Valid {
		l.CategoryID = &categoryID.Int64
	}
	return &l, nil
}

func (r *Repository) GetLedger(ctx context.Context, id int64) (*Ledger, error) {
	return scanLedger(r.queryRow(ctx, "SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE id = ?", id))
}

func (r *Repository) GetLedgerBySourceExternal(ctx context.Context, source, externalID string) (*Ledger, error) {
	return scanLedger(r.queryRow(ctx, "SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE source = ? AND external_id = ? ORDER BY id LIMIT 1", source, externalID))
}

// ledgerBalanceDelta 旧流水对账户余额的净额影响。
func ledgerBalanceDelta(entryType string, amount float64) float64 {
	switch entryType {
	case EntryIncome, EntryInterest, EntryRevalue:
		return round4(amount)
	case EntryExpense, EntryFee, EntryTransfer:
		return -round4(amount)
	default:
		return 0
	}
}

func adjustAccountBalanceTx(ctx context.Context, tx *sql.Tx, accountID int64, delta float64) error {
	if delta == 0 {
		return nil
	}
	res, err := tx.ExecContext(ctx, dbutil.Rebind(
		`UPDATE `+tableAccount+` SET balance = balance + ?::numeric, updated_at = now() WHERE id = ?`), delta, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) CreateLedger(ctx context.Context, l *Ledger) (*Ledger, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if strings.TrimSpace(l.ExternalID) != "" && strings.TrimSpace(l.Source) != "" {
		existing, gerr := scanLedger(tx.QueryRowContext(ctx, dbutil.Rebind(
			"SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE source = ? AND external_id = ? ORDER BY id LIMIT 1"),
			l.Source, l.ExternalID))
		if gerr == nil {
			_ = tx.Rollback()
			return existing, nil
		}
		if gerr != sql.ErrNoRows {
			return nil, gerr
		}
	}
	var id int64
	err = tx.QueryRowContext(ctx, dbutil.Rebind(`INSERT INTO `+tableLedger+`
		(account_id, item_id, entry_type, category_id, amount, currency, occurred_at, source, external_id, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
		l.AccountID, l.ItemID, l.EntryType, l.CategoryID, l.Amount, l.Currency, l.OccurredAt, l.Source, l.ExternalID, l.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	if l.AccountID != nil {
		if err = adjustAccountBalanceTx(ctx, tx, *l.AccountID, ledgerBalanceDelta(l.EntryType, l.Amount)); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetLedger(ctx, id)
}

func (r *Repository) UpdateLedger(ctx context.Context, l *Ledger) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	old, err := scanLedger(tx.QueryRowContext(ctx, dbutil.Rebind(
		"SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE id = ? FOR UPDATE"), l.ID))
	if err != nil {
		return err
	}
	if old.AccountID != nil {
		if err = adjustAccountBalanceTx(ctx, tx, *old.AccountID, -ledgerBalanceDelta(old.EntryType, old.Amount)); err != nil {
			return err
		}
	}
	if l.AccountID != nil {
		if err = adjustAccountBalanceTx(ctx, tx, *l.AccountID, ledgerBalanceDelta(l.EntryType, l.Amount)); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`UPDATE `+tableLedger+`
		SET account_id = ?, item_id = ?, entry_type = ?, category_id = ?, amount = ?, currency = ?,
		    occurred_at = ?, source = ?, external_id = ?, note = ? WHERE id = ?`),
		l.AccountID, l.ItemID, l.EntryType, l.CategoryID, l.Amount, l.Currency,
		l.OccurredAt, l.Source, l.ExternalID, l.Note, l.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (r *Repository) DeleteLedger(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	old, err := scanLedger(tx.QueryRowContext(ctx, dbutil.Rebind(
		"SELECT "+ledgerColumns+" FROM "+tableLedger+" WHERE id = ? FOR UPDATE"), id))
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, dbutil.Rebind(`DELETE FROM `+tableLedger+` WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if old.AccountID != nil {
		if err = adjustAccountBalanceTx(ctx, tx, *old.AccountID, -ledgerBalanceDelta(old.EntryType, old.Amount)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// BillRow 账单聚合行。
type BillRow struct {
	EntryType    string
	CategoryID   int64
	CategoryName string
	Source       string
	Amount       float64
}

func (r *Repository) BillRows(ctx context.Context, from, to time.Time) ([]BillRow, error) {
	rows, err := r.query(ctx, `SELECT l.entry_type, COALESCE(c.id, 0), COALESCE(c.name, '未分类'), COALESCE(l.source, ''),
		SUM(l.amount)
		FROM `+tableLedger+` l
		LEFT JOIN `+tableCategory+` c ON c.id = l.category_id
		WHERE l.occurred_at >= ? AND l.occurred_at < ? AND l.entry_type IN ('income', 'expense')
		GROUP BY l.entry_type, c.id, c.name, l.source
		ORDER BY l.entry_type, SUM(l.amount) DESC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []BillRow
	for rows.Next() {
		var row BillRow
		if err := rows.Scan(&row.EntryType, &row.CategoryID, &row.CategoryName, &row.Source, &row.Amount); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// ---------- 汇率 ----------

func (r *Repository) LatestFxRates(ctx context.Context) (map[string]float64, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT ON (currency) currency, rate_to_cny
		FROM `+tableFxRate+` ORDER BY currency, rate_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]float64{}
	for rows.Next() {
		var currency string
		var rate float64
		if err := rows.Scan(&currency, &rate); err != nil {
			return nil, err
		}
		result[currency] = rate
	}
	return result, rows.Err()
}

// LatestFxRateRecords 返回每个币种最新汇率记录。
func (r *Repository) LatestFxRateRecords(ctx context.Context) ([]FxRate, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT ON (currency) id, currency, rate_to_cny, rate_date,
		COALESCE(note, ''), created_at FROM `+tableFxRate+`
		ORDER BY currency, rate_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []FxRate
	for rows.Next() {
		var item FxRate
		if err := rows.Scan(&item.ID, &item.Currency, &item.RateToCNY, &item.RateDate, &item.Note, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// AccountCurrencies 返回账户表中实际使用的非 CNY 币种。
func (r *Repository) AccountCurrencies(ctx context.Context) ([]string, error) {
	rows, err := r.query(ctx, `SELECT DISTINCT UPPER(currency) FROM `+tableAccount+`
		WHERE deleted = false AND currency <> '' AND UPPER(currency) <> 'CNY' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cur string
		if err := rows.Scan(&cur); err != nil {
			return nil, err
		}
		out = append(out, cur)
	}
	return out, rows.Err()
}

func (r *Repository) UpsertFxRate(ctx context.Context, req *UpsertFxRateReq) error {
	date := req.RateDate
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	currency := strings.ToUpper(req.Currency)
	// 手动汇率优先：已有 manual 记录时自动同步不得覆盖；手动写入允许覆盖任何来源。
	result, err := r.exec(ctx, `INSERT INTO `+tableFxRate+` (currency, rate_to_cny, rate_date, note)
		VALUES (?, ?, ?::date, ?)
		ON CONFLICT (currency, rate_date) DO UPDATE SET rate_to_cny = EXCLUDED.rate_to_cny, note = EXCLUDED.note
		WHERE `+tableFxRate+`.note NOT LIKE 'manual%' OR EXCLUDED.note LIKE 'manual%'`,
		currency, req.RateToCNY, date, req.Note)
	if err != nil {
		return err
	}
	// 同步到 IA 汇率表，保证投资分析「汇率与趋势」与资产汇率使用同一份数据。
	affected, _ := result.RowsAffected()
	if affected > 0 && currency != "" && currency != "CNY" {
		source := "manual"
		if strings.HasPrefix(req.Note, "auto:") || req.Note == "auto" {
			source = "er-api"
		}
		if _, ierr := r.exec(ctx, `INSERT INTO zzz_ia_fx_rates (base_ccy, quote_ccy, rate, rate_date, source)
			VALUES ('CNY', ?, ?, ?::date, ?)
			ON CONFLICT (base_ccy, quote_ccy, rate_date) DO UPDATE SET rate = EXCLUDED.rate, source = EXCLUDED.source
			WHERE zzz_ia_fx_rates.source NOT LIKE 'manual%' OR EXCLUDED.source LIKE 'manual%'`,
			currency, req.RateToCNY, date, source); ierr != nil {
			return ierr
		}
	}
	return nil
}

// ---------- 图表偏好 ----------

func (r *Repository) ListChartPrefs(ctx context.Context, userID int64) ([]ChartPreference, error) {
	rows, err := r.query(ctx, `SELECT id, user_id, chart_key, config, updated_at
		FROM `+tableChartPref+` WHERE user_id = ? ORDER BY chart_key`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ChartPreference
	for rows.Next() {
		var p ChartPreference
		var raw []byte
		if err := rows.Scan(&p.ID, &p.UserID, &p.ChartKey, &raw, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &p.Config)
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *Repository) UpsertChartPref(ctx context.Context, userID int64, chartKey string, cfg map[string]any) error {
	raw, _ := json.Marshal(cfg)
	_, err := r.exec(ctx, `INSERT INTO `+tableChartPref+` (user_id, chart_key, config)
		VALUES (?, ?, ?::jsonb)
		ON CONFLICT (user_id, chart_key) DO UPDATE SET config = EXCLUDED.config, updated_at = now()`,
		userID, chartKey, string(raw))
	return err
}

func (r *Repository) DeleteChartPref(ctx context.Context, userID int64, chartKey string) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableChartPref+` WHERE user_id = ? AND chart_key = ?`, userID, chartKey)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 退休方案 ----------

func (r *Repository) ListRetirementPlans(ctx context.Context) ([]RetirementPlan, error) {
	rows, err := r.query(ctx, `SELECT id, name, current_age, retire_age, net_worth, monthly_expense, monthly_saving,
		expected_return, inflation, pension, scenario, COALESCE(note, ''), created_at, updated_at
		FROM `+tableRetirement+` ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []RetirementPlan
	for rows.Next() {
		p, err := scanRetirement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func scanRetirement(row rowScanner) (*RetirementPlan, error) {
	var p RetirementPlan
	if err := row.Scan(&p.ID, &p.Name, &p.CurrentAge, &p.RetireAge, &p.NetWorth, &p.MonthlyExpense,
		&p.MonthlySaving, &p.ExpectedReturn, &p.Inflation, &p.Pension, &p.Scenario, &p.Note,
		&p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repository) GetRetirementPlan(ctx context.Context, id int64) (*RetirementPlan, error) {
	return scanRetirement(r.queryRow(ctx, `SELECT id, name, current_age, retire_age, net_worth, monthly_expense,
		monthly_saving, expected_return, inflation, pension, scenario, COALESCE(note, ''), created_at, updated_at
		FROM `+tableRetirement+` WHERE id = ?`, id))
}

func (r *Repository) CreateRetirementPlan(ctx context.Context, p *RetirementPlan) (*RetirementPlan, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableRetirement+`
		(name, current_age, retire_age, net_worth, monthly_expense, monthly_saving, expected_return, inflation, pension, scenario, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		p.Name, p.CurrentAge, p.RetireAge, p.NetWorth, p.MonthlyExpense, p.MonthlySaving,
		p.ExpectedReturn, p.Inflation, p.Pension, p.Scenario, p.Note).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetRetirementPlan(ctx, id)
}

func (r *Repository) UpdateRetirementPlan(ctx context.Context, p *RetirementPlan) error {
	res, err := r.exec(ctx, `UPDATE `+tableRetirement+`
		SET name = ?, current_age = ?, retire_age = ?, net_worth = ?, monthly_expense = ?, monthly_saving = ?,
		    expected_return = ?, inflation = ?, pension = ?, scenario = ?, note = ?, updated_at = now()
		WHERE id = ?`,
		p.Name, p.CurrentAge, p.RetireAge, p.NetWorth, p.MonthlyExpense, p.MonthlySaving,
		p.ExpectedReturn, p.Inflation, p.Pension, p.Scenario, p.Note, p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteRetirementPlan(ctx context.Context, id int64) error {
	res, err := r.exec(ctx, `DELETE FROM `+tableRetirement+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- 快照 / 趋势 ----------

func (r *Repository) UpsertSnapshot(ctx context.Context, s *AssetSnapshot) (*AssetSnapshot, error) {
	var id int64
	err := r.queryRow(ctx, `INSERT INTO `+tableSnapshot+`
		(snap_date, total_assets, total_liabilities, net_worth, by_liquidity, by_account_type, by_currency)
		VALUES (?::date, ?, ?, ?, ?::jsonb, ?::jsonb, ?::jsonb)
		ON CONFLICT (snap_date) DO UPDATE SET
			total_assets = EXCLUDED.total_assets,
			total_liabilities = EXCLUDED.total_liabilities,
			net_worth = EXCLUDED.net_worth,
			by_liquidity = EXCLUDED.by_liquidity,
			by_account_type = EXCLUDED.by_account_type,
			by_currency = EXCLUDED.by_currency,
			updated_at = now()
		RETURNING id`,
		s.SnapDate.Format("2006-01-02"), s.TotalAssets, s.TotalLiabilities, s.NetWorth,
		string(s.ByLiquidity), string(s.ByAccountType), string(s.ByCurrency)).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetSnapshot(ctx, id)
}

func (r *Repository) GetSnapshot(ctx context.Context, id int64) (*AssetSnapshot, error) {
	var s AssetSnapshot
	var liq, acc, cur []byte
	err := r.queryRow(ctx, `SELECT id, snap_date, total_assets, total_liabilities, net_worth,
		by_liquidity, by_account_type, by_currency, created_at, updated_at
		FROM `+tableSnapshot+` WHERE id = ?`, id).
		Scan(&s.ID, &s.SnapDate, &s.TotalAssets, &s.TotalLiabilities, &s.NetWorth, &liq, &acc, &cur, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	s.ByLiquidity, s.ByAccountType, s.ByCurrency = liq, acc, cur
	return &s, nil
}

func (r *Repository) ListSnapshots(ctx context.Context, from, to time.Time) ([]AssetSnapshot, error) {
	rows, err := r.query(ctx, `SELECT id, snap_date, total_assets, total_liabilities, net_worth,
		by_liquidity, by_account_type, by_currency, created_at, updated_at
		FROM `+tableSnapshot+` WHERE snap_date >= ?::date AND snap_date <= ?::date ORDER BY snap_date`,
		from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []AssetSnapshot
	for rows.Next() {
		var s AssetSnapshot
		var liq, acc, cur []byte
		if err := rows.Scan(&s.ID, &s.SnapDate, &s.TotalAssets, &s.TotalLiabilities, &s.NetWorth, &liq, &acc, &cur, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.ByLiquidity, s.ByAccountType, s.ByCurrency = liq, acc, cur
		items = append(items, s)
	}
	return items, rows.Err()
}

// MonthBillRow 月度收支聚合。
type MonthBillRow struct {
	Period    string
	EntryType string
	Amount    float64
}

func (r *Repository) MonthlyBillTotals(ctx context.Context, from, to time.Time) ([]MonthBillRow, error) {
	rows, err := r.query(ctx, `SELECT to_char(occurred_at, 'YYYY-MM'), entry_type, SUM(amount)
		FROM `+tableLedger+`
		WHERE occurred_at >= ? AND occurred_at < ? AND entry_type IN ('income', 'expense')
		GROUP BY 1, 2 ORDER BY 1`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []MonthBillRow
	for rows.Next() {
		var row MonthBillRow
		if err := rows.Scan(&row.Period, &row.EntryType, &row.Amount); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// Ping 检查数据库。
func (r *Repository) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return r.db.PingContext(ctx)
}
