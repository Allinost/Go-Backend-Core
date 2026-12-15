package asset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSubjectParentZeroPostgres 验证前端提交 parent_id=0 表示根主体，而不是非法父主体。
func TestSubjectParentZeroPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGAssetService(t)

	zero := int64(0)
	root, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "零父主体", SubjectType: SubjectTypePerson, ParentID: &zero}, "tester")
	require.NoError(t, err)
	require.Nil(t, root.ParentID)

	parent, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "父主体", SubjectType: SubjectTypePerson}, "tester")
	require.NoError(t, err)
	child, err := svc.CreateSubject(ctx, &CreateSubjectReq{Name: "子主体", SubjectType: SubjectTypePerson, ParentID: &parent.ID}, "tester")
	require.NoError(t, err)
	require.NotNil(t, child.ParentID)

	updated, err := svc.UpdateSubject(ctx, child.ID, &UpdateSubjectReq{ParentID: &zero}, "tester")
	require.NoError(t, err)
	require.Nil(t, updated.ParentID)
}
