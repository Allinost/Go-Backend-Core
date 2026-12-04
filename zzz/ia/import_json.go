package ia

import (
	"context"
	"fmt"
	"strings"
)

// ImportTransactionsJSON 导入标准化 JSON 交易列表，供 OpenClaw/券商只读适配器使用。
func (s *Service) ImportTransactionsJSON(ctx context.Context, req *ImportTxJSONReq) (*ImportResult, error) {
	if _, err := s.repo.GetAccount(ctx, req.AccountID); err != nil {
		return nil, NewIAError(ErrImportNoAccount)
	}
	if len(req.Transactions) == 0 {
		return nil, NewIAError(ErrImportFormat, "transactions 不能为空")
	}
	rows := make([]csvRow, 0, len(req.Transactions))
	for i, item := range req.Transactions {
		line := i + 1
		rawDate := strings.TrimSpace(item.TradeDate)
		if rawDate == "" {
			return nil, wrapRowErr(line, NewIAError(ErrImportFormat, "trade_date 不能为空"))
		}
		date, err := parseCSVDate(rawDate)
		if err != nil {
			return nil, wrapRowErr(line, err)
		}
		rawType := strings.ToLower(strings.TrimSpace(item.TradeType))
		tt, ok := tradeTypeAlias[rawType]
		if !ok {
			tt, ok = tradeTypeAlias[strings.TrimSpace(item.TradeType)]
		}
		if !ok {
			return nil, wrapRowErr(line, NewIAError(ErrImportFormat, "未知交易类型: %q", item.TradeType))
		}
		if tt == "" {
			continue
		}
		code := strings.TrimSpace(item.Code)
		if code == "" {
			return nil, wrapRowErr(line, NewIAError(ErrImportFormat, "code 不能为空"))
		}
		assetType := item.AssetType
		if assetType == "" {
			assetType = inferDefaultAssetType(tt)
		}
		market := item.Market
		if market == "" {
			market = inferMarket(code, assetType)
		}
		settle := item.SettleDate
		if settle != "" {
			if t, e := parseCSVDate(settle); e == nil {
				settle = t.Format(dateLayout)
			} else {
				settle = ""
			}
		}
		rows = append(rows, csvRow{
			Date: date, Type: tt, Code: code, Market: market, Name: item.Name,
			AssetType: assetType, Shares: item.Shares, Price: item.Price,
			Fee: item.Fee, Tax: item.Tax, Amount: item.Amount, SettleDate: settle,
			Remark: item.Remark, Line: line,
		})
	}
	res, err := s.importRows(ctx, &ImportTxReq{
		AccountID: req.AccountID, AutoCreate: req.AutoCreate, DefaultType: req.DefaultType,
	}, rows)
	if err != nil {
		return nil, fmt.Errorf("导入失败: %w", err)
	}
	return res, nil
}
