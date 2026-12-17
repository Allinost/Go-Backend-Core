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
	lotListCols = `l.id, l.account_id, l.asset_id, l.open_transaction_id, l.method, l.status, l.currency,
		l.original_shares, l.remaining_shares, l.unit_cost, l.original_cost, l.remaining_cost, l.realized_pnl,
		to_char(l.opened_at, 'YYYY-MM-DD'), COALESCE(to_char(l.closed_at, 'YYYY-MM-DD'), ''), l.created_at, l.updated_at,
		COALESCE(ac.name, ''), COALESCE(ast.code, ''), COALESCE(ast.name, '')`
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

func scanLotsWithExtra(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]Lot, error) {
	items := make([]Lot, 0)
	for rows.Next() {
		var l Lot
		if err := rows.Scan(&l.ID, &l.AccountID, &l.AssetID, &l.OpenTransactionID, &l.Method, &l.Status,
			&l.Currency, &l.OriginalShares, &l.RemainingShares, &l.UnitCost, &l.OriginalCost,
			&l.RemainingCost, &l.RealizedPnL, &l.OpenedAt, &l.ClosedAt, &l.CreatedAt, &l.UpdatedAt,
			&l.AccountName, &l.AssetCode, &l.AssetName); err != nil {
			return nil, err
		}
		items = append(items, l)
	}
	return items, rows.Err()
}

func lotFilterConds(req *ListLotsReq) (string, []any) {
	conds := []string{"1=1"}
	args := []any{}
	if req != nil && strings.TrimSpace(req.AccountID) != "" {
		conds = append(conds, "l.account_id = ?")
		args = append(args, strings.TrimSpace(req.AccountID))
	}
	if req != nil && strings.TrimSpace(req.AssetID) != "" {
		conds = append(conds, "l.asset_id = ?")
		args = append(args, strings.TrimSpace(req.AssetID))
	}
	if req != nil && strings.TrimSpace(req.Method) != "" {
		conds = append(conds, "l.method = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Method)))
	}
	if req != nil && strings.TrimSpace(req.Status) != "" {
		conds = append(conds, "l.status = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(req.Status)))
	}
	return strings.Join(conds, " AND "), args
}

func (r *Repository) ListLots(ctx context.Context, req *ListLotsReq) ([]Lot, bool, int, error) {
	if req == nil {
		req = &ListLotsReq{}
	}
	req.Normalize()
	where, args := lotFilterConds(req)
	var total int
	if err := r.queryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s l WHERE %s`, tableLots, where), args...).Scan(&total); err != nil {
		return nil, false, 0, err
	}
	rows, err := r.query(ctx, fmt.Sprintf(`SELECT %s FROM %s l
		LEFT JOIN zzz_ia_accounts ac ON ac.id = l.account_id
		LEFT JOIN zzz_ia_assets ast ON ast.id = l.asset_id
		WHERE %s ORDER BY l.id DESC LIMIT ? OFFSET ?`,
		lotListCols, tableLots, where), append(args, req.PageSize+1, req.Offset())...)
	if err != nil {
		return nil, false, 0, err
	}
	defer rows.Close()
	items, err := scanLotsWithExtra(rows)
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

func (r *Repository) LotSummaryFiltered(ctx context.Context, req *ListLotsReq) (*LotSummary, error) {
	where, args := lotFilterConds(req)
	q := fmt.Sprintf(`SELECT
		COUNT(*) FILTER (WHERE l.status = 'open'),
		COUNT(*) FILTER (WHERE l.status = 'closed'),
		COALESCE(SUM(l.remaining_shares) FILTER (WHERE l.status = 'open'), 0),
		COALESCE(SUM(l.remaining_cost) FILTER (WHERE l.status = 'open'), 0),
		COALESCE(SUM(l.realized_pnl), 0)
		FROM %s l WHERE %s`, tableLots, where)
	var sum LotSummary
	if err := r.queryRow(ctx, q, args...).Scan(&sum.OpenLots, &sum.ClosedLots, &sum.OpenShares, &sum.OpenCost, &sum.RealizedPnL); err != nil {
		return nil, err
	}
	return &sum, nil
}

func (r *Repository) LotSummary(ctx context.Context, accountID, assetID string) (*LotSummary, error) {
	return r.LotSummaryFiltered(ctx, &ListLotsReq{AccountID: accountID, AssetID: assetID})
}
