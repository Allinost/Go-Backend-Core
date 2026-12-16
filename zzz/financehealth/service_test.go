package financehealth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type stubChecker struct {
	code      string
	category  string
	adminOnly bool
	findings  []Finding
}

func (s stubChecker) Code() string     { return s.code }
func (s stubChecker) Category() string { return s.category }
func (s stubChecker) AdminOnly() bool  { return s.adminOnly }
func (s stubChecker) Check(_ context.Context, _ *Repository, _ AccessScope) ([]Finding, error) {
	return s.findings, nil
}

func TestFinalizeFindingHashChangesWithData(t *testing.T) {
	first := &Finding{
		Code: "accounts.balance_mismatch", Severity: SeverityError, Category: CategoryAccounts,
		EntityType: "asset_account", EntityID: "1", Message: "余额不一致", Detail: "差额 1",
	}
	finalizeFinding(first)
	require.Contains(t, first.Key, "accounts.balance_mismatch:asset_account:1")
	require.Len(t, first.DataHash, 64)
	require.Len(t, first.ID, 16)

	same := *first
	finalizeFinding(&same)
	require.Equal(t, first.DataHash, same.DataHash)
	require.Equal(t, first.ID, same.ID)

	changed := *first
	changed.Detail = "差额 2"
	finalizeFinding(&changed)
	require.NotEqual(t, first.DataHash, changed.DataHash)
	require.NotEqual(t, first.ID, changed.ID)
}

func TestSummarizeFindingsCountsOpenSeverityOnly(t *testing.T) {
	items := []Finding{
		{Severity: SeverityCritical},
		{Severity: SeverityWarning},
		{Severity: SeverityError, Dismissed: true},
	}
	summary := summarizeFindings(items)
	require.Equal(t, 3, summary.Total)
	require.Equal(t, 2, summary.Open)
	require.Equal(t, 1, summary.Dismissed)
	require.Equal(t, 1, summary.Critical)
	require.Equal(t, 1, summary.Warning)
	require.Equal(t, 0, summary.Error)
}

func TestSortFindingsBySeverityCategoryCodeKey(t *testing.T) {
	items := []Finding{
		{Severity: SeverityInfo, Category: "b", Code: "x", Key: "1"},
		{Severity: SeverityWarning, Category: "fx", Code: "b", Key: "2"},
		{Severity: SeverityError, Category: "accounts", Code: "b", Key: "3"},
		{Severity: SeverityError, Category: "accounts", Code: "a", Key: "4"},
		{Severity: SeverityCritical, Category: "ledger", Code: "a", Key: "5"},
	}
	sortFindings(items)
	require.Equal(t, []string{"5", "4", "3", "2", "1"}, []string{
		items[0].Key, items[1].Key, items[2].Key, items[3].Key, items[4].Key,
	})
}

func TestRegisterCheckerRejectsDuplicateCode(t *testing.T) {
	svc := NewService(NewRepository(nil))
	err := svc.RegisterChecker(stubChecker{code: "ledger.journal_incomplete", category: CategoryLedger})
	var he *HealthError
	require.True(t, errors.As(err, &he))
	require.Equal(t, ErrInvalidRequest, he.Code)
	require.NoError(t, svc.RegisterChecker(stubChecker{code: "custom.demo", category: "custom"}))
	require.Contains(t, svc.CategoryList(), "custom")
}
