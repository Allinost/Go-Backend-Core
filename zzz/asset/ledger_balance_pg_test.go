package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLedgerWritebackAndBatchPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "回写测试账户", AccountType: AccountBankCard, Currency: "CNY",
	}, "tester")
	require.NoError(t, err)
	// 初始余额 1000
	_, err = svc.UpdateAccount(ctx, acct.ID, &UpdateAccountReq{Balance: floatPtr(1000)}, "tester")
	require.NoError(t, err)

	// expense 30 => 余额 970
	ledger, err := svc.CreateLedger(ctx, &CreateLedgerReq{
		AccountID: &acct.ID, EntryType: EntryExpense, Amount: 30, Currency: "CNY", Source: "test", ExternalID: "exp-1",
	})
	require.NoError(t, err)
	got, err := svc.GetAccount(ctx, acct.ID)
	require.NoError(t, err)
	require.InDelta(t, 970, got.Balance, 1e-6)

	// 重复 external_id 幂等，不再扣余额
	dup, err := svc.CreateLedger(ctx, &CreateLedgerReq{
		AccountID: &acct.ID, EntryType: EntryExpense, Amount: 30, Currency: "CNY", Source: "test", ExternalID: "exp-1",
	})
	require.NoError(t, err)
	require.Equal(t, ledger.ID, dup.ID)
	got, _ = svc.GetAccount(ctx, acct.ID)
	require.InDelta(t, 970, got.Balance, 1e-6)

	// 更新为 income 20：先撤销 -30 再加 +20 => 1020
	entryType := EntryIncome
	amount := 20.0
	_, err = svc.UpdateLedger(ctx, ledger.ID, &UpdateLedgerReq{EntryType: &entryType, Amount: &amount})
	require.NoError(t, err)
	got, _ = svc.GetAccount(ctx, acct.ID)
	require.InDelta(t, 1020, got.Balance, 1e-6)

	// 批量：一条新收入 + 一条重复 external_id
	batch, err := svc.CreateLedgerBatch(ctx, &BatchCreateLedgerReq{
		Source: "test",
		Entries: []CreateLedgerReq{
			{AccountID: &acct.ID, EntryType: EntryIncome, Amount: 80, Currency: "CNY", ExternalID: "inc-2"},
			{AccountID: &acct.ID, EntryType: EntryExpense, Amount: 999, Currency: "CNY", ExternalID: "exp-1"},
		},
	})
	require.NoError(t, err)
	require.Equal(t, 2, batch.Total)
	require.Equal(t, 1, batch.Created)
	require.Equal(t, 1, batch.Duplicates)
	require.Equal(t, 0, batch.Failed)
	got, _ = svc.GetAccount(ctx, acct.ID)
	require.InDelta(t, 1100, got.Balance, 1e-6)

	// 删除 80 收入 => 1020
	for _, item := range batch.Items {
		if item.Status == "created" {
			require.NoError(t, svc.DeleteLedger(ctx, item.ID))
		}
	}
	got, _ = svc.GetAccount(ctx, acct.ID)
	require.InDelta(t, 1020, got.Balance, 1e-6)

	overview, err := svc.Overview(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, overview.TotalAssets, 1020.0)
}
