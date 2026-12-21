package wellness

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Allinost/go-backend-core/internal/services/audit"
	"github.com/Allinost/go-backend-core/zzz/retirement/engine"
)

type AccessScope struct {
	UserID int64
	All    bool
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func normalizeSubjectID(id *int64) *int64 {
	if id == nil || *id <= 0 {
		return nil
	}
	v := *id
	return &v
}

func trimAndLimit(raw string, max int) (string, bool) {
	v := strings.TrimSpace(raw)
	return v, utf8.RuneCountInString(v) <= max
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func todayStr() string { return time.Now().Format("2006-01-02") }

func normalizeDate(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return todayStr(), true
	}
	for _, layout := range []string{"2006-01-02", "2006-01"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func validateProfile(p *Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return newErr(ErrInvalidParams, "健康档案名称不能为空")
	}
	if utf8.RuneCountInString(p.Name) > 120 {
		return newErr(ErrInvalidParams, "健康档案名称不能超过 120 个字符")
	}
	if p.BirthYear != 0 {
		if p.BirthYear < 1900 || p.BirthYear > time.Now().Year() {
			return newErr(ErrInvalidParams, "出生年份需在 1900 到当前年份之间")
		}
	}
	p.Gender = strings.ToLower(strings.TrimSpace(p.Gender))
	if p.Gender == "" {
		p.Gender = GenderUnspecified
	}
	if !validGenders[p.Gender] {
		return newErr(ErrInvalidParams, "性别仅支持 unspecified/male/female/other")
	}
	var ok bool
	if p.BasicCoverageNote, ok = trimAndLimit(p.BasicCoverageNote, 4000); !ok {
		return newErr(ErrInvalidParams, "基础保障备注不能超过 4000 个字符")
	}
	if p.Note, ok = trimAndLimit(p.Note, 4000); !ok {
		return newErr(ErrInvalidParams, "备注不能超过 4000 个字符")
	}
	return nil
}

func validateBudget(b *Budget) error {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" {
		b.Name = "医疗与长期照护预算"
	}
	if utf8.RuneCountInString(b.Name) > 120 {
		return newErr(ErrInvalidParams, "预算名称不能超过 120 个字符")
	}
	if b.MedicalExpenseMonthly < 0 || b.MedicalExpenseMonthly > engine.MoneyMax {
		return newErr(ErrInvalidAmount, "医疗月预算不能为负数或超范围")
	}
	if b.LongTermCareMonthly < 0 || b.LongTermCareMonthly > engine.MoneyMax {
		return newErr(ErrInvalidAmount, "长期照护月预算不能为负数或超范围")
	}
	if b.LongTermCareStartAge != 0 && (b.LongTermCareStartAge < 18 || b.LongTermCareStartAge > 120) {
		return newErr(ErrInvalidParams, "长期照护起始年龄需为 0（未指定）或 18–120")
	}
	if !isFinite(b.MedicalInflationRate) || b.MedicalInflationRate < -0.05 || b.MedicalInflationRate > 0.30 {
		return newErr(ErrInvalidRate, "医疗通胀率需在 -0.05–0.30 之间（小数）")
	}
	if !isFinite(b.LongTermCareInflationRate) || b.LongTermCareInflationRate < -0.05 || b.LongTermCareInflationRate > 0.30 {
		return newErr(ErrInvalidRate, "长期照护通胀率需在 -0.05–0.30 之间（小数）")
	}
	asOf, ok := normalizeDate(b.AsOf)
	if !ok {
		return newErr(ErrInvalidDate, "as_of 应为 YYYY-MM 或 YYYY-MM-DD")
	}
	b.AsOf = asOf
	b.DataQuality = strings.ToLower(strings.TrimSpace(b.DataQuality))
	if b.DataQuality == "" {
		b.DataQuality = DataQualityEstimated
	}
	if !validDataQualities[b.DataQuality] {
		return newErr(ErrInvalidParams, "data_quality 仅支持 user_confirmed/estimated/unverified")
	}
	b.Source = strings.TrimSpace(b.Source)
	if b.Source == "" {
		b.Source = "manual"
	}
	if utf8.RuneCountInString(b.Source) > 64 {
		return newErr(ErrInvalidParams, "来源说明不能超过 64 个字符")
	}
	if b.Note, ok = trimAndLimit(b.Note, 4000); !ok {
		return newErr(ErrInvalidParams, "备注不能超过 4000 个字符")
	}
	return nil
}

func validateScenario(s *Scenario) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		return newErr(ErrInvalidParams, "健康寿命情景名称不能为空")
	}
	if utf8.RuneCountInString(s.Name) > 120 {
		return newErr(ErrInvalidParams, "健康寿命情景名称不能超过 120 个字符")
	}
	if s.HealthSpanYears < 20 || s.HealthSpanYears > 120 {
		return newErr(ErrInvalidParams, "健康寿命年限需在 20–120 之间")
	}
	if s.CareDurationYears < 0 || s.CareDurationYears > 50 {
		return newErr(ErrInvalidParams, "失能/长期照护持续年数需在 0–50 之间")
	}
	var ok bool
	if s.Note, ok = trimAndLimit(s.Note, 4000); !ok {
		return newErr(ErrInvalidParams, "备注不能超过 4000 个字符")
	}
	return nil
}

