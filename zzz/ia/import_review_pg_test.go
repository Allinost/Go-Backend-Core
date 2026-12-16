package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImportReviewQueuePostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "导入复核账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	_, err = svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "600519", Name: "贵州茅台", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)

	csvText := `trade_date,trade_type,code,market,name,shares,price,fee
2026-08-01,buy,600519,CN-SH,贵州茅台,100,1500,5
2026-08-01,buy,600519,CN-SH,贵州茅台,100,1500,5
bad-date,buy,000001,CN-SZ,平安银行,100,10,0
2026-08-02,buy,000002,CN-SZ,万科A,100,10,0`
	res, err := svc.ImportTransactions(ctx, &ImportTxReq{
		AccountID: acct.ID, CSV: csvText, AutoCreate: false, Actor: "tester",
	})
	require.NoError(t, err)
	require.NotZero(t, res.BatchID)
	require.Equal(t, 4, res.TotalRows)
	require.Equal(t, 1, res.Created)
	require.Equal(t, 1, res.Duplicates)
	require.Equal(t, 2, res.Failed)
	require.Equal(t, 2, res.PendingReview)

	batch, err := svc.GetImportBatch(ctx, res.BatchID)
	require.NoError(t, err)
	require.Equal(t, ImportBatchPendingReview, batch.Status)
	require.Equal(t, 4, batch.TotalRows)
	require.Equal(t, 1, batch.ImportedRows)
	require.Equal(t, 1, batch.DuplicateRows)
	require.Equal(t, 2, batch.PendingReviewRows)

	batches, err := svc.ListImportBatches(ctx, &ListImportBatchesReq{AccountID: acct.ID, Status: ImportBatchPendingReview})
	require.NoError(t, err)
	require.Equal(t, 1, batches.Total)

	rows, err := svc.ListImportReviewRows(ctx, &ListImportReviewRowsReq{BatchID: res.BatchID})
	require.NoError(t, err)
	require.Equal(t, 2, rows.Total)
	require.Len(t, rows.Items, 2)
	require.Equal(t, ImportRowNeedsReview, rows.Items[0].Status)
	require.NotEmpty(t, rows.Items[0].Errors)
	require.NotEmpty(t, rows.Items[0].RawRow)

	var badDateRowID, missingAssetRowID int64
	for _, row := range rows.Items {
		if row.Parsed.TradeDate == "bad-date" {
			badDateRowID = row.ID
		} else {
			missingAssetRowID = row.ID
		}
	}
	require.NotZero(t, badDateRowID)
	require.NotZero(t, missingAssetRowID)

	// 修正日期后重导成功
	action, err := svc.ReimportImportRow(ctx, badDateRowID, &ImportTransactionItem{
		TradeDate: "2026-08-03", TradeType: "buy", Code: "600519", Market: "CN-SH",
		Name: "贵州茅台", Shares: 10, Price: 1500, Fee: 2,
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowConfirmed, action.Row.Status)
	require.NotZero(t, action.Row.TransactionID)
	require.Equal(t, 1, action.Batch.PendingReviewRows)
	require.Equal(t, 1, action.Batch.ConfirmedRows)

	// 缺标的行确认失败保持待复核，随后忽略
	_, err = svc.ConfirmImportRow(ctx, missingAssetRowID, "尝试确认", "tester")
	require.Error(t, err)
	failedRow, err := svc.GetImportReviewRow(ctx, missingAssetRowID)
	require.NoError(t, err)
	require.Equal(t, ImportRowNeedsReview, failedRow.Status)
	require.NotEmpty(t, failedRow.Errors)

	ignored, err := svc.IgnoreImportRow(ctx, missingAssetRowID, "标的不需要导入", "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowIgnored, ignored.Row.Status)
	require.Equal(t, ImportBatchCompleted, ignored.Batch.Status)
	require.Equal(t, 0, ignored.Batch.PendingReviewRows)
	require.Equal(t, 1, ignored.Batch.ConfirmedRows)
	require.Equal(t, 1, ignored.Batch.ImportedRows)
	require.Equal(t, 1, ignored.Batch.IgnoredRows)
}
