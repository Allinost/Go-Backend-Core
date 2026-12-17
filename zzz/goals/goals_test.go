package goals

import (
	"bytes"
	"encoding/csv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/auth"
)

func TestValidateGoalShapeDefaultsAndErrors(t *testing.T) {
	g := &Goal{
		Name: "  结婚基金  ", TargetAmount: 200000, TargetDate: "2030-01-01",
		ConservativeReturn: 0.03, BaseReturn: 0.05, OptimisticReturn: 0.08,
	}
	require.NoError(t, validateGoalShape(g))
	require.Equal(t, "结婚基金", g.Name)
	require.Equal(t, GoalTypeCustom, g.GoalType)
	require.Equal(t, GoalStatusActive, g.Status)
	require.Equal(t, "CNY", g.Currency)

	bad := *g
	bad.TargetAmount = 0
	require.Error(t, validateGoalShape(&bad))

	bad = *g
	bad.TargetDate = "2030-02-30"
	require.Error(t, validateGoalShape(&bad))

	bad = *g
	bad.Currency = "USD"
	require.Error(t, validateGoalShape(&bad))

	bad = *g
	bad.ConservativeReturn, bad.BaseReturn = 0.08, 0.05
	require.Error(t, validateGoalShape(&bad))

	bad = *g
	bad.Status = "unknown"
	require.Error(t, validateGoalShape(&bad))
}

func TestComputeProjectionZeroReturnMilestonesAndCSV(t *testing.T) {
	asOf := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	view := &GoalView{
		Goal: Goal{
			ID: 7, TargetAmount: 2200, TargetDate: "2027-01-01",
			MonthlyContribution: 100, ConservativeReturn: 0, BaseReturn: 0, OptimisticReturn: 0,
		},
		CurrentValue: 1000,
	}
	proj := ComputeProjection(view, asOf, 0)
	require.Equal(t, 12, proj.MonthsRemaining)
	require.Equal(t, 12, proj.HorizonMonths)
	require.Len(t, proj.Scenarios, 3)
	require.Equal(t, "conservative", proj.Scenarios[0].Name)
	require.Equal(t, "base", proj.Scenarios[1].Name)
	require.Equal(t, "optimistic", proj.Scenarios[2].Name)
	for _, sc := range proj.Scenarios {
		require.InDelta(t, 2200, sc.FutureValue, 1e-4)
		require.True(t, sc.OnTrack)
		require.Equal(t, "2027-01-01", sc.TargetReachedDate)
	}
	require.InDelta(t, 100, proj.RequiredMonthlyContribution, 1e-4)
	require.Len(t, proj.Curve, 13)
	require.InDelta(t, 1000, proj.Curve[0].Base, 1e-4)
	require.InDelta(t, 2200, proj.Curve[12].Base, 1e-4)
	require.Len(t, proj.Milestones, 4)
	require.True(t, proj.Milestones[0].Achieved) // 25% = 550 已达成
	require.False(t, proj.Milestones[1].Achieved)
	require.Equal(t, "2026-02-01", proj.Milestones[1].ProjectedDate)
	require.NotNil(t, proj.Milestones[1].MonthsFromNow)
	require.Equal(t, 1, *proj.Milestones[1].MonthsFromNow)
	require.Equal(t, "2027-01-01", proj.Milestones[3].ProjectedDate)

	data, err := BuildProjectionCSV(proj)
	require.NoError(t, err)
	reader := csv.NewReader(bytes.NewReader(data))
	records, err := reader.ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 14)
	require.Equal(t, []string{
		"month", "date", "conservative_value", "base_value", "optimistic_value",
		"target_amount", "base_progress_percent",
	}, records[0])
	require.Equal(t, "0", records[1][0])
	require.Equal(t, "2026-01-01", records[1][1])
	require.Equal(t, "1000.0000", records[1][3])
	require.Equal(t, "12", records[13][0])
	require.Equal(t, "2200.0000", records[13][3])
}

func TestRequiredMonthlyAndFutureValueCompounding(t *testing.T) {
	pmt := requiredMonthly(200000, 100000, 0.06, 60)
	require.Greater(t, pmt, 0.0)
	fv := futureValue(100000, pmt, 0.06, 60)
	require.InDelta(t, 200000, fv, 0.01)

	require.Equal(t, 0.0, requiredMonthly(100000, 200000, 0.06, 60))
	require.Equal(t, 0.0, requiredMonthly(100000, 0, 0.06, 0))
	// 0 收益线性：1000 + 100×12 = 2200
	require.InDelta(t, 2200, futureValue(1000, 100, 0, 12), 1e-9)
}

func TestComputeProjectionScenariosOrdered(t *testing.T) {
	asOf := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	view := &GoalView{
		Goal: Goal{
			ID: 8, TargetAmount: 300000, TargetDate: "2036-01-01",
			MonthlyContribution: 1000,
			ConservativeReturn:  0.03, BaseReturn: 0.05, OptimisticReturn: 0.08,
		},
		CurrentValue: 100000,
	}
	proj := ComputeProjection(view, asOf, 120)
	require.Len(t, proj.Curve, 121)
	require.Less(t, proj.Scenarios[0].FutureValue, proj.Scenarios[1].FutureValue)
	require.Less(t, proj.Scenarios[1].FutureValue, proj.Scenarios[2].FutureValue)
	require.InDelta(t, proj.Scenarios[1].FutureValue, proj.Curve[120].Base, 1e-4)
}

func TestSeedPermissionsGoals(t *testing.T) {
	rbac := auth.NewRBACService(auth.NewInMemoryRBACStore())
	other, err := rbac.CreatePermission("asset.report.read", "asset.report", "read")
	require.NoError(t, err)
	require.NoError(t, rbac.CreateRole("viewer"))
	require.NoError(t, rbac.SetRolePermissions("viewer", []uint{other.ID}))

	require.NoError(t, SeedPermissions(rbac))
	require.NoError(t, SeedPermissions(rbac))

	viewerPerms, err := rbac.GetRolePermissions("viewer")
	require.NoError(t, err)
	viewerNames := map[string]bool{}
	for _, p := range viewerPerms {
		viewerNames[p.Name] = true
	}
	require.True(t, viewerNames["asset.report.read"], "保留其他模块权限")
	require.True(t, viewerNames["goals.read"], "viewer 补齐只读权限")
	require.False(t, viewerNames["goals.create"], "viewer 不应有创建权限")

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["goals.read"])
	require.True(t, editorNames["goals.create"])
	require.True(t, editorNames["goals.update"])
	require.True(t, editorNames["goals.delete"])
}
