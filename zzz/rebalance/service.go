package rebalance

import (
	"context"
	"database/sql"
	"math"
	"strings"
)

type AccessScope struct {
	UserID int64
	All    bool
}

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func normalizeSubjectID(id *int64) *int64 {
	if id == nil || *id <= 0 {
		return nil
	}
	v := *id
	return &v
}

func validateProfile(p *Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return newErr(ErrInvalidParams, "配置模型名称不能为空")
	}
	if len([]rune(p.Name)) > 120 {
		return newErr(ErrInvalidParams, "配置模型名称不能超过 120 个字符")
	}
	p.Currency = strings.ToUpper(strings.TrimSpace(p.Currency))
	if p.Currency == "" {
		p.Currency = "CNY"
	}
	if p.Currency != "CNY" {
		return newErr(ErrInvalidCurrency, "当前配置模型币种仅支持 CNY")
	}
	if !isFinite(p.DriftThresholdPercent) || p.DriftThresholdPercent < 0 || p.DriftThresholdPercent > 100 {
		return newErr(ErrInvalidAmount, "默认偏离阈值需在 0 到 100 个百分点之间")
	}
	p.Status = strings.ToLower(strings.TrimSpace(p.Status))
	if p.Status == "" {
		p.Status = ProfileStatusActive
	}
	if !validProfileStatuses[p.Status] {
		return newErr(ErrInvalidStatus, "配置模型状态仅支持 active/paused/archived")
	}
	p.DriftThresholdPercent = round4(p.DriftThresholdPercent)
	p.Note = strings.TrimSpace(p.Note)
	return nil
}

func validateTargets(items []TargetItem) ([]TargetItem, error) {
	if len(items) == 0 {
		return nil, newErr(ErrTargetSum, "配置目标不能为空且目标比例合计必须为 100%")
	}
	if len(items) > 50 {
		return nil, newErr(ErrInvalidParams, "单个配置模型最多 50 个资产分类目标")
	}
	normalized := make([]TargetItem, 0, len(items))
	seen := make(map[string]bool, len(items))
	total := 0.0
	for _, it := range items {
		cls := strings.ToLower(strings.TrimSpace(it.AssetClass))
		if cls == "" {
			return nil, newErr(ErrInvalidTarget, "资产分类不能为空")
		}
		if len(cls) > 32 {
			return nil, newErr(ErrInvalidTarget, "资产分类不能超过 32 个字符")
		}
		if seen[cls] {
			return nil, newErr(ErrDuplicateTarget, "同一资产分类不能重复设置目标")
		}
		if !isFinite(it.TargetPercent) || it.TargetPercent < 0 || it.TargetPercent > 100 {
			return nil, newErr(ErrInvalidTarget, "目标比例需在 0 到 100 之间")
		}
		if !isFinite(it.TolerancePercent) || it.TolerancePercent < 0 || it.TolerancePercent > 100 {
			return nil, newErr(ErrInvalidTarget, "覆盖容忍阈值需在 0 到 100 个百分点之间")
		}
		seen[cls] = true
		item := TargetItem{
			AssetClass: cls, TargetPercent: round4(it.TargetPercent),
			TolerancePercent: round4(it.TolerancePercent),
		}
		total += item.TargetPercent
		normalized = append(normalized, item)
	}
	if math.Abs(total-100) > 0.01 {
		return nil, newErrDetail(ErrTargetSum, "配置目标比例合计必须为 100%%，当前为 %.2f%%", total)
	}
	return normalized, nil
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
		return newErr(ErrProfileForbidden, "无权使用指定财务主体")
	}
	return nil
}

func (s *Service) ensureAccess(ctx context.Context, p *Profile, scope AccessScope) error {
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
	return newErr(ErrProfileForbidden, "无权访问该配置模型")
}

