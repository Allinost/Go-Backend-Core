package wellness

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func TestWellnessRetirementSuggestionsPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _, db := newPGWellnessService(t)
	owner := AccessScope{UserID: 7}
	other := AccessScope{UserID: 8}

	profile, err := svc.CreateProfile(ctx, &CreateProfileReq{
		Name: "UATPROD-退休建议档案", BirthYear: intPtr(1982), Gender: GenderFemale,
	}, "owner7", owner)
	require.NoError(t, err)
	budget, err := svc.CreateBudget(ctx, &CreateBudgetReq{
		ProfileID: profile.ID, MedicalExpenseMonthly: engine.MustMoney("500"),
		LongTermCareMonthly: engine.MustMoney("2000"), LongTermCareStartAge: intPtr(80),
		MedicalInflationRate: floatPtr(0.05), LongTermCareInflationRate: floatPtr(0.04),
		DataQuality: DataQualityEstimated,
	}, "owner7", owner)
	require.NoError(t, err)
	scenario, err := svc.CreateScenario(ctx, &CreateScenarioReq{
		ProfileID: profile.ID, Name: "UATPROD-健康寿命", HealthSpanYears: 82,
		CareDurationYears: 3, IsDefault: true,
	}, "owner7", owner)
	require.NoError(t, err)

	resp, err := svc.RetirementSuggestions(ctx, profile.ID, "2026-12", owner)
	require.NoError(t, err)
	require.Equal(t, budget.ID, resp.BudgetID)
	require.Equal(t, scenario.ID, resp.ScenarioID)
	require.Equal(t, "wellness:manual", resp.Source)
	require.Equal(t, DataQualityEstimated, resp.DataQuality)
	require.Equal(t, 82, resp.HealthSpanYears)
	require.Len(t, resp.SuggestedEvents, 2)
	require.Equal(t, "medical", resp.SuggestedEvents[0].EventType)
	require.Equal(t, "2026-12", resp.SuggestedEvents[0].StartDate)
	require.Equal(t, "500.0000", resp.SuggestedEvents[0].Amount.String())
	require.Equal(t, "long_term_care", resp.SuggestedEvents[1].EventType)
	require.Equal(t, "2062-01", resp.SuggestedEvents[1].StartDate)
	require.Equal(t, "2000.0000", resp.SuggestedEvents[1].Amount.String())
	require.Contains(t, resp.Note, "不自动写入退休方案")

	// 隔离：其他用户不能读取档案建议
	_, err = svc.RetirementSuggestions(ctx, profile.ID, "2026-12", other)
	var we *WellnessError
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrProfileForbidden, we.Code)

	// 非法起始月返回参数错误
	_, err = svc.RetirementSuggestions(ctx, profile.ID, "2026/12", owner)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidDate, we.Code)

	// 建议接口是只读的：不自动写入任何退休方案事件
	var planCount, eventCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_plan`).Scan(&planCount))
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM zzz_retirement_cashflow_event`).Scan(&eventCount))
	require.Zero(t, planCount)
	require.Zero(t, eventCount)
}
