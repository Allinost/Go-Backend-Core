package observability

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
	"github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/zzz/financehealth"
)

func TestSnapshotDegradedLogic(t *testing.T) {
	base := &Snapshot{FinanceHealth: FinanceHealthSnapshot{Available: true}}
	require.False(t, isSnapshotDegraded(base))

	withCritical := &Snapshot{FinanceHealth: FinanceHealthSnapshot{
		Available: true, Summary: FinanceHealthSummary{Critical: 1},
	}}
	require.True(t, isSnapshotDegraded(withCritical))

	withBackupFail := &Snapshot{
		FinanceHealth: FinanceHealthSnapshot{Available: true},
		Backups:       BackupSnapshot{RecentFailed: []FailedBackupJob{{ID: 1}}},
	}
	require.True(t, isSnapshotDegraded(withBackupFail))

	withSchedulerFail := &Snapshot{
		FinanceHealth: FinanceHealthSnapshot{Available: true},
		Scheduler:     SchedulerSnapshot{LogsFailed: 1},
	}
	require.True(t, isSnapshotDegraded(withSchedulerFail))

	warningOnly := &Snapshot{FinanceHealth: FinanceHealthSnapshot{
		Available: true, Summary: FinanceHealthSummary{Warning: 3},
	}}
	require.False(t, isSnapshotDegraded(warningOnly))
}

func TestAlertFormatAndHash(t *testing.T) {
	f := financehealth.Finding{
		Key: "ledger:1", Code: "ledger_imbalance", Severity: financehealth.SeverityError,
		Category: financehealth.CategoryLedger, EntityType: "journal", EntityID: "12",
		EntityName: "凭证 #12", Message: "借贷不平衡", Detail: "差额 10.00",
		NavigateTo: "/asset/journals/12", DataHash: "abc123",
	}
	title := formatFinanceHealthAlertTitle(f)
	require.Contains(t, title, "凭证 #12")
	require.Contains(t, title, "ERROR")
	content := formatFinanceHealthAlertContent(f)
	require.Contains(t, content, "ledger_imbalance")
	require.Contains(t, content, "借贷不平衡")
	require.Contains(t, content, "abc123")

	finished := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	job := FailedBackupJob{ID: 7, Type: "export", Error: "s3 timeout", FinishedAt: &finished}
	require.Contains(t, formatBackupFailedAlertTitle(job), "export #7")
	require.Contains(t, formatBackupFailedAlertContent(job), "s3 timeout")
	require.NotEqual(t, hashString("7", "export", "a", ""), hashString("7", "export", "b", ""))
	require.Equal(t, hashString("7", "export", "a", ""), hashString("7", "export", "a", ""))
}

func TestSeedPermissionsObservability(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	other, err := rbac.CreatePermission("goals.read", "goals", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))

	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	names := map[string]bool{}
	for _, p := range viewerPerms {
		names[p.Name] = true
	}
	require.True(t, names["goals.read"])
	require.True(t, names["observability.read"])
	require.False(t, names["observability.update"])

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["observability.read"])
	require.True(t, editorNames["observability.update"])
}

func TestRegisterActionsObservability(t *testing.T) {
	registry := action.NewRegistry()
	require.NoError(t, RegisterActions(registry, NewService(nil)))
	status, ok := registry.Get("observability.status")
	require.True(t, ok)
	require.False(t, status.Mutating)
	require.Contains(t, status.Scopes, authz.ScopeOwnerRead)
	scan, ok := registry.Get("observability.alerts.scan")
	require.True(t, ok)
	require.True(t, scan.Mutating)
	require.Contains(t, scan.Scopes, authz.ScopeIntegrationManage)
}
