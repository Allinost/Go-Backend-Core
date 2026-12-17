package ia

import (
	"context"
	"database/sql"
	"fmt"
)

// LatestFullSnapshotBefore 读取指定日期（含）前最近一份完整快照（含 ByCurrency/ByType/Cash）。
func (r *Repository) LatestFullSnapshotBefore(ctx context.Context, accountID, date string) (*PortfolioSnapshot, error) {
	cond := scopeCond(accountID)
	args := []any{}
	if accountID != "" {
		args = append(args, accountID)
	}
	args = append(args, date)
	q := fmt.Sprintf(`SELECT snap_date, COALESCE(account_id, ''), COALESCE(total_cost,0), COALESCE(total_value,0),
		COALESCE(total_pnl,0), COALESCE(cash_amount,0), COALESCE(by_type::text, ''), COALESCE(by_currency::text, '')
		FROM %s WHERE %s AND snap_date <= ? ORDER BY snap_date DESC, id DESC LIMIT 1`, tableSnaps, cond)
	var s PortfolioSnapshot
	err := r.queryRow(ctx, q, args...).Scan(
		&s.SnapDate, &s.AccountID, &s.TotalCost, &s.TotalValue, &s.TotalPnL, &s.CashAmount, &s.ByType, &s.ByCurrency)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// FxRatesAsOf 返回指定日期（含）前每个币种对的最新汇率，key 形如 "USD->CNY"。
func (r *Repository) FxRatesAsOf(ctx context.Context, date string) (map[string]float64, error) {
	q := fmt.Sprintf(`SELECT f.base_ccy, f.quote_ccy, f.rate FROM %s f
		JOIN (SELECT base_ccy, quote_ccy, MAX(CONCAT(rate_date, LPAD(id::text, 10, '0'))) AS mk
			FROM %s WHERE rate_date <= ? GROUP BY base_ccy, quote_ccy) m
		ON f.base_ccy = m.base_ccy AND f.quote_ccy = m.quote_ccy
			AND CONCAT(f.rate_date, LPAD(f.id::text, 10, '0')) = m.mk`, tableFx, tableFx)
	rows, err := r.query(ctx, q, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]float64)
	for rows.Next() {
		var base, quote string
		var rate float64
		if err := rows.Scan(&base, &quote, &rate); err != nil {
			return nil, err
		}
		out[normalizeCurrency(base)+"->"+normalizeCurrency(quote)] = rate
	}
	return out, rows.Err()
}

// PeriodTxRow 归因区间内的确认交易行（含标的币种）。
type PeriodTxRow struct {
	ID        int64
	AccountID string
	AssetID   string
	TradeType string
	Amount    float64
	Fee       float64
	Tax       float64
	Currency  string
	TradeDate string
}

func (r *Repository) ListPeriodTransactions(ctx context.Context, accountID, start, end string) ([]PeriodTxRow, error) {
	conds := []string{"t.status = 'confirmed'", "t.trade_at >= ?", "t.trade_at <= ?"}
	args := []any{start + " 00:00:00", end + " 23:59:59"}
	if accountID != "" {
		conds = append(conds, "t.account_id = ?")
		args = append(args, accountID)
	}
	q := fmt.Sprintf(`SELECT t.id, t.account_id, t.asset_id, t.trade_type, COALESCE(t.amount,0),
		COALESCE(t.fee,0), COALESCE(t.tax,0), COALESCE(a.currency, 'CNY'), to_char(t.trade_at, 'YYYY-MM-DD')
		FROM %s t LEFT JOIN %s a ON a.id = t.asset_id
		WHERE %s ORDER BY t.trade_at ASC, t.id ASC`, tableTxs, tableAssets, joinCond(conds))
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PeriodTxRow, 0)
	for rows.Next() {
		var it PeriodTxRow
		if err := rows.Scan(&it.ID, &it.AccountID, &it.AssetID, &it.TradeType, &it.Amount,
			&it.Fee, &it.Tax, &it.Currency, &it.TradeDate); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// PeriodRealizedRow 归因区间内已实现收益行（gross_pnl，未扣费用税）。
type PeriodRealizedRow struct {
	AccountID string
	AssetID   string
	GrossPnL  float64
	Currency  string
}

func (r *Repository) ListPeriodRealizedGross(ctx context.Context, accountID, start, end string) ([]PeriodRealizedRow, error) {
	conds := []string{"rp.realized_at >= ?", "rp.realized_at <= ?"}
	args := []any{start, end}
	if accountID != "" {
		conds = append(conds, "rp.account_id = ?")
		args = append(args, accountID)
	}
	q := fmt.Sprintf(`SELECT rp.account_id, rp.asset_id, COALESCE(rp.gross_pnl,0), COALESCE(a.currency, 'CNY')
		FROM %s rp LEFT JOIN %s a ON a.id = rp.asset_id
		WHERE %s ORDER BY rp.realized_at ASC, rp.id ASC`, tableRealized, tableAssets, joinCond(conds))
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PeriodRealizedRow, 0)
	for rows.Next() {
		var it PeriodRealizedRow
		if err := rows.Scan(&it.AccountID, &it.AssetID, &it.GrossPnL, &it.Currency); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// PeriodFeeRow 归因区间内独立费用行（与交易内费用区分）。
type PeriodFeeRow struct {
	AccountID string
	FeeType   string
	Amount    float64
	Currency  string
	ChargeAt  string
}

func (r *Repository) ListPeriodFees(ctx context.Context, accountID, start, end string) ([]PeriodFeeRow, error) {
	conds := []string{"charge_date >= ?", "charge_date <= ?"}
	args := []any{start, end}
	if accountID != "" {
		conds = append(conds, "account_id = ?")
		args = append(args, accountID)
	}
	q := fmt.Sprintf(`SELECT account_id, fee_type, COALESCE(amount,0), COALESCE(NULLIF(currency,''), 'CNY'),
		to_char(charge_date, 'YYYY-MM-DD') FROM %s WHERE %s ORDER BY charge_date ASC, id ASC`,
		tableFees, joinCond(conds))
	rows, err := r.query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PeriodFeeRow, 0)
	for rows.Next() {
		var it PeriodFeeRow
		if err := rows.Scan(&it.AccountID, &it.FeeType, &it.Amount, &it.Currency, &it.ChargeAt); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func joinCond(conds []string) string {
	out := ""
	for i, c := range conds {
		if i > 0 {
			out += " AND "
		}
		out += c
	}
	return out
}
