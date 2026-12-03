package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountAccessPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	subject, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "访问控制主体", SubjectType: SubjectTypePerson}, "tester")
	require.NoError(t, err)
	acc, err := svc.CreateAccount(ctx, &CreateAccountReq{
		Name: "访问控制账户", AccountType: AccountBankCard, SubjectID: &subject.ID,
	}, "tester")
	require.NoError(t, err)

	// 主体没有成员时保持兼容。
	ok, err := svc.CanReadAccount(ctx, acc.ID, 11, false)
	require.NoError(t, err)
	require.True(t, ok)

	_, err = svc.AddSubjectMember(ctx, subject.ID, &AddSubjectMemberReq{UserID: 10, Role: SubjectRoleViewer})
	require.NoError(t, err)
	ok, err = svc.CanReadAccount(ctx, acc.ID, 10, false)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = svc.CanWriteAccount(ctx, acc.ID, 10, false)
	require.NoError(t, err)
	require.False(t, ok)

	// 非成员不能再读。
	ok, err = svc.CanReadAccount(ctx, acc.ID, 11, false)
	require.NoError(t, err)
	require.False(t, ok)

	_, err = svc.AddSubjectMember(ctx, subject.ID, &AddSubjectMemberReq{UserID: 11, Role: SubjectRoleEditor})
	require.NoError(t, err)
	ok, err = svc.CanWriteAccount(ctx, acc.ID, 11, false)
	require.NoError(t, err)
	require.True(t, ok)

	// 共享主体成员只读。
	sharedSubject, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "共享查看主体", SubjectType: SubjectTypeFamily}, "tester")
	require.NoError(t, err)
	_, err = svc.AddSubjectMember(ctx, sharedSubject.ID, &AddSubjectMemberReq{UserID: 20, Role: SubjectRoleViewer})
	require.NoError(t, err)
	_, err = svc.AddAccountShare(ctx, acc.ID, &CreateAccountShareReq{SubjectID: sharedSubject.ID, Permission: SharePermissionRead})
	require.NoError(t, err)
	ok, err = svc.CanReadAccount(ctx, acc.ID, 20, false)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = svc.CanWriteAccount(ctx, acc.ID, 20, false)
	require.NoError(t, err)
	require.False(t, ok)

	// 管理员放行。
	ok, err = svc.CanWriteAccount(ctx, acc.ID, 999, true)
	require.NoError(t, err)
	require.True(t, ok)
}