func (s *Service) validateSubject(ctx context.Context, subjectID *int64, scope AccessScope) error {
	if subjectID == nil {
		return nil
	}
	exists, allowed, err := s.repo.SubjectAccessible(ctx, *subjectID, scope.UserID, scope.All)
	if err != nil {
		return err
	}
	if !exists {
		return newErr(ErrSubjectNotFound, "财务主体不存在")
	}
	if !allowed {
		return newErr(ErrSubjectForbidden, "无权使用指定财务主体")
	}
	return nil
}

func (s *Service) ensureProfileAccess(ctx context.Context, p *Profile, scope AccessScope) error {
	if p == nil {
		return newErr(ErrProfileNotFound, "健康档案不存在")
	}
	if scope.All || p.OwnerUserID == scope.UserID {
		return nil
	}
	if p.SubjectID != nil {
		_, allowed, err := s.repo.SubjectAccessible(ctx, *p.SubjectID, scope.UserID, false)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return newErr(ErrProfileForbidden, "无权访问该健康档案")
}

func (s *Service) ensureProfileOwner(ctx context.Context, p *Profile, scope AccessScope) error {
	if p == nil {
		return newErr(ErrProfileNotFound, "健康档案不存在")
	}
	if scope.All || p.OwnerUserID == scope.UserID {
		return nil
	}
	return newErr(ErrProfileForbidden, "无权修改该健康档案")
}

func (s *Service) ensureProfileOwnerByID(ctx context.Context, profileID int64, scope AccessScope) error {
	p, err := s.repo.GetProfile(ctx, profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return newErr(ErrProfileNotFound, "健康档案不存在")
	}
	if err != nil {
		return err
	}
	return s.ensureProfileOwner(ctx, p, scope)
}

func (s *Service) loadAccessibleProfile(ctx context.Context, id int64, scope AccessScope) (*Profile, error) {
	p, err := s.repo.GetProfile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, newErr(ErrProfileNotFound, "健康档案不存在")
	}
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileAccess(ctx, p, scope); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) loadAccessibleBudget(ctx context.Context, id int64, scope AccessScope) (*Budget, error) {
	b, err := s.repo.GetBudget(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, newErr(ErrBudgetNotFound, "健康预算不存在")
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.loadAccessibleProfile(ctx, b.ProfileID, scope); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Service) loadAccessibleScenario(ctx context.Context, id int64, scope AccessScope) (*Scenario, error) {
	sc, err := s.repo.GetScenario(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, newErr(ErrScenarioNotFound, "健康寿命情景不存在")
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.loadAccessibleProfile(ctx, sc.ProfileID, scope); err != nil {
		return nil, err
	}
	return sc, nil
}

func (s *Service) ListProfiles(ctx context.Context, req *ProfileListReq, scope AccessScope) (*ProfileListResp, error) {
	if req == nil {
		req = &ProfileListReq{}
	}
	req.Normalize()
	items, total, err := s.repo.ListProfiles(ctx, req, scope)
	if err != nil {
		return nil, err
	}
	return &ProfileListResp{
		Items: items, Total: total, Page: req.Page, PageSize: req.PageSize,
		HasMore: req.Page*req.PageSize < total,
	}, nil
}

func (s *Service) CreateProfile(ctx context.Context, req *CreateProfileReq, actor string, scope AccessScope) (*Profile, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	birthYear := 0
	if req.BirthYear != nil {
		birthYear = *req.BirthYear
	}
	p := &Profile{
		SubjectID: normalizeSubjectID(req.SubjectID), OwnerUserID: scope.UserID,
		Name: req.Name, BirthYear: birthYear, Gender: req.Gender,
		BasicCoverageNote: req.BasicCoverageNote, Note: req.Note,
		CreatedBy: actor, UpdatedBy: actor,
	}
	if err := validateProfile(p); err != nil {
		return nil, err
	}
	if err := s.validateSubject(ctx, p.SubjectID, scope); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateProfile(ctx, p)
	if err != nil {
		return nil, err
	}
	_ = audit.RecordCreate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_profile",
		"id="+strconv.FormatInt(created.ID, 10))
	return created, nil
}

func (s *Service) GetProfile(ctx context.Context, id int64, scope AccessScope) (*Profile, error) {
	return s.loadAccessibleProfile(ctx, id, scope)
}

func (s *Service) UpdateProfile(ctx context.Context, id int64, req *UpdateProfileReq, actor string, scope AccessScope) (*Profile, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	p, err := s.loadAccessibleProfile(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileOwner(ctx, p, scope); err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		p.SubjectID = normalizeSubjectID(req.SubjectID)
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.BirthYear != nil {
		p.BirthYear = *req.BirthYear
	}
	if req.Gender != nil {
		p.Gender = *req.Gender
	}
	if req.BasicCoverageNote != nil {
		p.BasicCoverageNote = *req.BasicCoverageNote
	}
	if req.Note != nil {
		p.Note = *req.Note
	}
	p.UpdatedBy = actor
	if err := validateProfile(p); err != nil {
		return nil, err
	}
	if err := s.validateSubject(ctx, p.SubjectID, scope); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateProfile(ctx, p); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrProfileNotFound, "健康档案不存在")
		}
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_profile",
		"id="+strconv.FormatInt(id, 10))
	return s.repo.GetProfile(ctx, id)
}

