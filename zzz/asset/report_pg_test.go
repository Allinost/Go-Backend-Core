package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnnualReportAndArchivePostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	year := time.Now().Year()

	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "报表测试银行", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)
	expenseAcc, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "报表费用科目", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)
	revenueAcc, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "报表收入科目", AccountType: AccountRevenue}, "tester")
	require.NoError(t, err)
	incomeCat, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryIncome, Name: "工资"})
	require.NoError(t, err)
	expenseCat, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryExpense, Name: "餐饮"})
	require.NoError(t, err)

	occurred := time.Now().Format("2006-01-02")
	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeIncome, OccurredAt: occurred, CategoryID: &incomeCat.ID,
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "1000"},
			{AccountID: revenueAcc.ID, Amount: "-1000", CategoryID: &incomeCat.ID},
		},
	}, "tester")
	require.NoError(t, err)
	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: occurred, CategoryID: &expenseCat.ID,
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-200"},
			{AccountID: expenseAcc.ID, Amount: "200", CategoryID: &expenseCat.ID},
		},
	}, "tester")
	require.NoError(t, err)

	report, err := svc.AnnualReport(ctx, year, nil)
	require.NoError(t, err)
	require.Equal(t, "1000.0000", report.Income)
	require.Equal(t, "200.0000", report.Expense)
	require.Equal(t, "800.0000", report.Net)

	csv, err := svc.TaxExportCSV(ctx, year, nil)
	require.NoError(t, err)
	text := string(csv)
	require.Contains(t, text, "日期,类型,分类")
	require.Contains(t, text, "1000.0000")
	require.Contains(t, text, "200.0000")

	archive, err := svc.ArchiveAnnualReport(ctx, &ArchiveReportReq{Year: year}, "tester")
	require.NoError(t, err)
	require.NotZero(t, archive.ID)
	list, err := svc.ListArchives(ctx, year, nil)
	require.NoError(t, err)
	require.NotEmpty(t, list)
	require.Contains(t, string(list[0].Summary), "\"income\"")
}
