package ia

import (
	"context"
	"fmt"
	"math"
	"strings"
)

// ListLots 查询成本批次并返回汇总。
func (s *Service) ListLots(ctx context.Context, req *ListLotsReq) (*LotListResp, error) {
	if req == nil {
		req = &ListLotsReq{}
	}
	req.Normalize()
	items, hasMore, total, err := s.repo.ListLots(ctx, req)
	if err != nil {
		return nil, err
	}
	summary, err := s.repo.LotSummary(ctx, req.AccountID, req.AssetID)
	if err != nil {
		return nil, err
	}
	return &LotListResp{
		Items: items, HasMore: hasMore, Total: total, Page: req.Page, PageSize: req.PageSize,
		Summary: *summary,
	}, nil
}

// BackfillLots 重放全部批次法账户（FIFO/LIFO/HIFO）并重建 zzz_ia_lot，同时校验持仓份额/成本与未平仓批次合计一致。
func (s *Service) BackfillLots(ctx context.Context) (*LotBackfillResult, error) {
	res := &LotBackfillResult{Errors: []string{}}
	rows, err := s.repo.query(ctx, `SELECT id FROM zzz_ia_accounts WHERE LOWER(cost_method) IN ('fifo','lifo','hifo') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	accountIDs := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		accountIDs = append(accountIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for _, accountID := range accountIDs {
		res.AccountsProcessed++
		arows, err := s.repo.query(ctx, `SELECT DISTINCT asset_id FROM zzz_ia_transactions WHERE account_id = ? AND status = 'confirmed'`, accountID)
		if err != nil {
			return nil, err
		}
		assetIDs := make([]string, 0)
		for arows.Next() {
			var assetID string
			if err := arows.Scan(&assetID); err != nil {
				arows.Close()
				return nil, err
			}
			assetIDs = append(assetIDs, assetID)
		}
		if err := arows.Err(); err != nil {
			arows.Close()
			return nil, err
		}
		arows.Close()
		for _, assetID := range assetIDs {
			res.AssetsProcessed++
			if err := s.replay(ctx, accountID, assetID); err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("账户 %s 标的 %s 重放失败: %v", accountID, assetID, err))
			}
		}
	}

	// 校验批次法账户持仓份额/成本与未平仓批次合计一致（同时覆盖已平仓持仓，确保无残留未平批次）
	vr, err := s.repo.query(ctx, `SELECT p.account_id, p.asset_id, p.shares, p.cost_amount,
		COALESCE(SUM(l.remaining_shares), 0), COALESCE(SUM(l.remaining_cost), 0), COUNT(l.id)
		FROM zzz_ia_positions p
		JOIN zzz_ia_accounts a ON a.id = p.account_id AND LOWER(a.cost_method) IN ('fifo','lifo','hifo')
		LEFT JOIN zzz_ia_lot l ON l.account_id = p.account_id AND l.asset_id = p.asset_id
			AND l.status = 'open' AND l.method = LOWER(a.cost_method)
		GROUP BY p.account_id, p.asset_id, p.shares, p.cost_amount
		ORDER BY p.account_id, p.asset_id`)
	if err != nil {
		return nil, err
	}
	for vr.Next() {
		var accountID, assetID string
		var shares, costAmount, lotShares, lotCost float64
		var openLots int
		if err := vr.Scan(&accountID, &assetID, &shares, &costAmount, &lotShares, &lotCost, &openLots); err != nil {
			vr.Close()
			return nil, err
		}
		if math.Abs(shares-lotShares) > 1e-4 || math.Abs(costAmount-lotCost) > 0.01 {
			res.Errors = append(res.Errors, fmt.Sprintf(
				"批次校验失败 账户 %s 标的 %s：持仓份额 %.6f/批次合计 %.6f，持仓成本 %.4f/批次成本 %.4f（未平仓批次 %d）",
				accountID, assetID, shares, lotShares, costAmount, lotCost, openLots))
		}
	}
	if err := vr.Err(); err != nil {
		vr.Close()
		return nil, err
	}
	vr.Close()

	var lotsCount int
	if err := s.repo.queryRow(ctx, `SELECT COUNT(*) FROM `+tableLots).Scan(&lotsCount); err != nil {
		return nil, err
	}
	res.Lots = lotsCount
	res.Validated = len(res.Errors) == 0
	return res, nil
}

func normalizeLotFilter(value string) string { return strings.ToLower(strings.TrimSpace(value)) }
