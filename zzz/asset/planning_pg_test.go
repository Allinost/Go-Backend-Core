package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBudgetAndRulePostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "预算测试银行卡", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "预算测试费用", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)
	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryExpense, Name: "餐饮"})
	require.NoError(t, err)

	periodKey := time.Now().Format("2006-01")
	budget, err := svc.CreateBudget(ctx, &CreateBudgetReq{
		Name: "餐饮月预算", PeriodType: BudgetPeriodMonth, PeriodKey: periodKey,
		Amount: "1000", CategoryID: &category.ID,
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, "1000.0000", budget.Amount)

	rule, err := svc.CreateCategoryRule(ctx, &CreateCategoryRuleReq{
		Name: "星巴克自动分类", CategoryID: category.ID, MatchField: RuleMatchVendor,
		Keyword: "星巴克", Mode: RuleModeAuto, Enabled: boolPtr(true),
	})
	require.NoError(t, err)
	require.Equal(t, RuleModeAuto, rule.Mode)

	// 自动规则应用：费用分录未填分类时，按商户自动归类。
	journal, err := svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: time.Now().Format("2006-01-02"),
		Vendor: "星巴克", Note: "咖啡",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-100"},
			{AccountID: expense.ID, Amount: "100"},
		},
	}, "tester")
	require.NoError(t, err)
	require.NotNil(t, journal.Postings[1].CategoryID)
	require.Equal(t, category.ID, *journal.Postings[1].CategoryID)

	progress, err := svc.BudgetProgress(ctx, &BudgetProgressReq{PeriodType: BudgetPeriodMonth, PeriodKey: periodKey})
	require.NoError(t, err)
	require.Len(t, progress, 1)
	require.Equal(t, "100.0000", progress[0].Spent)
	require.False(t, progress[0].Exceeded)

	// 第二笔支出让预算超支。
	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: time.Now().Format("2006-01-02"),
		Vendor: "星巴克",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-950"},
			{AccountID: expense.ID, Amount: "950"},
		},
	}, "tester")
	require.NoError(t, err)
	progress, err = svc.BudgetProgress(ctx, &BudgetProgressReq{PeriodType: BudgetPeriodMonth, PeriodKey: periodKey})
	require.NoError(t, err)
	require.Equal(t, "1050.0000", progress[0].Spent)
	require.True(t, progress[0].Exceeded)

	// dry_run 返回命中规则。
	matches, err := svc.DryRunCategoryRules(ctx, &RuleMatchInput{
		Vendor: "星巴克", EntryType: JournalTypeExpense, Amount: "50",
	})
	require.NoError(t, err)
	require.Len(t, matches, 1)

	// 手动应用规则到凭证。
	applied, err := svc.ApplyRulesToJournal(ctx, journal.ID)
	require.NoError(t, err)
	require.NotNil(t, applied.Postings[1].CategoryID)

	require.NoError(t, svc.DeleteCategoryRule(ctx, rule.ID))
	require.NoError(t, svc.DeleteBudget(ctx, budget.ID))
}

func boolPtr(v bool) *bool { return &v }
