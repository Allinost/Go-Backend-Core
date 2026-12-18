package ia

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func readStatementFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "statements", name))
	require.NoError(t, err)
	return data
}

func TestSanitizedBrokerStatementFixturesParse(t *testing.T) {
	// 同花顺样式（UTF-8 BOM + 中文表头 + 非成交流水跳过）
	tonghuashun := append([]byte{0xEF, 0xBB, 0xBF}, readStatementFixture(t, "tonghuashun_sanitized.csv")...)
	text, err := StatementToCSV("tonghuashun_sanitized.csv", tonghuashun)
	require.NoError(t, err)
	rows, err := ParseStatementCSV(text)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, string(TradeBuy), rows[0].Type)
	require.Equal(t, "600000", rows[0].Code)
	require.InDelta(t, 5.1, rows[0].Fee, 1e-9)
	require.Equal(t, string(TradeSell), rows[2].Type)
	require.Equal(t, 200.0, rows[2].Shares)
	require.Equal(t, "2026-12-05", rows[2].Date.Format(dateLayout))

	// 中信样式（斜杠日期 + 确认日期 + 红利入账）
	citic := readStatementFixture(t, "citic_sanitized.csv")
	text, err = StatementToCSV("citic_sanitized.csv", citic)
	require.NoError(t, err)
	rows, err = ParseStatementCSV(text)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, string(TradeBuy), rows[0].Type)
	require.Equal(t, "2026-12-02", rows[0].Date.Format(dateLayout))
	require.Equal(t, "2026-12-03", rows[0].SettleDate)
	require.Equal(t, "stock", rows[0].AssetType)
	require.InDelta(t, 150000, rows[0].Amount, 1e-6)
	require.Equal(t, string(TradeDividendCash), rows[2].Type)
	require.InDelta(t, 400, rows[2].Amount, 1e-6)

	// 国金样式 TSV（制表符 + ETF 资产类型）
	tsv := readStatementFixture(t, "guojin_sanitized.tsv")
	text, err = StatementToCSV("guojin_sanitized.tsv", tsv)
	require.NoError(t, err)
	rows, err = ParseStatementCSV(text)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, string(TradeBuy), rows[0].Type)
	require.Equal(t, "510300", rows[0].Code)
	require.Equal(t, "etf", rows[0].AssetType)
	require.Equal(t, "CN-SH", rows[0].Market)
	require.Equal(t, string(TradeSell), rows[1].Type)
	require.InDelta(t, 300, rows[1].Shares, 1e-9)

	// GBK 编码导出兼容
	gbkText, err := simplifiedchinese.GBK.NewEncoder().Bytes(readStatementFixture(t, "tonghuashun_sanitized.csv"))
	require.NoError(t, err)
	text, err = StatementToCSV("tonghuashun_gbk.csv", gbkText)
	require.NoError(t, err)
	rows, err = ParseStatementCSV(text)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	require.Equal(t, "浦发银行", rows[0].Name)

	// 常见带单位/额外空格的表头也能映射
	unitHeader := "成交日期（元）,买卖方向,证券代码,证券名称,成交数量,成交均价,佣金(元),成交金额(元)\n" +
		"2026-12-11,买入,000001,平安银行,100,10.5,5.00,1050.00\n"
	rows, err = ParseStatementCSV(unitHeader)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.InDelta(t, 5, rows[0].Fee, 1e-9)
	require.InDelta(t, 1050, rows[0].Amount, 1e-6)
}

