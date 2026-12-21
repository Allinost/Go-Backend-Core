package asset

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/action"
)

func TestJournalAndLedgerAccountScopePostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	subjectA, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "隔离主体A", SubjectType: SubjectTypePerson}, "tester")
	require.NoError(t, err)
	for _, member := range []struct {
		userID int64
		role   string
	}{
		{101, SubjectRoleOwner},
		{102, SubjectRoleEditor},
		{103, SubjectRoleViewer},
	} {
		_, err = svc.AddSubjectMember(ctx, subjectA.ID, &AddSubjectMemberReq{UserID: member.userID, Role: member.role})
		require.NoError(t, err)
	}
	accountA, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "主体A银行卡", AccountType: AccountBankCard, Currency: "CNY", SubjectID: &subjectA.ID,
	}, "tester")
	require.NoError(t, err)

	subjectB, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "隔离主体B", SubjectType: SubjectTypePerson}, "tester")
	require.NoError(t, err)
	_, err = svc.AddSubjectMember(ctx, subjectB.ID, &AddSubjectMemberReq{UserID: 104, Role: SubjectRoleOwner})
	require.NoError(t, err)
	accountB, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "主体B银行卡", AccountType: AccountBankCard, Currency: "CNY", SubjectID: &subjectB.ID,
	}, "tester")
	require.NoError(t, err)

	expenseAccount, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "费用科目", AccountType: AccountExpense}, "tester")
	require.NoError(t, err)
	legacyAccount, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "无主体历史账户", AccountType: AccountBankCard}, "tester")
	require.NoError(t, err)

	editorScope := AccessScope{UserID: 102}
	viewerScope := AccessScope{UserID: 103}
	outsiderScope := AccessScope{UserID: 104}
	adminScope := AccessScope{UserID: 1, All: true}

	// 非管理员不能操作他人主体账户的流水；主体成员 editor 可以，viewer 只读。
	outsiderLedger := &CreateLedgerReq{AccountID: &accountA.ID, EntryType: EntryExpense, Amount: 10, Currency: "CNY", Source: "scope-test", ExternalID: "outsider-denied"}
	_, err = svc.CreateLedgerScoped(ctx, outsiderLedger, outsiderScope)
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	_, err = svc.CreateLedgerScoped(ctx, outsiderLedger, viewerScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	editorLedger, err := svc.CreateLedgerScoped(ctx, &CreateLedgerReq{
		AccountID: &accountA.ID, EntryType: EntryExpense, Amount: 20, Currency: "CNY", Source: "scope-test", ExternalID: "editor-ok",
	}, editorScope)
	require.NoError(t, err)
	_, err = svc.GetLedgerScoped(ctx, editorLedger.ID, outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)
	gotViewer, err := svc.GetLedgerScoped(ctx, editorLedger.ID, viewerScope)
	require.NoError(t, err)
	require.Equal(t, editorLedger.ID, gotViewer.ID)

	// 更新/删除他人主体流水被拒绝；查出列表也只返回可读账户的流水。
	newAmount := 99.0
	_, err = svc.UpdateLedgerScoped(ctx, editorLedger.ID, &UpdateLedgerReq{Amount: &newAmount}, outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)
	err = svc.DeleteLedgerScoped(ctx, editorLedger.ID, viewerScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	outsiderLedgerCreated, err := svc.CreateLedgerScoped(ctx, &CreateLedgerReq{
		AccountID: &accountB.ID, EntryType: EntryExpense, Amount: 5, Currency: "CNY", Source: "scope-test", ExternalID: "outsider-own",
	}, outsiderScope)
	require.NoError(t, err)
	outsiderList, _, total, err := svc.ListLedgerScoped(ctx, &ListLedgerReq{Page: 1, PageSize: 20}, outsiderScope)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, outsiderList, 1)
	require.Equal(t, outsiderLedgerCreated.ID, outsiderList[0].ID)
	adminList, _, adminTotal, err := svc.ListLedgerScoped(ctx, &ListLedgerReq{Page: 1, PageSize: 20}, adminScope)
	require.NoError(t, err)
	require.GreaterOrEqual(t, adminTotal, 2)
	require.GreaterOrEqual(t, len(adminList), 2)

	// 批量导入逐行校验，他人账户行失败且不写余额。
	batch, err := svc.CreateLedgerBatchScoped(ctx, &BatchCreateLedgerReq{
		Source: "scope-test",
		Entries: []CreateLedgerReq{
			{AccountID: &accountA.ID, EntryType: EntryExpense, Amount: 7, Currency: "CNY", ExternalID: "batch-denied"},
			{AccountID: &accountB.ID, EntryType: EntryExpense, Amount: 8, Currency: "CNY", ExternalID: "batch-own"},
		},
	}, outsiderScope)
	require.NoError(t, err)
	require.Equal(t, 1, batch.Failed)
	require.Equal(t, 1, batch.Created)

	// 历史无主体账户保持兼容，非管理员可读写。
	legacyLedger, err := svc.CreateLedgerScoped(ctx, &CreateLedgerReq{
		AccountID: &legacyAccount.ID, EntryType: EntryExpense, Amount: 1, Currency: "CNY", Source: "scope-test", ExternalID: "legacy-ok",
	}, outsiderScope)
	require.NoError(t, err)
	_, err = svc.GetLedgerScoped(ctx, legacyLedger.ID, AccessScope{UserID: 999})
	require.NoError(t, err)

	// 复式凭证：非管理员不能用他人主体账户创建凭证/转账/退款/删除。
	_, err = svc.CreateJournalScoped(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2027-02-01", Source: "scope-test", ExternalID: "journal-denied",
		Postings: []PostingReq{
			{AccountID: accountA.ID, Amount: "-10", Currency: "CNY"},
			{AccountID: expenseAccount.ID, Amount: "10", Currency: "CNY"},
		},
	}, "openclaw", outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	journal, err := svc.CreateJournalScoped(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2027-02-01", Source: "scope-test", ExternalID: "journal-editor",
		Postings: []PostingReq{
			{AccountID: accountA.ID, Amount: "-10", Currency: "CNY"},
			{AccountID: expenseAccount.ID, Amount: "10", Currency: "CNY"},
		},
	}, "editor", editorScope)
	require.NoError(t, err)

	_, err = svc.GetJournalScoped(ctx, journal.ID, outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)
	gotJournalViewer, err := svc.GetJournalScoped(ctx, journal.ID, viewerScope)
	require.NoError(t, err)
	require.Equal(t, journal.ID, gotJournalViewer.ID)

	outsiderJournals, _, outsiderJournalTotal, err := svc.ListJournalsScoped(ctx, &ListJournalsReq{Page: 1, PageSize: 20}, outsiderScope)
	require.NoError(t, err)
	require.Equal(t, 0, outsiderJournalTotal)
	require.Empty(t, outsiderJournals)
	editorJournals, _, editorJournalTotal, err := svc.ListJournalsScoped(ctx, &ListJournalsReq{Page: 1, PageSize: 20}, editorScope)
	require.NoError(t, err)
	require.Equal(t, 1, editorJournalTotal)
	require.Len(t, editorJournals, 1)
	require.Equal(t, journal.ID, editorJournals[0].ID)

	_, err = svc.CreateTransferScoped(ctx, &CreateTransferReq{
		FromAccount: accountA.ID, ToAccount: accountB.ID, Amount: "5", OccurredAt: "2027-02-01", ExternalID: "transfer-denied",
	}, "outsider", outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	// 外部幂等键命中他人凭证时也不能越权返回。
	_, err = svc.CreateJournalScoped(ctx, &CreateJournalReq{
		EntryType: JournalTypeExpense, OccurredAt: "2027-02-01", Source: "scope-test", ExternalID: "journal-editor",
		Postings: []PostingReq{
			{AccountID: accountA.ID, Amount: "-10", Currency: "CNY"},
			{AccountID: expenseAccount.ID, Amount: "10", Currency: "CNY"},
		},
	}, "outsider", outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	_, err = svc.CreateRefundScoped(ctx, journal.ID, &RefundReq{}, "outsider", outsiderScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)
	err = svc.TrashJournalScoped(ctx, journal.ID, "viewer", "denied", viewerScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)

	// 回收站按写权限恢复，非管理员看不到他人凭证。
	require.NoError(t, svc.TrashJournalScoped(ctx, journal.ID, "editor", "scope test", editorScope))
	trashOutsider, err := svc.ListTrashScoped(ctx, outsiderScope)
	require.NoError(t, err)
	require.Empty(t, trashOutsider)
	trashEditor, err := svc.ListTrashScoped(ctx, editorScope)
	require.NoError(t, err)
	require.Len(t, trashEditor, 1)
	_, err = svc.RestoreJournalScoped(ctx, trashEditor[0].ID, viewerScope)
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrForbidden, ae.Code)
	restored, err := svc.RestoreJournalScoped(ctx, trashEditor[0].ID, editorScope)
	require.NoError(t, err)
	require.Equal(t, journal.ID, restored.ID)

	// 管理员/受信任 All 范围保持全量能力（MCP 管理员行为）。
	_, err = svc.CreateTransferScoped(ctx, &CreateTransferReq{
		FromAccount: accountA.ID, ToAccount: accountB.ID, Amount: "5", OccurredAt: "2027-02-01", ExternalID: "transfer-admin",
	}, "admin", adminScope)
	require.NoError(t, err)
	allJournals, _, allJournalTotal, err := svc.ListJournalsScoped(ctx, &ListJournalsReq{Page: 1, PageSize: 20}, adminScope)
	require.NoError(t, err)
	require.GreaterOrEqual(t, allJournalTotal, 2)
	require.NotEmpty(t, allJournals)
}

func TestAssetActionScopeKeepsMCPAdminAll(t *testing.T) {
	require.Equal(t, AccessScope{UserID: 1, All: true}, assetActionScope(action.Request{UserID: 1, Admin: true}))
	require.Equal(t, AccessScope{UserID: 2, All: false}, assetActionScope(action.Request{UserID: 2}))
}

func TestJournalBillRowsScopedNoAccountsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	now := time.Now()
	rows, err := svc.repo.JournalBillRowsScoped(ctx, now.AddDate(0, -1, 0), now.AddDate(0, 0, 1), nil, true)
	require.NoError(t, err)
	require.Empty(t, rows)
}
