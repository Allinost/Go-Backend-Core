package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountEnrichmentPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)
	subject, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "账户增强测试主体", SubjectType: SubjectTypePerson}, "tester")
	require.NoError(t, err)

	includeInStats := false
	acc, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "家庭联名卡", AccountType: AccountBankCard, Currency: "CNY",
		SubjectID: &subject.ID, Ownership: OwnershipJoint, IncludeInStats: &includeInStats,
		ShareScope: ShareScopeHousehold, BillCurrency: "USD",
	}, "tester")
	require.NoError(t, err)
	require.NotNil(t, acc.SubjectID)
	require.Equal(t, subject.ID, *acc.SubjectID)
	require.Equal(t, OwnershipJoint, acc.Ownership)
	require.False(t, acc.IncludeInStats)
	require.Equal(t, ShareScopeHousehold, acc.ShareScope)
	require.Equal(t, "USD", acc.BillCurrency)

	child, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "资金链子账户", AccountType: AccountBankCard, LinkedAccountID: &acc.ID,
	}, "tester")
	require.NoError(t, err)
	require.NotNil(t, child.LinkedAccountID)
	require.Equal(t, acc.ID, *child.LinkedAccountID)
	require.Equal(t, "CNY", child.BillCurrency)

	// 形成环必须拒绝。
	_, err = svc.UpdateAccount(ctx, acc.ID, &UpdateAccountReq{LinkedAccountID: &child.ID}, "tester")
	require.Error(t, err)
	var ae *AssetError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, ErrLinkedAccountCycle, ae.Code)

	// 前端可能用 0 表示不归属/不关联，创建时必须转换为 NULL 而不是写入外键 0。
	zero := int64(0)
	standalone, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "无主体账户", AccountType: AccountBankCard, SubjectID: &zero, LinkedAccountID: &zero,
	}, "tester")
	require.NoError(t, err)
	require.Nil(t, standalone.SubjectID)
	require.Nil(t, standalone.LinkedAccountID)

	// 更新字段并清除主体。
	newOwnership := OwnershipManaged
	newScope := ShareScopeCustom
	updated, err := svc.UpdateAccount(ctx, acc.ID, &UpdateAccountReq{
		Ownership: &newOwnership, ShareScope: &newScope, SubjectID: &zero,
	}, "tester")
	require.NoError(t, err)
	require.Nil(t, updated.SubjectID)
	require.Equal(t, OwnershipManaged, updated.Ownership)
	require.Equal(t, ShareScopeCustom, updated.ShareScope)
}
