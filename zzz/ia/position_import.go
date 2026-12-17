package ia

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// resolveHoldingAsset 解析导入标的：支持 asset_id 或 code+market；auto_create 时自动创建标的。
func (s *Service) resolveHoldingAsset(ctx context.Context, accountID, accountCurrency, assetID, code, market, name, assetType, currency string, autoCreate bool, defaultType string) (*Asset, error) {
	assetID = strings.TrimSpace(assetID)
	if assetID != "" {
		asset, err := s.repo.GetAsset(ctx, assetID)
		if err == nil {
			return asset, nil
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, NewIAError(ErrInvalidParams, "asset_id 与 code 不能同时为空")
	}
	assetType = strings.ToLower(strings.TrimSpace(assetType))
	if assetType == "" {
		assetType = strings.ToLower(strings.TrimSpace(defaultType))
	}
	if assetType == "" {
		assetType = string(AssetTypeStock)
	}
	market = strings.TrimSpace(market)
	if market == "" {
		if assetType == string(AssetTypeFund) || assetType == string(AssetTypeWealth) || assetType == string(AssetTypeDeposit) {
			market = string(MarketOTC)
		} else {
			market = inferMarket(code, assetType)
		}
	}
	if market == "" {
		market = string(MarketCNSH)
	}
	if dup, err := s.repo.AssetExistsByCode(ctx, code, market); err != nil {
		return nil, err
	} else if dup {
		var id string
		if err := s.repo.queryRow(ctx, `SELECT id FROM zzz_ia_assets WHERE code = ? AND market = ?`, code, market).Scan(&id); err != nil {
			return nil, err
		}
		return s.repo.GetAsset(ctx, id)
	}
	if !autoCreate {
		return nil, NewIAError(ErrAssetNotFound, "标的不存在且未开启 auto_create: %s.%s", market, code)
	}
	if name == "" {
		name = code
	}
	if currency == "" {
		currency = accountCurrency
	}
	if currency == "" {
		currency = "CNY"
	}
	return s.CreateAsset(ctx, &CreateAssetReq{
		Code: code, Name: name, AssetType: assetType, Market: market, Currency: strings.ToUpper(currency),
	})
}

// ImportOpeningPositions 批量导入期初持仓并重放持仓；不生成交易流水。
func (s *Service) ImportOpeningPositions(ctx context.Context, req *ImportOpeningPositionsReq) (*ImportOpeningPositionsResult, error) {
	if req == nil || strings.TrimSpace(req.AccountID) == "" {
		return nil, NewIAError(ErrInvalidParams, "account_id 不能为空")
	}
	acct, err := s.repo.GetAccount(ctx, req.AccountID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, NewIAError(ErrAccountNotFound)
		}
		return nil, err
	}
	asOf := strings.TrimSpace(req.AsOf)
	if asOf == "" {
		asOf = time.Now().Format(dateLayout)
	} else if !isDateStr(asOf) {
		return nil, NewIAError(ErrInvalidDate)
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	res := &ImportOpeningPositionsResult{
		AccountID: req.AccountID, AsOf: asOf, Total: len(req.Positions),
		Items: make([]ImportOpeningPositionResultItem, 0, len(req.Positions)), Errors: []string{},
	}
	for i, item := range req.Positions {
		out := ImportOpeningPositionResultItem{Index: i, Code: item.Code, Market: item.Market}
		fail := func(err error) {
			out.Status = "failed"
			out.Error = importRowErrorMessage(err)
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %s", i+1, out.Error))
			res.Items = append(res.Items, out)
		}
		asset, aerr := s.resolveHoldingAsset(ctx, req.AccountID, acct.Currency, item.AssetID, item.Code, item.Market,
			item.Name, item.AssetType, item.Currency, req.AutoCreate, req.DefaultType)
		if aerr != nil {
			fail(aerr)
			continue
		}
		out.AssetID = asset.ID
		out.Code = asset.Code
		out.Market = asset.Market
		if item.Shares <= 0 {
			fail(NewIAError(ErrInvalidParams, "期初份额必须大于 0"))
			continue
		}
		if item.AvgCost < 0 || item.CostAmount < 0 {
			fail(NewIAError(ErrInvalidParams, "成本与均价不能为负数"))
			continue
		}
		costAmount := item.CostAmount
		if costAmount == 0 && item.AvgCost > 0 {
			costAmount = item.Shares * item.AvgCost
		}
		avgCost := item.AvgCost
		if avgCost == 0 && costAmount > 0 {
			avgCost = costAmount / item.Shares
		}
		itemAsOf := strings.TrimSpace(item.AsOf)
		if itemAsOf == "" {
			itemAsOf = asOf
		} else if !isDateStr(itemAsOf) {
			fail(NewIAError(ErrInvalidDate))
			continue
		}
		currency := strings.ToUpper(strings.TrimSpace(item.Currency))
		if currency == "" {
			currency = strings.ToUpper(asset.Currency)
		}
		if currency == "" {
			currency = strings.ToUpper(acct.Currency)
		}
		if currency == "" {
			currency = "CNY"
		}
		status := "created"
		if _, gerr := s.repo.GetOpeningPosition(ctx, req.AccountID, asset.ID); gerr == nil {
			status = "updated"
		} else if gerr != sql.ErrNoRows {
			fail(gerr)
			continue
		}
		opening, uerr := s.repo.UpsertOpeningPosition(ctx, &OpeningPosition{
			AccountID: req.AccountID, AssetID: asset.ID, Shares: round6(item.Shares),
			AvgCost: round6(avgCost), CostAmount: round4(costAmount), AsOf: itemAsOf,
			Currency: currency, Source: source, ExternalID: strings.TrimSpace(item.ExternalID), Note: item.Note,
		})
		if uerr != nil {
			fail(uerr)
			continue
		}
		if rerr := s.replay(ctx, req.AccountID, asset.ID); rerr != nil {
			fail(fmt.Errorf("期初持仓已保存，但持仓重放失败: %w", rerr))
			continue
		}
		out.Status = status
		out.Opening = opening
		if status == "created" {
			res.Created++
		} else {
			res.Updated++
		}
		res.Items = append(res.Items, out)
	}
	return res, nil
}

// ListOpeningPositions 查询期初持仓。
func (s *Service) ListOpeningPositions(ctx context.Context, accountID string) ([]OpeningPosition, error) {
	return s.repo.ListOpeningPositions(ctx, strings.TrimSpace(accountID))
}

// DeleteOpeningPosition 删除期初持仓并重放该持仓。
func (s *Service) DeleteOpeningPosition(ctx context.Context, id int64) error {
	if id <= 0 {
		return NewIAError(ErrInvalidParams, "期初持仓 ID 必须是正整数")
	}
	opening, err := s.repo.GetOpeningPositionByID(ctx, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return NewIAError(ErrPositionNotFound)
		}
		return err
	}
	if err := s.repo.DeleteOpeningPosition(ctx, id); err != nil {
		if err == sql.ErrNoRows {
			return NewIAError(ErrPositionNotFound)
		}
		return err
	}
	return s.replay(ctx, opening.AccountID, opening.AssetID)
}

