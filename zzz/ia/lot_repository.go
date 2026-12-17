package ia

import (
	"context"
	"fmt"
	"strings"
)

const (
	tableLots = "zzz_ia_lot"
	lotCols   = `id, account_id, asset_id, open_transaction_id, method, status, currency,
		original_shares, remaining_shares, unit_cost, original_cost, remaining_cost, realized_pnl,
		to_char(opened_at, 'YYYY-MM-DD'), COALESCE(to_char(closed_at, 'YYYY-MM-DD'), ''), created_at, updated_at`
)

// ReplaceLots 重建某账户/标的的批次记录；WA 或清仓时也会清理旧批次。
func (r *Repository) ReplaceLots(ctx context.Context, accountID, assetID, method, currency string, lots []Lot) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, rebind(fmt.Sprintf(`DELETE FROM %s WHERE account_id = ? AND asset_id = ?`, tableLots)), accountID, assetID); err != nil {
		return err
	}
	for i := range lots {
		l := &lots[i]
		var closedAt any = nil
		if l.ClosedAt != "" {
			closedAt = l.ClosedAt
		}
		if l.Status == "" {
			l.Status = LotStatusOpen
		}
		if l.Currency == "" {
			l.Currency = currency
		}
		if l.Method == "" {
			l.Method = method
		}
		if _, err = tx.ExecContext(ctx, rebind(fmt.Sprintf(`INSERT INTO %s
			(account_id, asset_id, open_transaction_id, method, status, currency,
			 original_shares, remaining_shares, unit_cost, original_cost, remaining_cost, realized_pnl, opened_at, closed_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?::date,?::date)`, tableLots)),
			l.AccountID, l.AssetID, l.OpenTransactionID, l.Method, l.Status, l.Currency,
			round6(l.OriginalShares), round6(l.RemainingShares), round6(l.UnitCost),
			round4(l.OriginalCost), round4(l.RemainingCost), round4(l.RealizedPnL),
			l.OpenedAt, closedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanLots(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]Lot, error) {
	items := make([]Lot, 0)
	for rows.Next() {
		var l Lot
		if err := rows.Scan(&l.ID, &l.AccountID, &l.AssetID, &l.OpenTransactionID, &l.Method, &l.Status,
			&l.Currency, &l.OriginalShares, &l.RemainingShares, &l.UnitCost, &l.OriginalCost,
			&l.RemainingCost, &l.RealizedPnL, &l.OpenedAt, &l.ClosedAt, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

func (r *Repository) ListLots(ctx context.Context, req *ListLotsReq) ([]Lot, bool, int, error) {
	if req == nil {
		req = &ListLotsReq{}
	}
	req.Normalize()
	conds := []string{"1=1"}
	args := []any{}
	if strings.TrimSpace(req.AccountID) != "" {
		conds = append(conds, "account_id = ?")
		args = append(args, strings.TrimSpace(req.AccountID))
	}
	if strings.TrimSpace(req.AssetID) != "" {
		conds = append(conds, "asset_id = ?")
		args = append(args, strings.TrimSpace(req.AssetID))
	}
	if strings.TrimSpace(req.Method) != "" {
		conds = append(conds, "method = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Method)))
	}
	if strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Status)))
	}
	where := strings.Join(conds, " AND ")
	var total int
	if err := r.queryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, tableLots, where), args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE %s ORDER BY id DESC LIMIT ? OFFSET ?`,
		lotCols, tableLots, where), append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanLots(rows)
	if err != nil {
		return nil, false, 0, err
	}
	hasMore := len(items) > req.PageSize
	if hasMore {
		items = items[:req.PageSize]
	}
	return items, hasMore, total, nil
}

// OpenLotsByAccountAsset 返回某账户某标的的未平仓批次（按开仓日期、ID 升序），用于证券转移计算结转成本。
func (r *Repository) OpenLotsByAccountAsset(ctx context.Context, accountID, assetID string) ([]Lot, error) {
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s
		WHERE account_id = ? AND asset_id = ? AND status = 'open' AND remaining_shares > 0
		ORDER BY opened_at ASC, id ASC`, lotCols, tableLots), accountID, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLots(rows)
}

func (r *Repository) LotSummary(ctx context.Context, accountID, assetID string) (*LotSummary, error) {
	conds := []string{"1=1"}
	args := []any{}
	if strings.TrimSpace(accountID) != "" {
		conds = append(conds, "account_id = ?")
		args = append(args, strings.TrimSpace(accountID))
	}
	if strings.TrimSpace(assetID) != "" {
		conds = append(conds, "asset_id = ?")
		args = append(args, strings.TrimSpace(assetID))
	}
	q := fmt.Sprintf(`SELECT
		COUNT(*) FILTER (WHERE status = 'open'),
		COUNT(*) FILTER (WHERE status = 'closed'),
		COALESCE(SUM(remaining_shares) FILTER (WHERE status = 'open'), 0),
		COALESCE(SUM(remaining_cost) FILTER (WHERE status = 'open'), 0),
		COALESCE(SUM(realized_pnl), 0)
		FROM %s WHERE %s`, tableLots, strings.Join(conds, " AND "))
	var sum LotSummary
	if err := r.queryRow(ctx, q, args...).Scan(&sum.OpenLots, &sum.ClosedLots, &sum.OpenShares, &sum.OpenCost, &sum.RealizedPnL); err != nil {
		return nil, err
	}
	return &sum, nil
}