func (s *Service) DeleteProfile(ctx context.Context, id int64, actor string, scope AccessScope) error {
	p, err := s.loadAccessibleProfile(ctx, id, scope)
	if err != nil {
		return err
	}
	if err := s.ensureProfileOwner(ctx, p, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteProfile(ctx, id, actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return newErr(ErrProfileNotFound, "健康档案不存在")
		}
		return err
	}
	_ = audit.RecordDelete(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_profile",
		"id="+strconv.FormatInt(id, 10))
	return nil
}

func (s *Service) ListBudgets(ctx context.Context, req *BudgetListReq, scope AccessScope) (*BudgetListResp, error) {
	if req == nil {
		req = &BudgetListReq{}
	}
	req.Normalize()
	items, total, err := s.repo.ListBudgets(ctx, req, scope)
	if err != nil {
		return nil, err
	}
	return &BudgetListResp{
		Items: items, Total: total, Page: req.Page, PageSize: req.PageSize,
		HasMore: req.Page*req.PageSize < total,
	}, nil
}

func (s *Service) CreateBudget(ctx context.Context, req *CreateBudgetReq, actor string, scope AccessScope) (*Budget, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	if req.ProfileID <= 0 {
		return nil, newErr(ErrInvalidParams, "profile_id 必须是正整数")
	}
	p, err := s.loadAccessibleProfile(ctx, req.ProfileID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileOwner(ctx, p, scope); err != nil {
		return nil, err
	}
	startAge := 0
	if req.LongTermCareStartAge != nil {
		startAge = *req.LongTermCareStartAge
	}
	medRate, careRate := 0.03, 0.03
	if req.MedicalInflationRate != nil {
		medRate = *req.MedicalInflationRate
	}
	if req.LongTermCareInflationRate != nil {
		careRate = *req.LongTermCareInflationRate
	}
	b := &Budget{
		ProfileID: req.ProfileID, Name: req.Name,
		MedicalExpenseMonthly: req.MedicalExpenseMonthly, LongTermCareMonthly: req.LongTermCareMonthly,
		LongTermCareStartAge: startAge, MedicalInflationRate: medRate, LongTermCareInflationRate: careRate,
		AsOf: req.AsOf, DataQuality: req.DataQuality, Source: req.Source, Note: req.Note,
		CreatedBy: actor, UpdatedBy: actor,
	}
	if err := validateBudget(b); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateBudget(ctx, b)
	if err != nil {
		return nil, err
	}
	_ = audit.RecordCreate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_budget",
		"id="+strconv.FormatInt(created.ID, 10)+" profile_id="+strconv.FormatInt(created.ProfileID, 10))
	return created, nil
}