func TestSanitizedBrokerStatementsImportAndReconcilePostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "UATPROD-券商脱敏对账账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)

	fixtures := []struct {
		name    string
		file    string
		created int
	}{
		{"tonghuashun", "tonghuashun_sanitized.csv", 3},
		{"citic", "citic_sanitized.csv", 3},
		{"guojin", "guojin_sanitized.tsv", 2},
	}
	for _, f := range fixtures {
		csvText, terr := StatementToCSV(f.file, readStatementFixture(t, f.file))
		require.NoError(t, terr, f.name)
		req := &ImportTxReq{
			AccountID: acct.ID, CSV: csvText, AutoCreate: true, DefaultType: "stock",
			Filename: f.file, Actor: "tester",
		}
		res, ierr := svc.ImportTransactions(ctx, req)
		require.NoError(t, ierr, f.name)
		require.Equal(t, 0, res.Failed, f.name)
		require.Equal(t, 0, res.PendingReview, f.name)
		require.Equal(t, f.created, res.Created, f.name)

		// 再次导入同文件应全部判定重复，不产生重复交易/持仓
		again, ierr := svc.ImportTransactions(ctx, req)
		require.NoError(t, ierr, f.name)
		require.Equal(t, 0, again.Created, f.name)
		require.Equal(t, f.created, again.Duplicates, f.name)
		require.Equal(t, 0, again.Failed, f.name)
	}

	positions, err := svc.ListPositions(ctx, &ListPositionsReq{AccountID: acct.ID})
	require.NoError(t, err)
	sharesByCode := map[string]float64{}
	for _, pos := range positions {
		require.NotNil(t, pos.Asset)
		sharesByCode[pos.Asset.Code] = pos.Shares
	}
	require.InDelta(t, 1000, sharesByCode["600000"], 1e-6)
	require.InDelta(t, 300, sharesByCode["000001"], 1e-6)
	require.InDelta(t, 60, sharesByCode["600519"], 1e-6)
	require.InDelta(t, 700, sharesByCode["510300"], 1e-6)

	// 交易条数 = 8（银证转账已跳过），且卖出/红利流水均保持确认状态
	txs, _, total, err := svc.ListTransactions(ctx, &ListTransactionsReq{AccountID: acct.ID, Page: 1, PageSize: 50})
	require.NoError(t, err)
	require.Equal(t, 8, total)
	require.Len(t, txs, 8)
	for _, tx := range txs {
		require.Equal(t, string(TxStatusConfirmed), tx.Status)
	}

	// 安全回归：恶意 SQL/XSS 文本仅作为参数值落库与 JSON 响应，不改变表数据或注入脚本
	maliciousCSV := "成交日期,买卖标志,证券代码,证券名称,成交数量,成交均价,佣金,成交金额,备注\n" +
		"2026-12-12,证券买入,600036,<script>alert(1)</script>,100,35.5,5.00,3550.00,' OR 1=1 --\n"
	mal, err := svc.ImportTransactions(ctx, &ImportTxReq{
		AccountID: acct.ID, CSV: maliciousCSV, AutoCreate: true, DefaultType: "stock", Actor: "tester",
	})
	require.NoError(t, err)
	require.Equal(t, 1, mal.Created)
	require.Equal(t, 0, mal.Failed)
	var assetName string
	require.NoError(t, repo.queryRow(ctx, `SELECT name FROM zzz_ia_assets WHERE code = ? AND market = ?`, "600036", "CN-SH").Scan(&assetName))
	require.Equal(t, "<script>alert(1)</script>", assetName)
	var remark string
	require.NoError(t, repo.queryRow(ctx, `SELECT remark FROM zzz_ia_transactions WHERE account_id = ? ORDER BY id DESC LIMIT 1`, acct.ID).Scan(&remark))
	require.Equal(t, "' OR 1=1 --", remark)
	assets, _, totalAssets, err := svc.ListAssets(ctx, &ListAssetsReq{Page: 1, PageSize: 100})
	require.NoError(t, err)
	require.Equal(t, 5, totalAssets)
	_ = assets
	// JSON 编码对 HTML 标签安全转义
	payload, err := json.Marshal(Asset{Code: "600036", Name: assetName})
	require.NoError(t, err)
	require.NotContains(t, string(payload), "<script>")
	require.Contains(t, string(payload), `\u003cscript\u003e`)
}
