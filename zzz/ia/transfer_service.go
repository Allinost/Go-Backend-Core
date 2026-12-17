package ia

import (
	"context"
	"database/sql"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// TransferAsset 在账户之间转移同一标的的持仓份额，不产生已实现收益：
// 内部生成共享 transfer_group_id 的 transfer_out / transfer_in 两条已确认流水，
// 并按源账户成本法计算结转成本写入转入流水 amount，随后重放源账户与目标账户。
func (s *Service) TransferAsset(ctx context.Context, req *TransferAssetReq) (*TransferAssetResp, error) {
	if req == nil {
		return nil, NewIAError(ErrInvalidParams)
	}
	fromID := strings.TrimSpace(req.FromAccountID)
	toID := strings.TrimSpace(req.ToAccountID)
	assetID := strings.TrimSpace(req.AssetID)
	if fromID == "" || toID == "" || assetID == "" || req.Shares <= 0 {
		return nil, NewIAError(ErrInvalidParams, "转出账户、转入账户、标的与转出份额必填且份额需大于 0")
	}
	if fromID == toID {
		return nil, NewIAError(ErrTransferSameAccount)
	}
	fromAcct, err := s.repo.GetAccount(ctx, fromID)
	if err == sql.ErrNoRows {
		return nil, NewIAError(ErrAccountNotFound)
	}
	if err != nil {
		return nil, err
	}
	if _, err = s.repo.GetAccount(ctx, toID); err == sql.ErrNoRows {
		return nil, NewIAError(ErrAccountNotFound)
	} else if err != nil {
		return nil, err
	}
	if _, err = s.repo.GetAsset(ctx, assetID); err == sql.ErrNoRows {
		return nil, NewIAError(ErrAssetNotFound)
	} else if err != nil {
		return nil, err
	}

	tradeAt := time.Now()
	if strings.TrimSpace(req.TradeAt) != "" {
		t, perr := parseDateTime(req.TradeAt)
		if perr != nil {
			return nil, NewIAError(ErrInvalidDate)
		}
		tradeAt = t
	}
	qty := round6(req.Shares)
	if qty <= 0 {
		return nil, NewIAError(ErrInvalidParams, "转出份额需大于 0")
	}

	var totalShares, availableShares, costAmount, avgCost float64
	posErr := s.repo.queryRow(ctx, `SELECT shares, available_shares, cost_amount, avg_cost
		FROM zzz_ia_positions WHERE account_id = ? AND asset_id = ?`, fromID, assetID).
		Scan(&totalShares, &availableShares, &costAmount, &avgCost)
	if posErr == sql.ErrNoRows {
		return nil, NewIAError(ErrInsufficientShares)
	}
	if posErr != nil {
		return nil, posErr
	}
	if totalShares+1e-6 < qty || availableShares+1e-6 < qty {
		return nil, NewIAError(ErrInsufficientShares)
	}

	lots, err := s.repo.OpenLotsByAccountAsset(ctx, fromID, assetID)
	if err != nil {
		return nil, err
	}
	carriedCost := round4(selectTransferCost(fromAcct, totalShares, costAmount, avgCost, lots, qty))
	if carriedCost < 0 {
		carriedCost = 0
	}
	unitCost := round6(safeDiv(carriedCost, qty))
	groupID := uuid.NewString()
	remark := strings.TrimSpace(req.Remark)

	outTx := &Transaction{
		AccountID: fromID, AssetID: assetID, TradeType: string(TradeTransferOut),
		Shares: qty, Price: unitCost, Amount: carriedCost,
		TradeAt: tradeAt, Status: string(TxStatusConfirmed),
		CounterAccountID: toID, TransferGroupID: groupID, Remark: remark,
	}
	inTx := &Transaction{
		AccountID: toID, AssetID: assetID, TradeType: string(TradeTransferIn),
		Shares: qty, Price: unitCost, Amount: carriedCost,
		TradeAt: tradeAt, Status: string(TxStatusConfirmed),
		CounterAccountID: fromID, TransferGroupID: groupID, Remark: remark,
	}

	createdOut, err := s.repo.CreateTransaction(ctx, outTx)
	if err != nil {
		return nil, err
	}
	createdIn, err := s.repo.CreateTransaction(ctx, inTx)
	if err != nil {
		_ = s.repo.DeleteTransaction(ctx, createdOut.ID)
		return nil, err
	}

	cleanup := func() {
		_ = s.repo.DeleteTransactionsByTransferGroup(ctx, groupID)
		_ = s.replay(ctx, fromID, assetID)
		_ = s.replay(ctx, toID, assetID)
	}
	if err = s.replay(ctx, fromID, assetID); err != nil {
		cleanup()
		return nil, err
	}
	if err = s.replay(ctx, toID, assetID); err != nil {
		cleanup()
		return nil, err
	}

	createdOut, _ = s.repo.GetTransaction(ctx, createdOut.ID)
	createdIn, _ = s.repo.GetTransaction(ctx, createdIn.ID)
	return &TransferAssetResp{
		TransferGroupID: groupID, CarriedCost: carriedCost, Out: createdOut, In: createdIn,
	}, nil
}

// selectTransferCost 按源账户成本法计算转出份额对应的结转成本。
func selectTransferCost(acct *Account, totalShares, costAmount, avgCost float64, lots []Lot, qty float64) float64 {
	method := CostMethod(acct.CostMethod)
	if !isLotCostMethod(method) || len(lots) == 0 {
		if totalShares <= 0 {
			return 0
		}
		return safeDiv(costAmount, totalShares) * qty
	}
	order := make([]int, len(lots))
	for i := range order {
		order[i] = i
	}
	switch method {
	case CostMethodLIFO:
		for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
			order[i], order[j] = order[j], order[i]
		}
	case CostMethodHIFO:
		sort.SliceStable(order, func(i, j int) bool {
			return lots[order[i]].UnitCost > lots[order[j]].UnitCost
		})
	}
	remaining := qty
	cost := 0.0
	for _, idx := range order {
		if remaining <= 1e-9 {
			break
		}
		lot := lots[idx]
		if lot.RemainingShares <= 1e-9 {
			continue
		}
		use := math.Min(lot.RemainingShares, remaining)
		cost += use * lot.UnitCost
		remaining -= use
	}
	if remaining > 1e-6 {
		if totalShares > 0 {
			cost += safeDiv(costAmount, totalShares) * remaining
		} else {
			cost += avgCost * remaining
		}
	}
	return cost
}