func (s *Service) GetBudget(ctx context.Context, id int64, scope AccessScope) (*Budget, error) {
	return s.loadAccessibleBudget(ctx, id, scope)
}

func (s *Service) UpdateBudget(ctx context.Context, id int64, req *UpdateBudgetReq, actor string, scope AccessScope) (*Budget, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	b, err := s.loadAccessibleBudget(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileOwnerByID(ctx, b.ProfileID, scope); err != nil {
		return nil, err
	}
	if req.Name != nil {
		b.Name = *req.Name
	}
	if req.MedicalExpenseMonthly != nil {
		b.MedicalExpenseMonthly = *req.MedicalExpenseMonthly
	}
	if req.LongTermCareMonthly != nil {
		b.LongTermCareMonthly = *req.LongTermCareMonthly
	}
	if req.LongTermCareStartAge != nil {
		b.LongTermCareStartAge = *req.LongTermCareStartAge
	}
	if req.MedicalInflationRate != nil {
		b.MedicalInflationRate = *req.MedicalInflationRate
	}
	if req.LongTermCareInflationRate != nil {
		b.LongTermCareInflationRate = *req.LongTermCareInflationRate
	}
	if req.AsOf != nil {
		b.AsOf = *req.AsOf
	}
	if req.DataQuality != nil {
		b.DataQuality = *req.DataQuality
	}
	if req.Source != nil {
		b.Source = *req.Source
	}
	if req.Note != nil {
		b.Note = *req.Note
	}
	b.UpdatedBy = actor
	if err := validateBudget(b); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateBudget(ctx, b); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrBudgetNotFound, "健康预算不存在")
		}
		return nil, err
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_budget",
		"id="+strconv.FormatInt(id, 10)+" profile_id="+strconv.FormatInt(b.ProfileID, 10))
	return s.repo.GetBudget(ctx, id)
}

func (s *Service) DeleteBudget(ctx context.Context, id int64, actor string, scope AccessScope) error {
	b, err := s.loadAccessibleBudget(ctx, id, scope)
	if err != nil {
		return err
	}
	if err := s.ensureProfileOwnerByID(ctx, b.ProfileID, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteBudget(ctx, id, actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return newErr(ErrBudgetNotFound, "健康预算不存在")
		}
		return err
	}
	_ = audit.RecordDelete(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_budget",
		"id="+strconv.FormatInt(id, 10)+" profile_id="+strconv.FormatInt(b.ProfileID, 10))
	return nil
}

