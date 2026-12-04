package ia

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestImportTransactionsJSONPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "JSON 导入账户", Type: "broker", Currency: "CNY"})
	require.NoError(t, err)

	req := &ImportTxJSONReq{
		AccountID: acct.ID, AutoCreate: true,
		Transactions: []ImportTransactionItem{
			{
				TradeDate: time.Now().Format("2006-01-02"), TradeType: "buy",
				Code: "000001", Market: "CN-SZ", Name: "平安银行", AssetType: "stock",
				Shares: 100, Price: 10, Fee: 5, Remark: "openclaw",
			},
		},
	}
	res, err := svc.ImportTransactionsJSON(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 1, res.Created)
	require.Equal(t, 0, res.Failed)

	again, err := svc.ImportTransactionsJSON(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 0, again.Created)
	require.Equal(t, 1, again.Duplicates)
}
