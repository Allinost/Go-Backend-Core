package ia

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// importRowEntry 解析后的导入行（允许携带行级解析错误，用于进入待复核队列）。
type importRowEntry struct {
	Line     int
	RawRow   map[string]any
	RawLine  string
	Item     ImportTransactionItem
	Row      csvRow
	ParseErr string
}

func lookupTradeType(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	tt, ok := tradeTypeAlias[strings.ToLower(trimmed)]
	if !ok {
		tt, ok = tradeTypeAlias[trimmed]
	}
	return tt, ok
}

func parseImportTransactionItem(item ImportTransactionItem, line int) (csvRow, ImportTransactionItem, bool, error) {
	rawDate := strings.TrimSpace(item.TradeDate)
	if rawDate == "" {
		return csvRow{}, item, false, NewIAError(ErrImportFormat, "trade_date 不能为空")
	}
	date, err := parseCSVDate(rawDate)
	if err != nil {
		return csvRow{}, item, false, err
	}
	tt, ok := lookupTradeType(item.TradeType)
	if !ok {
		return csvRow{}, item, false, NewIAError(ErrImportFormat, "未知交易类型: %q", item.TradeType)
	}
	if tt == "" {
		return csvRow{}, item, true, nil
	}
	code := strings.TrimSpace(item.Code)
	if code == "" {
		return csvRow{}, item, false, NewIAError(ErrImportFormat, "code 不能为空")
	}
	assetType := strings.TrimSpace(item.AssetType)
	if assetType == "" {
		assetType = inferDefaultAssetType(tt)
	}
	market := strings.TrimSpace(item.Market)
	if market == "" {
		market = inferMarket(code, assetType)
	}
	settle := strings.TrimSpace(item.SettleDate)
	if settle != "" {
		if t, e := parseCSVDate(settle); e == nil {
			settle = t.Format(dateLayout)
		} else {
			settle = ""
		}
	}
	amount := round4(item.Amount)
	shares := round6(item.Shares)
	price := round6(item.Price)
	fee := round4(item.Fee)
	tax := round4(item.Tax)
	if amount == 0 && price > 0 {
		amount = round4(shares * price)
	}
	normalized := ImportTransactionItem{
		TradeDate: date.Format(dateLayout), TradeType: tt, Code: code, Market: market, Name: item.Name,
		AssetType: assetType, Shares: shares, Price: price, Fee: fee, Tax: tax, Amount: amount,
		SettleDate: settle, Remark: item.Remark,
	}
	row := csvRow{
		Date: date, Type: tt, Code: code, Market: market, Name: item.Name, AssetType: assetType,
		Shares: shares, Price: price, Fee: fee, Tax: tax, Amount: amount,
		SettleDate: settle, Remark: item.Remark, Line: line,
	}
	return row, normalized, false, nil
}

func itemToRawMap(item ImportTransactionItem) map[string]any {
	data, _ := json.Marshal(item)
	out := map[string]any{}
	_ = json.Unmarshal(data, &out)
	return out
}