func (s *Service) ListScenarios(ctx context.Context, req *ScenarioListReq, scope AccessScope) (*ScenarioListResp, error) {
	if req == nil {
		req = &ScenarioListReq{}
	}
	req.Normalize()
	items, total, err := s.repo.ListScenarios(ctx, req, scope)
	if err != nil {
		return nil, err
	}
	return &ScenarioListResp{
		Items: items, Total: total, Page: req.Page, PageSize: req.PageSize,
		HasMore: req.Page*req.PageSize < total,
	}, nil
}

func (s *Service) CreateScenario(ctx context.Context, req *CreateScenarioReq, actor string, scope AccessScope) (*Scenario, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	if req.ProfileID <= 0 {
		return nil, newErr(ErrInvalidParams, "profile_id 必须是正整数")
	}
	p, err := s.loadAccessibleProfile(ctx, req.ProfileID, scope)
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileOwner(ctx, p, scope); err != nil {
		return nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	sc := &Scenario{
		ProfileID: req.ProfileID, Name: req.Name, HealthSpanYears: req.HealthSpanYears,
		CareDurationYears: req.CareDurationYears, Enabled: enabled, IsDefault: req.IsDefault,
		Note: req.Note, CreatedBy: actor, UpdatedBy: actor,
	}
	if err := validateScenario(sc); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateScenario(ctx, sc)
	if err != nil {
		return nil, err
	}
	if created.IsDefault {
		if err := s.repo.ClearDefaultScenarios(ctx, created.ProfileID, created.ID); err != nil {
			return nil, err
		}
	}
	_ = audit.RecordCreate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_scenario",
		"id="+strconv.FormatInt(created.ID, 10)+" profile_id="+strconv.FormatInt(created.ProfileID, 10))
	return created, nil
}

func (s *Service) GetScenario(ctx context.Context, id int64, scope AccessScope) (*Scenario, error) {
	return s.loadAccessibleScenario(ctx, id, scope)
}

func (s *Service) UpdateScenario(ctx context.Context, id int64, req *UpdateScenarioReq, actor string, scope AccessScope) (*Scenario, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	sc, err := s.loadAccessibleScenario(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if err := s.ensureProfileOwnerByID(ctx, sc.ProfileID, scope); err != nil {
		return nil, err
	}
	if req.Name != nil {
		sc.Name = *req.Name
	}
	if req.HealthSpanYears != nil {
		sc.HealthSpanYears = *req.HealthSpanYears
	}
	if req.CareDurationYears != nil {
		sc.CareDurationYears = *req.CareDurationYears
	}
	if req.Enabled != nil {
		sc.Enabled = *req.Enabled
	}
	if req.IsDefault != nil {
		sc.IsDefault = *req.IsDefault
	}
	if req.Note != nil {
		sc.Note = *req.Note
	}
	sc.UpdatedBy = actor
	if err := validateScenario(sc); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateScenario(ctx, sc); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, newErr(ErrScenarioNotFound, "健康寿命情景不存在")
		}
		return nil, err
	}
	if sc.IsDefault {
		if err := s.repo.ClearDefaultScenarios(ctx, sc.ProfileID, sc.ID); err != nil {
			return nil, err
		}
	}
	_ = audit.RecordUpdate(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_scenario",
		"id="+strconv.FormatInt(id, 10)+" profile_id="+strconv.FormatInt(sc.ProfileID, 10))
	return s.repo.GetScenario(ctx, id)
}

func (s *Service) DeleteScenario(ctx context.Context, id int64, actor string, scope AccessScope) error {
	sc, err := s.loadAccessibleScenario(ctx, id, scope)
	if err != nil {
		return err
	}
	if err := s.ensureProfileOwnerByID(ctx, sc.ProfileID, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteScenario(ctx, id, actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return newErr(ErrScenarioNotFound, "健康寿命情景不存在")
		}
		return err
	}
	_ = audit.RecordDelete(ctx, strconv.FormatInt(scope.UserID, 10), actor, "wellness_scenario",
		"id="+strconv.FormatInt(id, 10)+" profile_id="+strconv.FormatInt(sc.ProfileID, 10))
	return nil
}

