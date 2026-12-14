package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDeleteCategoryReferencedPostgres 验证被凭证/预算/规则引用的分类不能删除。
func TestDeleteCategoryReferencedPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: "expense", Name: "被引用分类"})
	require.NoError(t, err)
	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "分类保护银行", AccountType: AccountBankCard, Currency: "CNY"}, "tester")
	require.NoError(t, err)
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "分类保护费用", AccountType: AccountExpense, Currency: "CNY"}, "tester")
	require.NoError(t, err)

	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2026-12-14", Source: "manual",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-10"},
			{AccountID: expense.ID, Amount: "10", CategoryID: &category.ID},
		},
	}, "tester")
	require.NoError(t, err)

	err = svc.DeleteCategory(ctx, category.ID)
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrParam, ae.Code)

	_, err = svc.CreateBudget(ctx, &CreateBudgetReq{
		Name: "分类保护预算", PeriodType: "month", PeriodKey: "2026-12", Amount: "100", CategoryID: &category.ID,
	}, "tester")
	require.NoError(t, err)
	_, err = svc.CreateCategoryRule(ctx, &CreateCategoryRuleReq{
		Name: "分类保护规则", CategoryID: category.ID, Keyword: "保护", Mode: RuleModeAuto,
	})
	require.NoError(t, err)
	require.Error(t, svc.DeleteCategory(ctx, category.ID))
}
