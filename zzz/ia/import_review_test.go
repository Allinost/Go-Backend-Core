package ia

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseStatementCSVReviewMixedRows(t *testing.T) {
	text := `trade_date,trade_type,code,market,shares,price,fee
2026-08-01,buy,600519,,100,1500,5
bad-date,buy,000001,CN-SZ,100,10,0
2026-08-05,银证转账,600519,CN-SH,0,0,0
2026-08-06,打新,600519,CN-SH,0,0,0
2026-08-07,sell,000001,CN-SZ,50,abc,0`
	entries, err := parseStatementCSVReview(text)
	require.NoError(t, err)
	require.Len(t, entries, 4, "银证转账应跳过，其余有效/错误行保留")

	valid := entries[0]
	require.Empty(t, valid.ParseErr)
	require.Equal(t, "buy", valid.Row.Type)
	require.Equal(t, "CN-SH", valid.Row.Market)
	require.Equal(t, 150000.0, valid.Row.Amount)
	require.Equal(t, "2026-08-01", valid.Item.TradeDate)
	require.Equal(t, "2026-08-01", valid.RawRow["trade_date"])

	badDate := entries[1]
	require.NotEmpty(t, badDate.ParseErr)
	require.Equal(t, "bad-date", badDate.RawRow["trade_date"])
	require.Equal(t, 3, badDate.Line)

	unknownType := entries[2]
	require.NotEmpty(t, unknownType.ParseErr)
	require.Contains(t, unknownType.ParseErr, "未知交易类型")

	badNumber := entries[3]
	require.NotEmpty(t, badNumber.ParseErr)
	require.Contains(t, badNumber.ParseErr, "price")
	require.Equal(t, "abc", badNumber.RawRow["price"])
}

func TestParseStatementCSVReviewHeaderErrors(t *testing.T) {
	_, err := parseStatementCSVReview("a,b,c\n1,2,3")
	require.Error(t, err)
	_, err = parseStatementCSVReview("trade_date,trade_type,code\n")
	require.Error(t, err)
}

func TestEntriesFromJSONImportLenient(t *testing.T) {
	items := []ImportTransactionItem{
		{TradeDate: "2026-08-01", TradeType: "buy", Code: "000001", Market: "CN-SZ", Shares: 100, Price: 10, Fee: 5},
		{TradeDate: "bad-date", TradeType: "buy", Code: "000001", Shares: 10, Price: 10},
		{TradeDate: "2026-08-02", TradeType: "银证转账", Code: "000001"},
		{TradeDate: "2026-08-03", TradeType: "unknown", Code: "000001"},
	}
	entries := entriesFromJSONImport(items)
	require.Len(t, entries, 3)
	require.Empty(t, entries[0].ParseErr)
	require.Equal(t, 1000.0, entries[0].Item.Amount)
	require.Equal(t, "000001", entries[0].RawRow["code"])

	require.NotEmpty(t, entries[1].ParseErr)
	require.Equal(t, "bad-date", entries[1].Item.TradeDate)
	require.NotEmpty(t, entries[2].ParseErr)
	require.Contains(t, entries[2].ParseErr, "未知交易类型")
}

func TestParseImportTransactionItemNormalization(t *testing.T) {
	row, norm, skipped, err := parseImportTransactionItem(ImportTransactionItem{
		TradeDate: "2026/08/01", TradeType: "买入", Code: "600519", Shares: 10, Price: 1500,
		SettleDate: "2026/08/02",
	}, 3)
	require.NoError(t, err)
	require.False(t, skipped)
	require.Equal(t, string(TradeBuy), norm.TradeType)
	require.Equal(t, string(MarketCNSH), norm.Market)
	require.Equal(t, "2026-08-02", norm.SettleDate)
	require.Equal(t, "2026-08-01", row.Date.Format(dateLayout))
	require.Equal(t, 3, row.Line)

	_, _, skipped, err = parseImportTransactionItem(ImportTransactionItem{
		TradeDate: "2026-08-01", TradeType: "银证转账", Code: "600519",
	}, 4)
	require.NoError(t, err)
	require.True(t, skipped)
}

func TestImportReviewErrorCodes(t *testing.T) {
	err := NewIAError(ErrImportRowState, "当前行状态为 %s", ImportRowIgnored)
	require.Equal(t, "当前行状态为 ignored", err.Message)
	require.Equal(t, "导入行不存在", NewIAError(ErrImportRowNotFound).Message)
	require.Equal(t, "导入批次不存在", NewIAError(ErrImportBatchNotFound).Message)
	require.Equal(t, "fallback error", importRowErrorMessage(NewIAError(ErrInvalidParams, "fallback error")))
}