// parseStatementCSVReview 宽松解析：表头/CSV 语法错误仍直接失败，数据行错误保留为待复核行。
func parseStatementCSVReview(text string) ([]importRowEntry, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, NewIAError(ErrImportFormat, "%v", err)
	}
	if len(records) < 2 {
		return nil, NewIAError(ErrImportFormat, "缺少表头或数据行为空")
	}
	header := records[0]
	headerNames := make([]string, len(header))
	colIdx := make(map[string]int)
	for i, h := range header {
		name := strings.TrimPrefix(strings.TrimSpace(h), "\uFEFF")
		headerNames[i] = name
		if std, ok := lookupCSVHeader(h); ok {
			colIdx[std] = i
		}
	}
	if _, ok := colIdx["date"]; !ok {
		return nil, NewIAError(ErrImportFormat, "表头缺少日期列（trade_date/日期）")
	}
	if _, ok := colIdx["type"]; !ok {
		return nil, NewIAError(ErrImportFormat, "表头缺少类型列（trade_type/类型）")
	}
	if _, ok := colIdx["code"]; !ok {
		return nil, NewIAError(ErrImportFormat, "表头缺少代码列（code/代码）")
	}
	get := func(record []string, field string) string {
		i, ok := colIdx[field]
		if !ok || i >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[i])
	}
	num := func(record []string, field string) (float64, error) {
		raw := strings.TrimSpace(strings.ReplaceAll(get(record, field), ",", ""))
		if raw == "" || raw == "-" || raw == "--" || raw == "—" {
			return 0, nil
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return 0, fmt.Errorf("%s 不是有效数字: %q", field, raw)
		}
		return v, nil
	}

	entries := make([]importRowEntry, 0, len(records)-1)
	for lineNo, rec := range records[1:] {
		fileLine := lineNo + 2
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		rawRow := make(map[string]any, len(headerNames))
		for i, name := range headerNames {
			if i < len(rec) {
				rawRow[name] = rec[i]
			} else {
				rawRow[name] = ""
			}
		}
		// 已知非成交流水（银证转账/托管划转等）保持跳过
		if tt, ok := lookupTradeType(get(rec, "type")); ok && tt == "" {
			continue
		}
		parseErrs := make([]string, 0)
		parseNum := func(field string) float64 {
			v, perr := num(rec, field)
			if perr != nil {
				parseErrs = append(parseErrs, perr.Error())
			}
			return v
		}
		shares := parseNum("shares")
		price := parseNum("price")
		fee := parseNum("fee")
		otherFee := parseNum("other_fee")
		tax := parseNum("tax")
		amount := parseNum("amount")
		item := ImportTransactionItem{
			TradeDate: get(rec, "date"), TradeType: get(rec, "type"), Code: get(rec, "code"),
			Market: get(rec, "market"), Name: get(rec, "name"), AssetType: get(rec, "asset_type"),
			Shares: shares, Price: price, Fee: fee + otherFee, Tax: tax, Amount: amount,
			SettleDate: get(rec, "settle_date"), Remark: get(rec, "remark"),
		}
		row, normalized, skipped, perr := parseImportTransactionItem(item, fileLine)
		if skipped {
			continue
		}
		entry := importRowEntry{
			Line: fileLine, RawRow: rawRow, RawLine: strings.Join(rec, ","),
			Item: normalized, Row: row,
		}
		if perr != nil {
			entry.Item = item
			entry.ParseErr = perr.Error()
			if len(parseErrs) > 0 {
				entry.ParseErr = strings.Join(parseErrs, "；") + "；" + entry.ParseErr
			}
		} else if len(parseErrs) > 0 {
			entry.ParseErr = strings.Join(parseErrs, "；")
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return nil, NewIAError(ErrImportFormat, "无有效数据行")
	}
	return entries, nil
}

func entriesFromJSONImport(items []ImportTransactionItem) []importRowEntry {
	entries := make([]importRowEntry, 0, len(items))
	for i, item := range items {
		line := i + 1
		row, normalized, skipped, perr := parseImportTransactionItem(item, line)
		if skipped {
			continue
		}
		entry := importRowEntry{Line: line, RawRow: itemToRawMap(item), Item: normalized, Row: row}
		if perr != nil {
			entry.Item = item
			entry.ParseErr = perr.Error()
		}
		entries = append(entries, entry)
	}
	return entries
}

