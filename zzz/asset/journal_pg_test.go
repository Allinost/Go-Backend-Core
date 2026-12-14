package asset

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/migrate"
)

func TestJournalPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	bank, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "记账测试银行卡", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "记账测试费用科目", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)
	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryExpense, Name: "记账测试分类"})
	require.NoError(t, err)

	occurred := "2027-01-02"
	journal, err := svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType:  JournalTypeExpense,
		OccurredAt: occurred,
		CategoryID: &category.ID,
		Source:     "manual",
		ExternalID: "test-expense-1",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-100", Currency: "CNY"},
			{AccountID: expense.ID, Amount: "100", Currency: "CNY", CategoryID: &category.ID},
		},
	}, "tester")
	require.NoError(t, err)
	require.Len(t, journal.Postings, 2)
	require.Equal(t, "-100.0000", journal.Postings[0].Amount)
	require.Equal(t, "100.0000", journal.Postings[1].Amount)

	// 幂等：重复 external_id 返回同一张凭证，不再更新余额。
	again, err := svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: occurred, Source: "manual", ExternalID: "test-expense-1",
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-100"},
			{AccountID: expense.ID, Amount: "100"},
		},
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, journal.ID, again.ID)
	listed, _, _, err := svc.ListJournals(ctx, &ListJournalsReq{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.NotEmpty(t, listed)
	require.NotEmpty(t, listed[0].Postings, "凭证列表必须包含分录")

	gotBank, err := svc.GetAccount(ctx, bank.ID)
	require.NoError(t, err)
	require.InDelta(t, -100, gotBank.Balance, 1e-9)
	gotExpense, err := svc.GetAccount(ctx, expense.ID)
	require.NoError(t, err)
	require.InDelta(t, 100, gotExpense.Balance, 1e-9)

	// 不平衡凭证拒绝。
	_, err = svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense,
		Postings: []PostingReq{
			{AccountID: bank.ID, Amount: "-100"},
			{AccountID: expense.ID, Amount: "99"},
		},
	}, "tester")
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrJournalUnbalanced, ae.Code)

	// 转账。
	cash, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "记账测试现金", AccountType: AccountCash}, "tester")
	require.NoError(t, err)
	transfer, err := svc.CreateTransfer(ctx, &CreateTransferReq{
		FromAccount: bank.ID, ToAccount: cash.ID, Amount: "30", OccurredAt: occurred, ExternalID: "test-transfer-1",
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, JournalTypeTransfer, transfer.EntryType)
	gotBank, _ = svc.GetAccount(ctx, bank.ID)
	gotCash, _ := svc.GetAccount(ctx, cash.ID)
	require.InDelta(t, -130, gotBank.Balance, 1e-9)
	require.InDelta(t, 30, gotCash.Balance, 1e-9)

	// 退款冲销。
	refund, err := svc.CreateRefund(ctx, journal.ID, &RefundReq{}, "tester")
	require.NoError(t, err)
	require.Equal(t, JournalTypeRefund, refund.EntryType)
	gotBank, _ = svc.GetAccount(ctx, bank.ID)
	gotExpense, _ = svc.GetAccount(ctx, expense.ID)
	require.InDelta(t, -30, gotBank.Balance, 1e-9)
	require.InDelta(t, 0, gotExpense.Balance, 1e-9)

	// 回收站：删除后恢复。
	require.NoError(t, svc.TrashJournal(ctx, journal.ID, "tester", "测试删除"))
	_, err = svc.GetJournal(ctx, journal.ID)
	require.Error(t, err)
	trash, err := svc.ListTrash(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, trash)
	restored, err := svc.RestoreJournal(ctx, trash[0].ID)
	require.NoError(t, err)
	require.Equal(t, journal.ID, restored.ID)

	// 对账：全部分录写入后应无差异。
	rows, err := svc.JournalReconciliation(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)

	// 榜单聚合。
	bill, err := svc.MonthlyJournalBill(ctx, 2027, 1)
	require.NoError(t, err)
	require.Equal(t, "100.0000", bill.Expense)
	require.Len(t, bill.Rows, 1)
}

func TestJournalUsdAndOpeningPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	cny, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "期初人民币", AccountType: AccountBankCard, Currency: "CNY", Balance: floatPtr(1000)}, "tester")
	require.NoError(t, err)
	usd, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "期初美元", AccountType: AccountBankCard, Currency: "USD", Balance: floatPtr(100)}, "tester")
	require.NoError(t, err)

	// 缺 USD 汇率时 022 必须失败。
	err = applySQLFile(t, svc, "022_fin_opening.sql")
	require.Error(t, err)
	require.Contains(t, strings.ToLower(err.Error()), "汇率")

	require.NoError(t, svc.UpsertFxRate(ctx, &UpsertFxRateReq{Currency: "USD", RateToCNY: 7.2, RateDate: "2027-01-01"}))
	require.NoError(t, applySQLFile(t, svc, "022_fin_opening.sql"))

	// 账户余额未被迁移改动，且已生成期初记录。
	gotCNY, _ := svc.GetAccount(ctx, cny.ID)
	gotUSD, _ := svc.GetAccount(ctx, usd.ID)
	require.InDelta(t, 1000, gotCNY.Balance, 1e-9)
	require.InDelta(t, 100, gotUSD.Balance, 1e-9)

	rows, err := svc.JournalReconciliation(ctx)
	require.NoError(t, err)
	require.Empty(t, rows)

	// 美元凭证：自动按 2027-01-01 汇率折算。
	expense, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "美元费用科目", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)
	journal, err := svc.CreateJournal(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2027-01-02",
		Postings: []PostingReq{
			{AccountID: usd.ID, Amount: "-10", Currency: "USD"},
			{AccountID: expense.ID, Amount: "72", Currency: "CNY"},
		},
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, "-72.0000", journal.Postings[0].AmountCNY)
	require.Equal(t, "72.0000", journal.Postings[1].AmountCNY)
}

func floatPtr(v float64) *float64 { return &v }

func applySQLFile(t *testing.T, svc *Service, name string) error {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	path := filepath.Join(filepath.Dir(file), "..", "..", "migrations", "postgres", name)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, stmt := range migrate.SplitSQL(string(content)) {
		if _, err := svc.repo.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}
