package financehealth

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRebalanceTargetIssue(t *testing.T) {
	require.Equal(t, "未配置目标权重", rebalanceTargetIssue(0, 0))
	require.Contains(t, rebalanceTargetIssue(2, 90), "90.00%")
	require.Contains(t, rebalanceTargetIssue(2, 110), "110.00%")
	require.Empty(t, rebalanceTargetIssue(2, 100))
	require.Contains(t, rebalanceTargetIssue(3, 100.02), "100.02%")
}