// importRowsWithReview 执行导入并落库批次/逐行状态：解析/写入失败行进入待复核队列。
func (s *Service) importRowsWithReview(ctx context.Context, req *ImportTxReq, entries []importRowEntry, source, filename string) (*ImportResult, error) {
	res := &ImportResult{TotalRows: len(entries), Errors: []string{}, AssetsAdded: []string{}}
	batch, err := s.repo.CreateImportBatch(ctx, &ImportBatch{
		AccountID: req.AccountID, Source: source, Filename: filename, Status: ImportBatchPendingReview,
		AutoCreate: req.AutoCreate, DefaultType: req.DefaultType, CreatedBy: req.Actor,
	})
	if err != nil {
		return nil, err
	}
	res.BatchID = batch.ID

	type pair struct{ acct, asset string }
	replaySet := make(map[pair]bool)
	assetCache := make(map[string]*Asset)

	for _, entry := range entries {
		row := &ImportReviewRow{
			BatchID: batch.ID, LineNo: entry.Line, RawRow: entry.RawRow, RawLine: entry.RawLine,
			Parsed: entry.Item, Warnings: []string{}, Errors: []string{},
		}
		if entry.ParseErr != "" {
			row.Status = ImportRowNeedsReview
			row.Errors = []string{entry.ParseErr}
			if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
				return nil, err
			}
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %s", entry.Line, entry.ParseErr))
			continue
		}
		key := entry.Row.Code + "|" + entry.Row.Market
		asset := assetCache[key]
		if asset == nil {
			a, created, gerr := s.findOrCreateAsset(ctx, req, entry.Row)
			if gerr != nil {
				row.Status = ImportRowNeedsReview
				row.Errors = []string{gerr.Error()}
				if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
					return nil, err
				}
				res.Failed++
				res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: %v", entry.Line, gerr))
				continue
			}
			if created {
				res.AssetsAdded = append(res.AssetsAdded, a.Code+"."+a.Market)
			}
			asset = a
			assetCache[key] = asset
		}
		tradeAt := entry.Row.Date.Add(15 * time.Hour)
		amount := importRowAmount(entry.Row)
		exists, derr := s.repo.TxTupleExists(ctx, req.AccountID, asset.ID, entry.Row.Type, tradeAt, round6(entry.Row.Shares), round6(entry.Row.Price), amount)
		if derr != nil {
			row.Status = ImportRowNeedsReview
			row.Errors = []string{fmt.Sprintf("查重失败: %v", derr)}
			if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
				return nil, err
			}
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: 查重失败 %v", entry.Line, derr))
			continue
		}
		if exists {
			row.Status = ImportRowDuplicate
			row.Warnings = []string{"重复交易：已存在相同记录（" + duplicateTxKeyLabel(entry.Row.Shares, entry.Row.Price) + "）"}
			if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
				return nil, err
			}
			res.Duplicates++
			continue
		}
		tx, cerr := s.repo.CreateTransaction(ctx, &Transaction{
			AccountID: req.AccountID, AssetID: asset.ID, TradeType: entry.Row.Type,
			Shares: round6(entry.Row.Shares), Price: round6(entry.Row.Price), Amount: amount,
			Fee: round4(entry.Row.Fee), Tax: round4(entry.Row.Tax),
			TradeAt: tradeAt, SettleDate: entry.Row.SettleDate,
			Status: string(TxStatusConfirmed), Remark: orDefault(entry.Row.Remark, "import"),
		})
		if cerr != nil {
			row.Status = ImportRowNeedsReview
			row.Errors = []string{fmt.Sprintf("写入失败: %v", cerr)}
			if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
				return nil, err
			}
			res.Failed++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 行: 写入失败 %v", entry.Line, cerr))
			continue
		}
		row.Status = ImportRowImported
		row.TransactionID = tx.ID
		row.AssetID = asset.ID
		if _, err := s.repo.CreateImportRow(ctx, row); err != nil {
			return nil, err
		}
		res.Created++
		replaySet[pair{req.AccountID, asset.ID}] = true
	}
	for p := range replaySet {
		if err := s.replay(ctx, p.acct, p.asset); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("重放失败 %s: %v", p.asset, err))
		}
	}
	refreshed, err := s.repo.RefreshImportBatchCounts(ctx, batch.ID)
	if err != nil {
		return nil, err
	}
	res.PendingReview = refreshed.PendingReviewRows
	return res, nil
}

func importRowErrorMessage(err error) string {
	var ie *IAError
	if errors.As(err, &ie) {
		return ie.Message
	}
	return err.Error()
}