func (s *Service) loadAccessibleProfile(ctx context.Context, id int64, scope AccessScope) (*Profile, error) {
	p, err := s.repo.GetProfile(ctx, id)
	if err == sql.ErrNoRows {
		return nil, newErr(ErrProfileNotFound, "配置模型不存在")
	}
	if err != nil {
		return nil, err
	}
	if err := s.ensureAccess(ctx, p, scope); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *Service) buildView(ctx context.Context, p *Profile) (*ProfileView, error) {
	targets, err := s.repo.ListTargets(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	return &ProfileView{Profile: *p, Targets: targets}, nil
}

func (s *Service) CreateProfile(ctx context.Context, req *CreateProfileReq, actor string, scope AccessScope) (*ProfileView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	threshold := 5.0
	if req.DriftThresholdPercent != nil {
		threshold = *req.DriftThresholdPercent
	}
	p := &Profile{
		SubjectID: normalizeSubjectID(req.SubjectID), OwnerUserID: scope.UserID,
		Name: req.Name, Currency: req.Currency, DriftThresholdPercent: threshold,
		Status: req.Status, Note: req.Note, CreatedBy: actor, UpdatedBy: actor,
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
	return s.buildView(ctx, created)
}

func (s *Service) UpdateProfile(ctx context.Context, id int64, req *UpdateProfileReq, actor string, scope AccessScope) (*ProfileView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	p, err := s.loadAccessibleProfile(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		p.SubjectID = normalizeSubjectID(req.SubjectID)
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Currency != nil {
		p.Currency = *req.Currency
	}
	if req.DriftThresholdPercent != nil {
		p.DriftThresholdPercent = *req.DriftThresholdPercent
	}
	if req.Status != nil {
		p.Status = *req.Status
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
		if err == sql.ErrNoRows {
			return nil, newErr(ErrProfileNotFound, "配置模型不存在")
		}
		return nil, err
	}
	updated, err := s.repo.GetProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, updated)
}

func (s *Service) DeleteProfile(ctx context.Context, id int64, actor string, scope AccessScope) error {
	if _, err := s.loadAccessibleProfile(ctx, id, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteProfile(ctx, id, actor); err != nil {
		if err == sql.ErrNoRows {
			return newErr(ErrProfileNotFound, "配置模型不存在")
		}
		return err
	}
	return nil
}

func (s *Service) GetProfile(ctx context.Context, id int64, scope AccessScope) (*ProfileView, error) {
	p, err := s.loadAccessibleProfile(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, p)
}

func (s *Service) ListProfiles(ctx context.Context, req *ListProfilesReq, scope AccessScope) (*ProfileListResp, error) {
	if req == nil {
		req = &ListProfilesReq{}
	}
	req.Normalize()
	rows, err := s.repo.ListProfiles(ctx, req, scope)
	if err != nil {
		return nil, err
	}
	total := len(rows)
	start := req.Offset()
	if start > total {
		start = total
	}
	end := start + req.PageSize
	if end > total {
		end = total
	}
	items := make([]ProfileView, 0, end-start)
	for i := start; i < end; i++ {
		view, err := s.buildView(ctx, &rows[i])
		if err != nil {
			return nil, err
		}
		items = append(items, *view)
	}
	return &ProfileListResp{
		Items: items, HasMore: end < total, Total: total, Page: req.Page, PageSize: req.PageSize,
	}, nil
}

func (s *Service) ListTargets(ctx context.Context, profileID int64, scope AccessScope) (*TargetListResp, error) {
	if _, err := s.loadAccessibleProfile(ctx, profileID, scope); err != nil {
		return nil, err
	}
	targets, err := s.repo.ListTargets(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return &TargetListResp{Items: targets}, nil
}

func (s *Service) ReplaceTargets(ctx context.Context, profileID int64, req *ReplaceTargetsReq, scope AccessScope) (*ProfileView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	if _, err := s.loadAccessibleProfile(ctx, profileID, scope); err != nil {
		return nil, err
	}
	normalized, err := validateTargets(req.Items)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceTargets(ctx, profileID, normalized); err != nil {
		return nil, err
	}
	return s.GetProfile(ctx, profileID, scope)
}
