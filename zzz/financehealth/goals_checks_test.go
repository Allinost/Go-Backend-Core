package financehealth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGoalScopeFilter(t *testing.T) {
	cond, args := goalScopeFilter("g", AccessScope{All: true})
	require.Equal(t, "TRUE", cond)
	require.Empty(t, args)

	cond, args = goalScopeFilter("g", AccessScope{UserID: 7})
	require.Contains(t, cond, "g.owner_user_id = ?")
	require.Contains(t, cond, "zzz_fin_subject_member")
	require.Equal(t, []any{int64(7), int64(7), int64(7)}, args)
}

func TestGoalOverdueMessage(t *testing.T) {
	require.Equal(t, "已逾期 1 天", goalOverdueMessage(1))
	require.Equal(t, "已逾期 30 天", goalOverdueMessage(30))
}
