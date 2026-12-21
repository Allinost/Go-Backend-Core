package ia

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func newPGServiceWithSecondConn(t *testing.T, repo *Repository) (*Service, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	var schema string
	require.NoError(t, repo.queryRow(ctx, `SELECT current_schema()`).Scan(&schema))
	db, err := sql.Open("pgx", strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")))
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(ctx, fmt.Sprintf(`SET search_path TO "%s", public`, strings.ReplaceAll(schema, `"`, `""`)))
	require.NoError(t, err)
	return NewService(NewRepository(db)), db
}

func TestImportReviewAtomicConfirmAndDedupPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "复核原子性账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)
	asset, err := svc.CreateAsset(ctx, &CreateAssetReq{
		Code: "600519", Name: "贵州茅台", AssetType: "stock", Market: "CN-SH", Currency: "CNY",
	})
	require.NoError(t, err)

	batch, err := repo.CreateImportBatch(ctx, &ImportBatch{
		AccountID: acct.ID, Source: "csv", Status: ImportBatchPendingReview, CreatedBy: "tester",
	})
	require.NoError(t, err)
	lineNo := 0
	addRow := func(item ImportTransactionItem, status string) *ImportReviewRow {
		lineNo++
		row, err := repo.CreateImportRow(ctx, &ImportReviewRow{
			BatchID: batch.ID, LineNo: lineNo, Status: status, RawRow: map[string]any{},
			Parsed: item, Warnings: []string{}, Errors: []string{},
		})
		require.NoError(t, err)
		return row
	}
	dividend := func(amount float64) ImportTransactionItem {
		return ImportTransactionItem{
			TradeDate: "2026-08-01", TradeType: string(TradeDividendCash), Code: "600519",
			Market: "CN-SH", Name: "贵州茅台", AssetType: "stock", Amount: amount,
		}
	}
	countTxs := func(accountID, assetID, tradeType, day string) int {
		var n int
		require.NoError(t, repo.queryRow(ctx, `SELECT COUNT(*) FROM zzz_ia_transactions
			WHERE account_id = ? AND asset_id = ? AND trade_type = ? AND trade_at::date = ?::date`,
			accountID, assetID, tradeType, day).Scan(&n))
		return n
	}

	// 同账户同标的同日两笔不同金额现金股息不应被误判重复
	row100 := addRow(dividend(100), ImportRowNeedsReview)
	act1, err := svc.ConfirmImportRow(ctx, row100.ID, "确认第一笔股息", "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowConfirmed, act1.Row.Status)
	require.NotZero(t, act1.Row.TransactionID)

	row200 := addRow(dividend(200), ImportRowNeedsReview)
	act2, err := svc.ConfirmImportRow(ctx, row200.ID, "确认第二笔股息", "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowConfirmed, act2.Row.Status)
	require.NotZero(t, act2.Row.TransactionID)
	require.NotEqual(t, act1.Row.TransactionID, act2.Row.TransactionID)

	// 同金额同日期才判定重复，且不新增流水
	row100Dup := addRow(dividend(100), ImportRowNeedsReview)
	dupAct, err := svc.ConfirmImportRow(ctx, row100Dup.ID, "", "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowDuplicate, dupAct.Row.Status)
	require.Zero(t, dupAct.Row.TransactionID)
	require.NotEmpty(t, dupAct.Row.Warnings)
	require.Contains(t, strings.Join(dupAct.Row.Warnings, "；"), "金额")
	require.Equal(t, 2, countTxs(acct.ID, asset.ID, string(TradeDividendCash), "2026-08-01"))

	// 已确认行再次确认保持幂等
	idem, err := svc.ConfirmImportRow(ctx, row100.ID, "", "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowConfirmed, idem.Row.Status)
	require.Equal(t, act1.Row.TransactionID, idem.Row.TransactionID)
	require.Equal(t, 2, countTxs(acct.ID, asset.ID, string(TradeDividendCash), "2026-08-01"))

	// 修正重导也走同一事务：坏行修正为股息后成功入账
	badRow := addRow(ImportTransactionItem{
		TradeDate: "bad-date", TradeType: string(TradeDividendCash), Code: "600519", Market: "CN-SH",
		Name: "贵州茅台", AssetType: "stock", Amount: 300,
	}, ImportRowNeedsReview)
	reimported, err := svc.ReimportImportRow(ctx, badRow.ID, &ImportTransactionItem{
		TradeDate: "2026-08-01", TradeType: string(TradeDividendCash), Code: "600519",
		Market: "CN-SH", Name: "贵州茅台", AssetType: "stock", Amount: 300,
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, ImportRowConfirmed, reimported.Row.Status)
	require.NotZero(t, reimported.Row.TransactionID)
	require.Equal(t, 3, countTxs(acct.ID, asset.ID, string(TradeDividendCash), "2026-08-01"))

	// 并发确认同一行：仅产生一笔交易
	svc2, _ := newPGServiceWithSecondConn(t, repo)
	concurrentRow := addRow(ImportTransactionItem{
		TradeDate: "2026-09-01", TradeType: string(TradeBuy), Code: "600519", Market: "CN-SH",
		Name: "贵州茅台", AssetType: "stock", Shares: 10, Price: 100,
	}, ImportRowNeedsReview)
	start := make(chan struct{})
	results := make([]*ImportReviewActionResp, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		results[0], errs[0] = svc.ConfirmImportRow(ctx, concurrentRow.ID, "", "tester")
	}()
	go func() {
		defer wg.Done()
		<-start
		results[1], errs[1] = svc2.ConfirmImportRow(ctx, concurrentRow.ID, "", "tester")
	}()
	close(start)
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Equal(t, ImportRowConfirmed, results[0].Row.Status)
	require.Equal(t, ImportRowConfirmed, results[1].Row.Status)
	require.Equal(t, results[0].Row.TransactionID, results[1].Row.TransactionID)
	require.Equal(t, 1, countTxs(acct.ID, asset.ID, string(TradeBuy), "2026-09-01"))

	// 并发确认不同导入行的同一交易元组：事务内查重键串行化，仅入账一次
	batch2, err := repo.CreateImportBatch(ctx, &ImportBatch{
		AccountID: acct.ID, Source: "csv", Status: ImportBatchPendingReview, CreatedBy: "tester",
	})
	require.NoError(t, err)
	batch3, err := repo.CreateImportBatch(ctx, &ImportBatch{
		AccountID: acct.ID, Source: "csv", Status: ImportBatchPendingReview, CreatedBy: "tester",
	})
	require.NoError(t, err)
	item := ImportTransactionItem{
		TradeDate: "2026-09-02", TradeType: string(TradeBuy), Code: "600519", Market: "CN-SH",
		Name: "贵州茅台", AssetType: "stock", Shares: 5, Price: 200,
	}
	rowA, err := repo.CreateImportRow(ctx, &ImportReviewRow{
		BatchID: batch2.ID, LineNo: 1, Status: ImportRowNeedsReview, RawRow: map[string]any{},
		Parsed: item, Warnings: []string{}, Errors: []string{},
	})
	require.NoError(t, err)
	rowB, err := repo.CreateImportRow(ctx, &ImportReviewRow{
		BatchID: batch3.ID, LineNo: 1, Status: ImportRowNeedsReview, RawRow: map[string]any{},
		Parsed: item, Warnings: []string{}, Errors: []string{},
	})
	require.NoError(t, err)
	start2 := make(chan struct{})
	results2 := make([]*ImportReviewActionResp, 2)
	errs2 := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start2
		results2[0], errs2[0] = svc.ConfirmImportRow(ctx, rowA.ID, "", "tester")
	}()
	go func() {
		defer wg.Done()
		<-start2
		results2[1], errs2[1] = svc2.ConfirmImportRow(ctx, rowB.ID, "", "tester")
	}()
	close(start2)
	wg.Wait()
	require.NoError(t, errs2[0])
	require.NoError(t, errs2[1])
	statuses := []string{results2[0].Row.Status, results2[1].Row.Status}
	require.ElementsMatch(t, []string{ImportRowConfirmed, ImportRowDuplicate}, statuses)
	require.Equal(t, 1, countTxs(acct.ID, asset.ID, string(TradeBuy), "2026-09-02"))
}