func appendUniqueString(items []string, value string) []string {
	if value == "" {
		return items
	}
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func duplicateTxKeyLabel(shares, price float64) string {
	if round6(shares) == 0 && round6(price) == 0 {
		return "账户+标的+类型+日期+金额"
	}
	return "账户+标的+类型+日期+份额+价格"
}

func duplicateTransactionWarning(existingID int64, tradeAt time.Time, remark string, shares, price float64) string {
	msg := fmt.Sprintf("重复交易：命中已有交易 #%d（成交日 %s，%s一致）",
		existingID, tradeAt.In(time.Local).Format("2006-01-02"), duplicateTxKeyLabel(shares, price))
	if hint := strings.TrimSpace(remark); hint != "" {
		msg += "；原备注：" + truncateStr(hint, 80)
	}
	return msg
}

// importReviewRowAttemptTx 在事务内把一行解析数据落入交易表；重复则标记 duplicate，写入成功标记 confirmed。
func (s *Service) importReviewRowAttemptTx(ctx context.Context, tx *sql.Tx, batch *ImportBatch, row *ImportReviewRow, r csvRow, actor, note string) error {
	req := &ImportTxReq{
		AccountID: batch.AccountID, AutoCreate: batch.AutoCreate, DefaultType: batch.DefaultType,
	}
	asset, _, err := s.findOrCreateAssetTx(ctx, tx, req, r)
	if err != nil {
		return err
	}
	tradeAt := r.Date.Add(15 * time.Hour)
	shares, price, amount := round6(r.Shares), round6(r.Price), importRowAmount(r)
	dedupKey := duplicateTxKey{
		AccountID: batch.AccountID, AssetID: asset.ID, TradeType: r.Type, TradeAt: tradeAt,
		Shares: shares, Price: price, Amount: amount,
	}
	if err := s.repo.lockDuplicateTxKeyTx(ctx, tx, dedupKey); err != nil {
		return fmt.Errorf("查重失败: %w", err)
	}
	exists, err := s.repo.txTupleExistsTx(ctx, tx, dedupKey)
	if err != nil {
		return fmt.Errorf("查重失败: %w", err)
	}
	now := time.Now()
	row.ReviewedBy = actor
	row.ReviewedAt = &now
	if note != "" {
		row.ReviewNote = note
	}
	if exists {
		row.Status = ImportRowDuplicate
		row.Errors = []string{}
		warning := "重复交易：已存在相同记录（" + duplicateTxKeyLabel(shares, price) + "）"
		if existingID, existingAt, existingRemark, findErr := s.repo.findDuplicateTxSummaryTx(
			ctx, tx, dedupKey); findErr == nil {
			warning = duplicateTransactionWarning(existingID, existingAt, existingRemark, shares, price)
		}
		row.Warnings = appendUniqueString(row.Warnings, warning)
		return nil
	}
	txRow, err := s.repo.createTransactionTx(ctx, tx, &Transaction{
		AccountID: batch.AccountID, AssetID: asset.ID, TradeType: r.Type,
		Shares: shares, Price: price, Amount: amount,
		Fee: round4(r.Fee), Tax: round4(r.Tax), TradeAt: tradeAt, SettleDate: r.SettleDate,
		Status: string(TxStatusConfirmed), Remark: orDefault(r.Remark, "import"),
	})
	if err != nil {
		return fmt.Errorf("写入失败: %w", err)
	}
	row.Status = ImportRowConfirmed
	row.TransactionID = txRow.ID
	row.AssetID = asset.ID
	row.Errors = []string{}
	return nil
}

// finishImportRowTx 在事务内持久化行与批次统计并提交；若已确认则提交后重放持仓，重放失败仅追加警告。
func (s *Service) finishImportRowTx(ctx context.Context, tx *sql.Tx, batch *ImportBatch, row *ImportReviewRow) (*ImportReviewActionResp, error) {
	updated, err := s.repo.updateImportRowTx(ctx, tx, row)
	if err != nil {
		return nil, err
	}
	refreshed, err := s.repo.refreshImportBatchCountsTx(ctx, tx, row.BatchID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if updated.Status == ImportRowConfirmed {
		if replayErr := s.replay(ctx, batch.AccountID, updated.AssetID); replayErr != nil {
			updated.Warnings = appendUniqueString(updated.Warnings, "交易已写入，但持仓重放失败: "+replayErr.Error())
			updated, err = s.repo.UpdateImportRow(ctx, updated)
			if err != nil {
				return nil, err
			}
		}
	}
	return &ImportReviewActionResp{Row: *updated, Batch: *refreshed}, nil
}

func (s *Service) ListImportBatches(ctx context.Context, req *ListImportBatchesReq) (*ImportBatchListResp, error) {
	items, hasMore, total, err := s.repo.ListImportBatches(ctx, req)
	if err != nil {
		return nil, err
	}
	if req == nil {
		req = &ListImportBatchesReq{}
	}
	req.Normalize()
	return &ImportBatchListResp{Items: items, HasMore: hasMore, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *Service) GetImportBatch(ctx context.Context, id int64) (*ImportBatch, error) {
	if id <= 0 {
		return nil, NewIAError(ErrInvalidParams, "批次 ID 必须是正整数")
	}
	return s.repo.GetImportBatch(ctx, id)
}

func (s *Service) ListImportReviewRows(ctx context.Context, req *ListImportReviewRowsReq) (*ImportReviewRowListResp, error) {
	if req == nil {
		req = &ListImportReviewRowsReq{}
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		req.Status = ImportRowNeedsReview
	} else if status == "all" {
		req.Status = ""
	} else {
		req.Status = status
	}
	items, hasMore, total, err := s.repo.ListImportReviewRows(ctx, req)
	if err != nil {
		return nil, err
	}
	req.Normalize()
	return &ImportReviewRowListResp{Items: items, HasMore: hasMore, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

func (s *Service) GetImportReviewRow(ctx context.Context, id int64) (*ImportReviewRow, error) {
	if id <= 0 {
		return nil, NewIAError(ErrInvalidParams, "行 ID 必须是正整数")
	}
	return s.repo.GetImportRow(ctx, id)
}

func (s *Service) ConfirmImportRow(ctx context.Context, id int64, note, actor string) (*ImportReviewActionResp, error) {
	tx, err := s.repo.beginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row, err := s.repo.getImportRowTx(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	batch, err := s.repo.lockImportBatchTx(ctx, tx, row.BatchID)
	if err != nil {
		return nil, err
	}
	if row.Status == ImportRowConfirmed {
		return &ImportReviewActionResp{Row: *row, Batch: *batch}, nil
	}
	if row.Status != ImportRowNeedsReview {
		return nil, NewIAError(ErrImportRowState, "当前行状态为 %s，仅待复核行可确认导入", row.Status)
	}
	csvRow, normalized, skipped, perr := parseImportTransactionItem(row.Parsed, row.LineNo)
	if skipped {
		perr = NewIAError(ErrImportFormat, "非成交流水类型不可导入")
	}
	if perr != nil {
		now := time.Now()
		row.Errors = []string{importRowErrorMessage(perr)}
		row.ReviewedBy = actor
		row.ReviewedAt = &now
		row.ReviewNote = note
		resp, cerr := s.finishImportRowTx(ctx, tx, batch, row)
		if cerr != nil {
			return nil, cerr
		}
		return resp, NewIAError(ErrInvalidParams, "待复核数据无效: %s", importRowErrorMessage(perr))
	}
	row.Parsed = normalized
	if err := s.importReviewRowAttemptTx(ctx, tx, batch, row, csvRow, actor, note); err != nil {
		now := time.Now()
		row.Status = ImportRowNeedsReview
		row.Errors = []string{importRowErrorMessage(err)}
		row.ReviewedBy = actor
		row.ReviewedAt = &now
		if note != "" {
			row.ReviewNote = note
		}
		if _, cerr := s.finishImportRowTx(ctx, tx, batch, row); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	return s.finishImportRowTx(ctx, tx, batch, row)
}

func (s *Service) IgnoreImportRow(ctx context.Context, id int64, note, actor string) (*ImportReviewActionResp, error) {
	tx, err := s.repo.beginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row, err := s.repo.getImportRowTx(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	batch, err := s.repo.lockImportBatchTx(ctx, tx, row.BatchID)
	if err != nil {
		return nil, err
	}
	if row.Status == ImportRowIgnored {
		return &ImportReviewActionResp{Row: *row, Batch: *batch}, nil
	}
	if row.Status != ImportRowNeedsReview {
		return nil, NewIAError(ErrImportRowState, "当前行状态为 %s，仅待复核行可忽略", row.Status)
	}
	now := time.Now()
	row.Status = ImportRowIgnored
	row.ReviewedBy = actor
	row.ReviewedAt = &now
	row.ReviewNote = note
	return s.finishImportRowTx(ctx, tx, batch, row)
}

func (s *Service) ReimportImportRow(ctx context.Context, id int64, item *ImportTransactionItem, actor string) (*ImportReviewActionResp, error) {
	if item == nil {
		return nil, NewIAError(ErrInvalidParams, "缺少修正后的交易数据")
	}
	tx, err := s.repo.beginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	row, err := s.repo.getImportRowTx(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	batch, err := s.repo.lockImportBatchTx(ctx, tx, row.BatchID)
	if err != nil {
		return nil, err
	}
	if row.Status != ImportRowNeedsReview && row.Status != ImportRowIgnored {
		return nil, NewIAError(ErrImportRowState, "当前行状态为 %s，仅待复核或已忽略行可修正重导", row.Status)
	}
	now := time.Now()
	row.ReviewedBy = actor
	row.ReviewedAt = &now
	row.ReviewNote = "修正重导"
	csvRow, normalized, skipped, perr := parseImportTransactionItem(*item, row.LineNo)
	if skipped {
		perr = NewIAError(ErrImportFormat, "非成交流水类型不可导入")
	}
	if perr != nil {
		row.Status = ImportRowNeedsReview
		row.Parsed = *item
		row.Errors = []string{importRowErrorMessage(perr)}
		row.Warnings = []string{}
		if _, cerr := s.finishImportRowTx(ctx, tx, batch, row); cerr != nil {
			return nil, cerr
		}
		return nil, NewIAError(ErrInvalidParams, "修正数据无效: %s", importRowErrorMessage(perr))
	}
	row.Parsed = normalized
	if err := s.importReviewRowAttemptTx(ctx, tx, batch, row, csvRow, actor, "修正重导"); err != nil {
		row.Status = ImportRowNeedsReview
		row.Errors = []string{importRowErrorMessage(err)}
		if _, cerr := s.finishImportRowTx(ctx, tx, batch, row); cerr != nil {
			return nil, cerr
		}
		return nil, err
	}
	return s.finishImportRowTx(ctx, tx, batch, row)
}

func csvSafeText(value string) string {
	if value == "" {
		return value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") {
		return "'" + value
	}
	trimmed := strings.TrimLeft(value, " \t")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	}
	return value
}

func buildImportReviewCSV(rows []ImportReviewRow) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{
		"id", "batch_id", "line_no", "status", "trade_date", "trade_type", "code", "name", "market",
		"asset_type", "shares", "price", "amount", "fee", "tax", "settle_date", "remark",
		"errors", "warnings", "transaction_id", "reviewed_by", "reviewed_at", "review_note",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, row := range rows {
		p := row.Parsed
		reviewedAt := ""
		if row.ReviewedAt != nil {
			reviewedAt = row.ReviewedAt.Format(time.RFC3339)
		}
		txID := ""
		if row.TransactionID > 0 {
			txID = strconv.FormatInt(row.TransactionID, 10)
		}
		rec := []string{
			strconv.FormatInt(row.ID, 10),
			strconv.FormatInt(row.BatchID, 10),
			strconv.Itoa(row.LineNo),
			csvSafeText(row.Status),
			csvSafeText(p.TradeDate),
			csvSafeText(p.TradeType),
			csvSafeText(p.Code),
			csvSafeText(p.Name),
			csvSafeText(p.Market),
			csvSafeText(p.AssetType),
			strconv.FormatFloat(p.Shares, 'f', -1, 64),
			strconv.FormatFloat(p.Price, 'f', -1, 64),
			strconv.FormatFloat(p.Amount, 'f', -1, 64),
			strconv.FormatFloat(p.Fee, 'f', -1, 64),
			strconv.FormatFloat(p.Tax, 'f', -1, 64),
			csvSafeText(p.SettleDate),
			csvSafeText(p.Remark),
			csvSafeText(strings.Join(row.Errors, " | ")),
			csvSafeText(strings.Join(row.Warnings, " | ")),
			txID,
			csvSafeText(row.ReviewedBy),
			csvSafeText(reviewedAt),
			csvSafeText(row.ReviewNote),
		}
		if err := w.Write(rec); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// ExportImportReviewCSV 按当前筛选导出待复核/历史复核行，最多 5000 行。
func (s *Service) ExportImportReviewCSV(ctx context.Context, req *ListImportReviewRowsReq) ([]byte, error) {
	if req == nil {
		req = &ListImportReviewRowsReq{}
	}
	filter := *req
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	if status == "" {
		filter.Status = ImportRowNeedsReview
	} else if status == "all" {
		filter.Status = ""
	} else {
		filter.Status = status
	}
	filter.Page = 1
	filter.PageSize = 100
	rows := make([]ImportReviewRow, 0)
	for {
		items, hasMore, total, err := s.repo.ListImportReviewRows(ctx, &filter)
		if err != nil {
			return nil, err
		}
		if filter.Page == 1 && total > 5000 {
			return nil, NewIAError(ErrInvalidParams, "导出最多支持 5000 行，请按批次或状态缩小范围")
		}
		rows = append(rows, items...)
		if !hasMore {
			break
		}
		filter.Page++
	}
	return buildImportReviewCSV(rows)
}

func (s *Service) BatchReviewImportRows(ctx context.Context, req *BatchImportReviewReq, actor string) (*BatchImportReviewResp, error) {
	if req == nil || len(req.IDs) == 0 {
		return nil, NewIAError(ErrInvalidParams, "ids 不能为空")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "confirm" && action != "ignore" {
		return nil, NewIAError(ErrInvalidParams, "action 仅支持 confirm/ignore")
	}
	if len(req.IDs) > 200 {
		return nil, NewIAError(ErrInvalidParams, "单次批量复核最多 200 行")
	}
	note := strings.TrimSpace(req.Note)
	seen := make(map[int64]bool, len(req.IDs))
	ids := make([]int64, 0, len(req.IDs))
	for _, id := range req.IDs {
		if id <= 0 {
			return nil, NewIAError(ErrInvalidParams, "行 ID 必须是正整数")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	resp := &BatchImportReviewResp{
		Action: action,
		Total:  len(ids),
		Items:  make([]BatchImportReviewItem, 0, len(ids)),
	}
	for _, id := range ids {
		var ar *ImportReviewActionResp
		var err error
		if action == "confirm" {
			ar, err = s.ConfirmImportRow(ctx, id, note, actor)
		} else {
			ar, err = s.IgnoreImportRow(ctx, id, note, actor)
		}
		item := BatchImportReviewItem{ID: id, OK: err == nil}
		if ar != nil {
			row := ar.Row
			item.Row = &row
			item.Status = row.Status
		}
		if err != nil {
			item.Message = importRowErrorMessage(err)
			resp.Failed++
		} else {
			resp.Succeeded++
			if action == "confirm" && item.Status == ImportRowDuplicate {
				item.Message = "重复交易，未新增流水"
			} else if action == "confirm" {
				item.Message = "已确认导入"
			} else {
				item.Message = "已忽略"
			}
		}
		resp.Items = append(resp.Items, item)
	}
	return resp, nil
}

var _ = sql.ErrNoRows