// ImportPositionSnapshots 导入持仓时点快照：只落快照表，不生成交易，也不改动持仓。
func (s *Service) ImportPositionSnapshots(ctx context.Context, req *ImportPositionSnapshotsReq) (*ImportPositionSnapshotsResult, error) {
	if req == nil || strings.TrimSpace(req.AccountID) == "" {
		return nil, NewIAError(ErrInvalidParams, "account_id 不能为空")
	}
	acct, err := s.repo.GetAccount(ctx, req.AccountID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, NewIAError(ErrAccountNotFound)
		}
		return nil, err
	}
	snapDate := strings.TrimSpace(req.SnapDate)
	if snapDate == "" {
		snapDate = time.Now().Format(dateLayout)
	} else if !isDateStr(snapDate) {
		return nil, NewIAError(ErrInvalidDate)
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	res := &ImportPositionSnapshotsResult{
		AccountID: req.AccountID, SnapDate: snapDate, Total: len(req.Positions),
		Items: make([]PositionSnapshot, 0, len(req.Positions)), Errors: []string{},
	}
	for i, item := range req.Positions {
		code := strings.TrimSpace(item.Code)
		if code == "" {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: code 不能为空", i+1))
			continue
		}
		market := strings.TrimSpace(item.Market)
		assetType := strings.ToLower(strings.TrimSpace(item.AssetType))
		if market == "" {
			market = inferMarket(code, assetType)
		}
		assetID := strings.TrimSpace(item.AssetID)
		if assetID == "" {
			query := `SELECT id FROM zzz_ia_assets WHERE code = ?`
			args := []any{code}
			if market != "" {
				query += ` AND market = ?`
				args = append(args, market)
			}
			query += ` ORDER BY id LIMIT 1`
			_ = s.repo.queryRow(ctx, query, args...).Scan(&assetID)
		}
		currency := strings.ToUpper(strings.TrimSpace(item.Currency))
		if currency == "" {
			currency = strings.ToUpper(acct.Currency)
		}
		if currency == "" {
			currency = "CNY"
		}
		shares := round6(item.Shares)
		costAmount := item.CostAmount
		if costAmount == 0 && item.AvgCost > 0 {
			costAmount = shares * item.AvgCost
		}
		avgCost := item.AvgCost
		if avgCost == 0 && costAmount > 0 && shares > 0 {
			avgCost = costAmount / shares
		}
		lastPrice := item.LastPrice
		marketValue := item.MarketValue
		if marketValue == 0 && lastPrice > 0 {
			marketValue = shares * lastPrice
		}
		if lastPrice == 0 && marketValue > 0 && shares > 0 {
			lastPrice = marketValue / shares
		}
		raw := item.Raw
		if raw == nil {
			raw = map[string]any{}
		}
		saved, uerr := s.repo.UpsertPositionSnapshot(ctx, &PositionSnapshot{
			SnapDate: snapDate, AccountID: req.AccountID, AssetID: assetID, Code: code, Market: market,
			Name: item.Name, AssetType: assetType, Currency: currency, Shares: shares,
			AvgCost: round6(avgCost), CostAmount: round4(costAmount), LastPrice: round6(lastPrice),
			MarketValue: round4(marketValue), Source: source, ExternalID: strings.TrimSpace(item.ExternalID), Raw: raw,
		})
		if uerr != nil {
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %v", i+1, uerr))
			continue
		}
		res.Imported++
		res.Items = append(res.Items, *saved)
	}
	return res, nil
}

// ListPositionSnapshots 查询持仓快照。
func (s *Service) ListPositionSnapshots(ctx context.Context, req *ListPositionSnapshotsReq) ([]PositionSnapshot, error) {
	if req == nil {
		req = &ListPositionSnapshotsReq{}
	}
	return s.repo.ListPositionSnapshots(ctx, req)
}
