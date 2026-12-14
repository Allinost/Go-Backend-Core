package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBillSummaryJournalAndLegacyPostgres 验证账单同时汇总复式凭证与旧 ledger，
// 且分类金额向上汇总到父分类。
func TestBillSummaryJournalAndLegacyPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	parent, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: "expense", Name: "账单父分类"})
	require.NoError(t, err)
	child, err := svc.CreateCategory(ctx, &CreateCategoryReq{ParentID: &parent.ID, Kind: "expense", Name: "账单子分类"})
	require.NoError(t, err)
	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "账单银行", AccountType: AccountBankCard, Currency: "CNY"}, "tester")
	require.NoError(t, err)
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "账单费用", AccountType: AccountExpense, Currency: "CNY"}, "tester")
	require.NoError(t, err)

	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2026-12-14", Source: "manual", Vendor: "账单测试",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-100"},
			{AccountID: expense.ID, Amount: "100", CategoryID: &child.ID},
		},
	}, "tester")
	require.NoError(t, err)

	occurred := "2026-12-14"
	_, err = svc.CreateLedger(ctx, &CreateLedgerReq{
		AccountID: &bank.ID, EntryType: EntryExpense, CategoryID: &child.ID,
		Amount: 30, Currency: "CNY", OccurredAt: &occurred, Source: "legacy",
	})
	require.NoError(t, err)

	bill, err := svc.MonthlyBill(ctx, 2026, 12)
	require.NoError(t, err)
	require.InDelta(t, 130, bill.Expense, 1e-6)

	direct := map[string]float64{}
	for _, item := range bill.ByCategory {
		direct[item.Name] = item.Amount
	}
	require.InDelta(t, 130, direct["账单子分类"], 1e-6)

	rollup := map[string]float64{}
	for _, item := range bill.CategoryRollup {
		rollup[item.Name] = item.Amount
	}
	require.InDelta(t, 130, rollup["账单父分类"], 1e-6)
}