// deleteTransferGroupTx 删除证券转移配对流水并重放两端账户；重放失败时恢复流水。
func (s *Service) deleteTransferGroupTx(ctx context.Context, t *Transaction) error {
	txs, err := s.repo.ListTransactionsByTransferGroup(ctx, t.TransferGroupID)
	if err != nil {
		return err
	}
	if len(txs) == 0 {
		return s.repo.DeleteTransaction(ctx, t.ID)
	}
	if err = s.repo.DeleteTransactionsByTransferGroup(ctx, t.TransferGroupID); err != nil {
		return err
	}
	replayPairs := func(items []Transaction) error {
		seen := map[string]bool{}
		for i := range items {
			key := items[i].AccountID + "|" + items[i].AssetID
			if seen[key] {
				continue
			}
			seen[key] = true
			if err := s.replay(ctx, items[i].AccountID, items[i].AssetID); err != nil {
				return err
			}
		}
		return nil
	}
	if err = replayPairs(txs); err != nil {
		// 恢复被删除的配对流水，保持两端持仓一致
		for i := range txs {
			cp := txs[i]
			_, _ = s.repo.CreateTransaction(ctx, &Transaction{
				AccountID: cp.AccountID, AssetID: cp.AssetID, TradeType: cp.TradeType,
				Shares: cp.Shares, Price: cp.Price, Amount: cp.Amount, Fee: cp.Fee,
				FeeDetail: cp.FeeDetail, Tax: cp.Tax, TradeAt: cp.TradeAt, SettleDate: cp.SettleDate,
				Status: cp.Status, CounterAccountID: cp.CounterAccountID, TransferGroupID: cp.TransferGroupID,
				Remark: cp.Remark,
			})
		}
		_ = replayPairs(txs)
		return err
	}
	return nil
}
