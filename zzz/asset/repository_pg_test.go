package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

// newPGAssetService 在临时 schema 上应用全部 PG 迁移，返回资产模块 Service。
// 未设置 TEST_DATABASE_URL 时 testutil.OpenPG 会跳过测试。
func newPGAssetService(t *testing.T) (*Service, *Repository) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo
}

// TestRepositoryAssetPostgres 覆盖资产账户/条目/流水/总览/账单/快照，
// 并验证与投资分析账户的 UUID 关联（ia_account_id 为字符串）。
func TestRepositoryAssetPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	today := time.Now().Format("2006-01-02")

	iaAccountID := "14e5e75a-fd4e-4ee3-a059-f33d4ee0af3a"

	category, err := svc.CreateCategory(ctx, &CreateCategoryReq{Kind: CategoryStoredValue, Name: "储值卡"})
	require.NoError(t, err)
	require.NotZero(t, category.ID)

	balance := 12000.0
	account, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "工资卡", AccountType: AccountBankCard, Institution: "招商银行",
		Currency: "CNY", Balance: &balance, IAAccountID: &iaAccountID,
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, account.ID)
	require.NotNil(t, account.IAAccountID)
	require.Equal(t, iaAccountID, *account.IAAccountID)

	// 关联更新为另一个 ia 账户
	newIA := "b526dac7-46cf-422c-b129-bedc9f452313"
	updated, err := svc.UpdateAccount(ctx, account.ID, &UpdateAccountReq{IAAccountID: &newIA}, "tester")
	require.NoError(t, err)
	require.NotNil(t, updated.IAAccountID)
	require.Equal(t, newIA, *updated.IAAccountID)

	// 条目
	itemAmount := 1500.0
	itemBalance := 1500.0
	item, err := svc.CreateItem(ctx, &CreateItemReq{
		CategoryID: &category.ID, Name: "咖啡储值", ItemType: ItemStoredValue,
		AccountID: &account.ID, Amount: &itemAmount, Balance: &itemBalance,
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, item.ID)

	// 收支流水
	ledger, err := svc.CreateLedger(ctx, &CreateLedgerReq{
		AccountID: &account.ID, ItemID: &item.ID, EntryType: EntryExpense,
		CategoryID: &category.ID, Amount: 30, Currency: "CNY", OccurredAt: &today, Note: "咖啡",
	})
	require.NoError(t, err)
	require.NotZero(t, ledger.ID)

	entries, hasMore, total, err := svc.ListLedger(ctx, &ListLedgerReq{Page: 1, PageSize: 20, AccountID: account.ID})
	require.NoError(t, err)
	require.False(t, hasMore)
	require.Equal(t, 1, total)
	require.Len(t, entries, 1)

	// 总览
	overview, err := svc.Overview(ctx)
	require.NoError(t, err)
	require.NotNil(t, overview)
	require.GreaterOrEqual(t, overview.TotalAssets, 0.0)

	// 月度/年度账单
	now := time.Now()
	monthly, err := svc.MonthlyBill(ctx, now.Year(), int(now.Month()))
	require.NoError(t, err)
	require.NotNil(t, monthly)
	yearly, err := svc.YearlyBill(ctx, now.Year())
	require.NoError(t, err)
	require.NotNil(t, yearly)

	// 快照
	snap, err := svc.GenerateSnapshot(ctx, today)
	require.NoError(t, err)
	require.NotNil(t, snap)
	require.Equal(t, today, snap.SnapDate.Format("2006-01-02"))
}
