package wellness

import (
	"math"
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
