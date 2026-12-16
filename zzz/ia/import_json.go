package ia

import (
	"context"
)

// ImportTransactionsJSON 导入标准 JSON 交易列表，供 OpenClaw/券商只读适配器使用。
// 行级解析/校验失败会保存到导入批次与待复核队列，不再整批返回错误。
func (s *Service) ImportTransactionsJSON(ctx context.Context, req *ImportTxJSONReq) (*ImportResult, error) {
	if _, err := s.repo.GetAccount(ctx, req.AccountID); err != nil {
		return nil, NewIAError(ErrImportNoAccount)
	}
	if len(req.Transactions) == 0 {
		return nil, NewIAError(ErrImportFormat, "transactions 不能为空")
	}
	entries := entriesFromJSONImport(req.Transactions)
	return s.importRowsWithReview(ctx, &ImportTxReq{
		AccountID: req.AccountID, AutoCreate: req.AutoCreate, DefaultType: req.DefaultType, Actor: req.Actor,
	}, entries, "json", "")
}
