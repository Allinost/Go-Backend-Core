package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeleteAccountGuardsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "删除保护银行", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "删除保护费用", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)

	err = svc.DeleteAccount(ctx, expense.ID)
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrSystemAccount, ae.Code)

	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2026-12-14",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-10"},
			{AccountID: expense.ID, Amount: "10"},
		},
	}, "tester")
	require.NoError(t, err)
	err = svc.DeleteAccount(ctx, bank.ID)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrAccountHasPostings, ae.Code)

	parent, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "资金链主账户", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)
	_, err = svc.CreateAccount(ctx, &CreateAccountReq{Name: "资金链子账户", AccountType: AccountBankCard, LinkedAccountID: &parent.ID}, "tester")
	require.NoError(t, err)
	err = svc.DeleteAccount(ctx, parent.ID)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrAccountLinked, ae.Code)
}
