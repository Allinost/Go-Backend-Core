package asset

import "testing"

func TestSimulateRetirementInsufficient(t *testing.T) {
	plan := RetirementPlan{
		Name: "不足", CurrentAge: 30, RetireAge: 60, NetWorth: 100000,
		MonthlyExpense: 20000, MonthlySaving: 0, ExpectedReturn: 0.05, Inflation: 0.03, Pension: 0,
	}
	req := &SimulateRetirementReq{LifeExpectancy: 90}
	sim := SimulateRetirement(plan, req)
	if len(sim.Curve) != 61 {
		t.Fatalf("curve length=%d, want 61", len(sim.Curve))
	}
	if sim.Gap >= 0 {
		t.Fatalf("expected negative gap, got %v", sim.Gap)
	}
	if sim.SustainableYears >= 30 {
		t.Fatalf("expected depletion before 90, sustainable years=%d", sim.SustainableYears)
	}
	if len(sim.Warnings) == 0 {
		t.Fatal("expected warnings")
	}
}

func TestSimulateRetirementSufficient(t *testing.T) {
	plan := RetirementPlan{
		Name: "充足", CurrentAge: 30, RetireAge: 60, NetWorth: 10000000,
		MonthlyExpense: 8000, MonthlySaving: 20000, ExpectedReturn: 0.05, Inflation: 0.03, Pension: 3000,
	}
	sim := SimulateRetirement(plan, &SimulateRetirementReq{LifeExpectancy: 90, SafeWithdrawal: 0.04})
	if sim.TargetAmount <= 0 {
		t.Fatalf("target=%v", sim.TargetAmount)
	}
	if sim.AssetsAtRetirement <= plan.NetWorth {
		t.Fatalf("expected growth before retirement: %v", sim.AssetsAtRetirement)
	}
	if sim.SustainableYears != 30 {
		t.Fatalf("sustainable years=%d, want 30", sim.SustainableYears)
	}
	if sim.Gap < 0 {
		t.Fatalf("expected positive gap, got %v", sim.Gap)
	}
	if len(sim.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", sim.Warnings)
	}
}

func TestValidateRetirementPlan(t *testing.T) {
	bad := RetirementPlan{Name: "x", CurrentAge: 60, RetireAge: 50}
	if err := validateRetirementPlan(&bad); err == nil {
		t.Fatal("expected retire age error")
	}
	bad = RetirementPlan{Name: "x", CurrentAge: 30, RetireAge: 60, ExpectedReturn: 2}
	if err := validateRetirementPlan(&bad); err == nil {
		t.Fatal("expected return error")
	}
}
