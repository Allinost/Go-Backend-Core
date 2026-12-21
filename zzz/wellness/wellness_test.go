package wellness

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

func TestSeedPermissionsWellness(t *testing.T) {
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
	require.True(t, viewerNames["asset.report.read"])
	require.True(t, viewerNames["wellness.read"])
	require.False(t, viewerNames["wellness.create"])
	require.False(t, viewerNames["wellness.update"])
	require.False(t, viewerNames["wellness.delete"])

	editorPerms, err := rbac.GetRolePermissions("editor")
	require.NoError(t, err)
	editorNames := map[string]bool{}
	for _, p := range editorPerms {
		editorNames[p.Name] = true
	}
	require.True(t, editorNames["wellness.read"])
	require.True(t, editorNames["wellness.create"])
	require.True(t, editorNames["wellness.update"])
	require.True(t, editorNames["wellness.delete"])
}

func TestValidateProfile(t *testing.T) {
	p := &Profile{Name: "  UATPROD-健康档案  ", Gender: "", BirthYear: 1990, BasicCoverageNote: "  基础保障  ", Note: " 备注 "}
	require.NoError(t, validateProfile(p))
	require.Equal(t, "UATPROD-健康档案", p.Name)
	require.Equal(t, GenderUnspecified, p.Gender)
	require.Equal(t, "基础保障", p.BasicCoverageNote)
	require.Equal(t, "备注", p.Note)

	require.Error(t, validateProfile(&Profile{Name: "   "}))

	badGender := &Profile{Name: "档案", Gender: "unknown"}
	err := validateProfile(badGender)
	var we *WellnessError
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidParams, we.Code)

	require.Error(t, validateProfile(&Profile{Name: "档案", BirthYear: time.Now().Year() + 1}))
	require.Error(t, validateProfile(&Profile{Name: "档案", BirthYear: 1899}))
}

func TestValidateBudgetDefaultsAndBounds(t *testing.T) {
	b := &Budget{
		Name: "  ", MedicalExpenseMonthly: engine.MustMoney("1200.5"),
		LongTermCareMonthly: engine.MustMoney("3500.25"), LongTermCareStartAge: 78,
		MedicalInflationRate: 0.05, LongTermCareInflationRate: 0.04,
		AsOf: "2026-12", DataQuality: "", Source: "",
	}
	require.NoError(t, validateBudget(b))
	require.Equal(t, "医疗与长期照护预算", b.Name)
	require.Equal(t, "2026-12-01", b.AsOf)
	require.Equal(t, DataQualityEstimated, b.DataQuality)
	require.Equal(t, "manual", b.Source)

	neg := &Budget{MedicalExpenseMonthly: engine.MustMoney("-1"), MedicalInflationRate: 0.03, LongTermCareInflationRate: 0.03}
	err := validateBudget(neg)
	var we *WellnessError
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidAmount, we.Code)

	badAge := &Budget{LongTermCareStartAge: 10, MedicalInflationRate: 0.03, LongTermCareInflationRate: 0.03}
	require.Error(t, validateBudget(badAge))

	nanRate := &Budget{MedicalInflationRate: math.NaN(), LongTermCareInflationRate: 0.03}
	err = validateBudget(nanRate)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidRate, we.Code)

	badDate := &Budget{AsOf: "2026/12/01", MedicalInflationRate: 0.03, LongTermCareInflationRate: 0.03}
	err = validateBudget(badDate)
	require.ErrorAs(t, err, &we)
	require.Equal(t, ErrInvalidDate, we.Code)

	badQuality := &Budget{DataQuality: "good", MedicalInflationRate: 0.03, LongTermCareInflationRate: 0.03}
	require.Error(t, validateBudget(badQuality))
}

func TestValidateScenario(t *testing.T) {
	sc := &Scenario{Name: " 稳健健康寿命 ", HealthSpanYears: 82, CareDurationYears: 3, Note: " 规划假设 "}
	require.NoError(t, validateScenario(sc))
	require.Equal(t, "稳健健康寿命", sc.Name)
	require.Equal(t, "规划假设", sc.Note)

	require.Error(t, validateScenario(&Scenario{Name: "", HealthSpanYears: 82}))
	require.Error(t, validateScenario(&Scenario{Name: "情景", HealthSpanYears: 19}))
	require.Error(t, validateScenario(&Scenario{Name: "情景", HealthSpanYears: 82, CareDurationYears: 51}))
}