func normalizeStartMonth(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Now().Format("2006-01"), true
	}
	for _, layout := range []string{"2006-01", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.Format("2006-01"), true
		}
	}
	return "", false
}

func buildRetirementSuggestions(p *Profile, b *Budget, sc *Scenario, startMonth string) *RetirementSuggestionResp {
	resp := &RetirementSuggestionResp{
		ProfileID: p.ID, AsOf: todayStr(), Source: "wellness:manual", DataQuality: "missing",
		StartMonth: startMonth, SuggestedEvents: make([]engine.CashflowEvent, 0),
		Note: "仅作为退休规划建议，不自动写入退休方案、预期寿命或事件；需用户显式确认后通过退休方案 API 手工采用；不构成临床诊断或治疗建议。",
	}
	warnings := make([]string, 0, 6)
	if b != nil {
		resp.BudgetID = b.ID
		resp.AsOf = b.AsOf
		resp.DataQuality = b.DataQuality
		source := strings.TrimSpace(b.Source)
		if source == "" {
			source = "manual"
		}
		resp.Source = "wellness:" + source
		if b.MedicalExpenseMonthly > 0 {
			resp.SuggestedEvents = append(resp.SuggestedEvents, engine.CashflowEvent{
				EventType: "medical", Name: "医疗支出（健康预算建议）",
				Direction: engine.DirectionExpense, Frequency: engine.FreqMonthly,
				StartDate: startMonth, Amount: b.MedicalExpenseMonthly, GrowthRate: b.MedicalInflationRate,
				Essential: true, FundingSource: engine.FundingCashflow,
				Note: fmt.Sprintf("来源 wellness 预算 #%d（医疗月预算）；仅建议，需用户显式确认后写入退休方案", b.ID),
			})
		} else {
			warnings = append(warnings, "医疗月预算为 0，未生成医疗支出建议事件")
		}
		if b.LongTermCareMonthly > 0 {
			careStart := startMonth
			if b.LongTermCareStartAge > 0 && p.BirthYear > 0 {
				careStart = fmt.Sprintf("%04d-01", p.BirthYear+b.LongTermCareStartAge)
				warnings = append(warnings, "档案仅记录出生年，长期照护事件起始月按 出生年+起始年龄 的 1 月保守估算；请人工确认具体起始月份")
			} else if b.LongTermCareStartAge > 0 {
				warnings = append(warnings, "档案缺少出生年份，长期照护事件起始月回退为 start_month；请人工确认起始年龄")
			}
			resp.SuggestedEvents = append(resp.SuggestedEvents, engine.CashflowEvent{
				EventType: "long_term_care", Name: "长期照护支出（健康预算建议）",
				Direction: engine.DirectionExpense, Frequency: engine.FreqMonthly,
				StartDate: careStart, Amount: b.LongTermCareMonthly, GrowthRate: b.LongTermCareInflationRate,
				Essential: true, FundingSource: engine.FundingCashflow,
				Note: fmt.Sprintf("来源 wellness 预算 #%d（长期照护月预算/起始年龄）；仅建议，需用户显式确认后写入退休方案", b.ID),
			})
		} else {
			warnings = append(warnings, "长期照护月预算为 0，未生成长期照护建议事件")
		}
		if b.DataQuality != DataQualityUserConfirmed {
			warnings = append(warnings, "预算数据质量为 "+b.DataQuality+"，建议先在健康档案中确认后再采用")
		}
		if b.MedicalExpenseMonthly == 0 && b.LongTermCareMonthly == 0 {
			warnings = append(warnings, "医疗与长期照护月预算均为 0，无建议事件")
		}
	} else {
		warnings = append(warnings, "健康档案尚未配置医疗/长期照护预算，无法生成建议事件")
	}
	if sc != nil {
		resp.ScenarioID = sc.ID
		resp.HealthSpanYears = sc.HealthSpanYears
		resp.CareDurationYears = sc.CareDurationYears
		warnings = append(warnings, fmt.Sprintf("健康寿命情景「%s」：健康寿命 %d 年、照护持续 %d 年（仅规划参考，不自动修改退休方案预期寿命）",
			sc.Name, sc.HealthSpanYears, sc.CareDurationYears))
	} else {
		warnings = append(warnings, "健康档案尚未配置启用的健康寿命情景")
	}
	warnings = append(warnings, "以上事件仅作建议，退休模块不会自动采用或修改方案；请通过退休方案 API 显式确认写入")
	resp.Warnings = warnings
	return resp
}

