package ia

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIAAccountSubjectPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGService(t)
	var subjectID int64
	err := repo.db.QueryRowContext(ctx, `INSERT INTO zzz_fin_subject (name, subject_type) VALUES ('IA 测试主体', 'person') RETURNING id`).Scan(&subjectID)
	require.NoError(t, err)

	acct, err := svc.CreateAccount(ctx, &CreateAccountReq{Name: "主体投资账户", Type: "broker", Currency: "CNY", SubjectID: &subjectID})
	require.NoError(t, err)
	require.NotNil(t, acct.SubjectID)
	require.Equal(t, subjectID, *acct.SubjectID)

	list, _, total, err := svc.ListAccounts(ctx, &ListAccountsReq{Page: 1, PageSize: 20, SubjectID: &subjectID})
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, list, 1)

	zero := int64(0)
	updated, err := svc.UpdateAccount(ctx, acct.ID, &UpdateAccountReq{SubjectID: &zero})
	require.NoError(t, err)
	require.Nil(t, updated.SubjectID)

	invalid := int64(999999)
	_, err = svc.CreateAccount(ctx, &CreateAccountReq{Name: "非法主体账户", Type: "broker", SubjectID: &invalid})
	require.Error(t, err)
}