func TestBuildRetirementSuggestions(t *testing.T) {
	profile := &Profile{ID: 11, BirthYear: 1982, Name: "健康档案"}
	budget := &Budget{
		ID: 21, ProfileID: 11, Name: "预算", AsOf: "2026-12-01",
		MedicalExpenseMonthly: engine.MustMoney("500"), LongTermCareMonthly: engine.MustMoney("2000"),
		LongTermCareStartAge: 80, MedicalInflationRate: 0.05, LongTermCareInflationRate: 0.04,
		DataQuality: DataQualityEstimated, Source: "manual",
	}
	scenario := &Scenario{ID: 31, Name: "稳健健康寿命", HealthSpanYears: 82, CareDurationYears: 3}
	resp := buildRetirementSuggestions(profile, budget, scenario, "2026-12")
	require.Equal(t, int64(11), resp.ProfileID)
	require.Equal(t, int64(21), resp.BudgetID)
	require.Equal(t, int64(31), resp.ScenarioID)
	require.Equal(t, "wellness:manual", resp.Source)
	require.Equal(t, DataQualityEstimated, resp.DataQuality)
	require.Equal(t, 82, resp.HealthSpanYears)
	require.Equal(t, 3, resp.CareDurationYears)
	require.Len(t, resp.SuggestedEvents, 2)

	medical := resp.SuggestedEvents[0]
	require.Equal(t, "medical", medical.EventType)
	require.Equal(t, "2026-12", medical.StartDate)
	require.Equal(t, "500.0000", medical.Amount.String())
	require.Equal(t, 0.05, medical.GrowthRate)
	require.True(t, medical.Essential)

	care := resp.SuggestedEvents[1]
	require.Equal(t, "long_term_care", care.EventType)
	require.Equal(t, "2062-01", care.StartDate)
	require.Equal(t, "2000.0000", care.Amount.String())
	require.Equal(t, 0.04, care.GrowthRate)
	require.NotEmpty(t, resp.Warnings)
	require.Contains(t, strings.Join(resp.Warnings, "；"), "1 月保守估算")
	require.Contains(t, resp.Note, "不自动写入退休方案")

	noBirth := &Profile{ID: 12, Name: "缺出生年"}
	fallback := buildRetirementSuggestions(noBirth, budget, nil, "2027-03")
	require.Len(t, fallback.SuggestedEvents, 2)
	require.Equal(t, "2027-03", fallback.SuggestedEvents[1].StartDate)
	require.Contains(t, strings.Join(fallback.Warnings, "；"), "回退为 start_month")
	require.Contains(t, strings.Join(fallback.Warnings, "；"), "尚未配置启用的健康寿命情景")

	empty := buildRetirementSuggestions(&Profile{ID: 13}, nil, nil, "2026-12")
	require.NotNil(t, empty.SuggestedEvents)
	require.Empty(t, empty.SuggestedEvents)
	require.Contains(t, strings.Join(empty.Warnings, "；"), "尚未配置医疗/长期照护预算")

	// 显式 0 增长率保留为 0（不因默认值覆盖）
	zeroBudget := &Budget{
		ID: 22, ProfileID: 11, AsOf: "2026-12-01",
		MedicalExpenseMonthly: engine.MustMoney("500"), LongTermCareMonthly: engine.MustMoney("2000"),
		LongTermCareStartAge: 80, MedicalInflationRate: 0, LongTermCareInflationRate: 0,
		DataQuality: DataQualityUserConfirmed, Source: "manual",
	}
	zeroResp := buildRetirementSuggestions(profile, zeroBudget, scenario, "2026-12")
	require.Len(t, zeroResp.SuggestedEvents, 2)
	require.Zero(t, zeroResp.SuggestedEvents[0].GrowthRate)
	require.Zero(t, zeroResp.SuggestedEvents[1].GrowthRate)
}

func TestNormalizeStartMonth(t *testing.T) {
	got, ok := normalizeStartMonth("2026-12")
	require.True(t, ok)
	require.Equal(t, "2026-12", got)
	got, ok = normalizeStartMonth("2026-12-18")
	require.True(t, ok)
	require.Equal(t, "2026-12", got)
	_, ok = normalizeStartMonth("2026/12")
	require.False(t, ok)
}

func TestNormalizeDate(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	got, ok := normalizeDate("")
	require.True(t, ok)
	require.Equal(t, today, got)

	got, ok = normalizeDate("2026-12")
	require.True(t, ok)
	require.Equal(t, "2026-12-01", got)

	got, ok = normalizeDate("2026-12-18")
	require.True(t, ok)
	require.Equal(t, "2026-12-18", got)

	_, ok = normalizeDate("2026/12/18")
	require.False(t, ok)
}
