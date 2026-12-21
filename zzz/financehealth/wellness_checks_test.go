package financehealth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWellnessProfileScopeFilter(t *testing.T) {
	cond, args := wellnessProfileScopeFilter("p", AccessScope{All: true})
	require.Equal(t, "TRUE", cond)
	require.Empty(t, args)

	cond, args = wellnessProfileScopeFilter("p", AccessScope{UserID: 7})
	require.Contains(t, cond, "p.owner_user_id = ?")
	require.Contains(t, cond, "p.subject_id IS NOT NULL")
	require.Len(t, args, 3)
	require.Equal(t, int64(7), args[0])
}

func TestWellnessIncompleteIssues(t *testing.T) {
	require.Len(t, wellnessIncompleteIssues(0, 0), 2)
	require.Len(t, wellnessIncompleteIssues(1, 0), 1)
	require.Len(t, wellnessIncompleteIssues(0, 1), 1)
	require.Empty(t, wellnessIncompleteIssues(1, 1))
}

func TestWellnessBudgetIssues(t *testing.T) {
	require.Empty(t, wellnessBudgetIssues("user_confirmed", false))
	require.Len(t, wellnessBudgetIssues("estimated", false), 1)
	require.Len(t, wellnessBudgetIssues("user_confirmed", true), 1)
	require.Len(t, wellnessBudgetIssues("unverified", true), 2)
}

func TestWellnessInsuranceGap(t *testing.T) {
	require.True(t, wellnessInsuranceGap(0, false))
	require.True(t, wellnessInsuranceGap(1, false))
	require.True(t, wellnessInsuranceGap(0, true))
	require.False(t, wellnessInsuranceGap(1, true))
}
