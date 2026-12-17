package wealth

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Allinost/go-backend-core/internal/pkg/dbutil"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return r.db.QueryContext(ctx, dbutil.Rebind(q), args...)
}

func (r *Repository) ListAssetAccounts(ctx context.Context, subjectID *int64) ([]AssetAccountRow, error) {
	q := `SELECT id, name, account_type, COALESCE(currency, 'CNY'), COALESCE(liquidity_class, 'liquid'),
		COALESCE(ia_account_id, ''), COALESCE(balance, 0), COALESCE(include_in_assets, true)
		FROM zzz_asset_account WHERE deleted = false`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND subject_id = ?`
		args = append(args, *subjectID)
	}
	q += ` ORDER BY id ASC`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AssetAccountRow, 0)
	for rows.Next() {
		var a AssetAccountRow
		if err := rows.Scan(&a.ID, &a.Name, &a.AccountType, &a.Currency, &a.LiquidityClass,
			&a.IAAccountID, &a.Balance, &a.IncludeInAssets); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) ListStandaloneAssetItems(ctx context.Context) ([]AssetItemRow, error) {
	rows, err := r.query(ctx, `SELECT id, name, item_type, COALESCE(currency, 'CNY'),
		COALESCE(liquidity_class, 'liquid'), COALESCE(amount, 0), COALESCE(balance, 0),
		COALESCE(include_in_assets, true), account_id
		FROM zzz_asset_item WHERE deleted = false AND account_id IS NULL ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AssetItemRow, 0)
	for rows.Next() {
		var it AssetItemRow
		var accountID sql.NullInt64
		if err := rows.Scan(&it.ID, &it.Name, &it.ItemType, &it.Currency, &it.LiquidityClass,
			&it.Amount, &it.Balance, &it.IncludeInAssets, &accountID); err != nil {
			return nil, err
		}
		if accountID.Valid {
			v := accountID.Int64
			it.AccountID = &v
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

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

func (r *Repository) ListIAAccounts(ctx context.Context, subjectID *int64) ([]IAAccountRow, error) {
	q := `SELECT id, name, COALESCE(type, ''), COALESCE(currency, 'CNY'), COALESCE(status, 'active')
		FROM zzz_ia_accounts WHERE 1=1`
	args := []any{}
	if subjectID != nil && *subjectID > 0 {
		q += ` AND subject_id = ?`
		args = append(args, *subjectID)
	}
	q += ` ORDER BY id ASC`
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]IAAccountRow, 0)
	for rows.Next() {
		var a IAAccountRow
		if err := rows.Scan(&a.ID, &a.Name, &a.Type, &a.Currency, &a.Status); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) IAPositionAggs(ctx context.Context) ([]IAPositionAgg, error) {
	rows, err := r.query(ctx, `SELECT account_id, COALESCE(currency, 'CNY'),
		COALESCE(SUM(shares * CASE WHEN COALESCE(last_price, 0) > 0 THEN last_price ELSE COALESCE(avg_cost, 0) END), 0),
		COALESCE(SUM(cost_amount), 0), COUNT(*)
		FROM zzz_ia_positions WHERE status = 'holding'
		GROUP BY account_id, COALESCE(currency, 'CNY') ORDER BY account_id, COALESCE(currency, 'CNY')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]IAPositionAgg, 0)
	for rows.Next() {
		var a IAPositionAgg
		if err := rows.Scan(&a.AccountID, &a.Currency, &a.Value, &a.Cost, &a.Count); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (r *Repository) IACashAggs(ctx context.Context) ([]IACashAgg, error) {
	rows, err := r.query(ctx, `SELECT account_id, COALESCE(currency, 'CNY'),
		COALESCE(SUM(CASE WHEN flow_type IN ('deposit', 'transfer_in') THEN amount ELSE -amount END), 0)
		FROM zzz_ia_cash_flows GROUP BY account_id, COALESCE(currency, 'CNY')
		ORDER BY account_id, COALESCE(currency, 'CNY')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]IACashAgg, 0)
	for rows.Next() {
		var a IACashAgg
		if err := rows.Scan(&a.AccountID, &a.Currency, &a.Balance); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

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