func (s *Service) RetirementSuggestions(ctx context.Context, profileID int64, startMonth string, scope AccessScope) (*RetirementSuggestionResp, error) {
	p, err := s.loadAccessibleProfile(ctx, profileID, scope)
	if err != nil {
		return nil, err
	}
	month, ok := normalizeStartMonth(startMonth)
	if !ok {
		return nil, newErr(ErrInvalidDate, "start_month 应为 YYYY-MM 或 YYYY-MM-DD")
	}
	budget, err := s.repo.LatestBudgetByProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	scenario, err := s.repo.LatestScenarioByProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return buildRetirementSuggestions(p, budget, scenario, month), nil
}

// RetirementHealthRisk 返回当前用户可访问健康档案的最新预算与健康寿命情景摘要。
// 无任何可访问数据时返回 (nil, nil)；它只提供规划假设，不自动修改退休方案。
func (s *Service) RetirementHealthRisk(ctx context.Context, subjectID *int64, scope AccessScope) (*HealthRiskSummary, error) {
	subjectID = normalizeSubjectID(subjectID)
	budget, err := s.repo.LatestAccessibleBudget(ctx, subjectID, scope)
	if err != nil {
		return nil, err
	}
	var scenarioProfileID *int64
	if budget != nil {
		pid := budget.ProfileID
		scenarioProfileID = &pid
	}
	scenario, err := s.repo.LatestAccessibleScenario(ctx, subjectID, scope, scenarioProfileID)
	if err != nil {
		return nil, err
	}
	if budget == nil && scenario == nil {
		return nil, nil
	}
	summary := &HealthRiskSummary{AsOf: todayStr(), Source: "wellness:manual", DataQuality: DataQualityEstimated}
	if budget != nil {
		summary.ProfileID = budget.ProfileID
		summary.BudgetID = budget.ID
		summary.AsOf = budget.AsOf
		summary.MedicalExpenseMonthly = budget.MedicalExpenseMonthly
		summary.LongTermCareMonthly = budget.LongTermCareMonthly
		summary.LongTermCareStartAge = budget.LongTermCareStartAge
		summary.DataQuality = budget.DataQuality
		source := strings.TrimSpace(budget.Source)
		if source == "" {
			source = "manual"
		}
		summary.Source = "wellness:" + source
	}
	if scenario != nil {
		if summary.ProfileID == 0 {
			summary.ProfileID = scenario.ProfileID
		}
		summary.ScenarioID = scenario.ID
		summary.HealthSpanYears = scenario.HealthSpanYears
		summary.CareDurationYears = scenario.CareDurationYears
		if budget == nil {
			summary.Source = "wellness:scenario_only"
		}
	}
	warnings := []string{"健康管理数据仅作为退休规划假设/预算建议，不构成临床诊断或治疗建议；不会自动修改预期寿命或写入退休方案，需用户显式确认后手工采用"}
	if budget == nil {
		warnings = append(warnings, "健康档案尚未配置医疗/长期照护预算")
	} else {
		if budget.DataQuality != DataQualityUserConfirmed {
			warnings = append(warnings, "预算数据质量为 "+budget.DataQuality+"，建议在健康档案中确认后使用")
		}
		if budget.MedicalExpenseMonthly == 0 && budget.LongTermCareMonthly == 0 {
			warnings = append(warnings, "医疗/长期照护月预算均为 0，请确认是否已填写")
		}
	}
	if scenario == nil {
		warnings = append(warnings, "健康档案尚未配置启用的健康寿命情景")
	}
	summary.Warnings = warnings
	return summary, nil
}
