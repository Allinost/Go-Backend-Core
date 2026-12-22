package financehealth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"
)

// HealthError 健康中心业务错误。
type HealthError struct {
	Code    string
	Message string
}

func (e *HealthError) Error() string { return e.Message }

const (
	ErrInvalidRequest    = "invalid_request"
	ErrInvalidCategory   = "invalid_category"
	ErrFindingNotFound   = "finding_not_found"
	ErrUnsupportedAction = "unsupported_action"
)

func NewHealthError(code, message string) *HealthError {
	return &HealthError{Code: code, Message: message}
}

// AccessScope 当前调用者的财务主体访问范围。
type AccessScope struct {
	UserID int64
	All    bool
}

const dismissalScopeGlobal = "global"

// dismissalScopeKey 管理员忽略写入全局作用域，普通用户写入个人作用域。
func dismissalScopeKey(scope AccessScope) string {
	if scope.All {
		return dismissalScopeGlobal
	}
	return "user:" + strconv.FormatInt(scope.UserID, 10)
}

// visibleDismissalScopeKeys 管理员只加载全局忽略项；普通用户加载全局 + 自己的个人忽略项。
func visibleDismissalScopeKeys(scope AccessScope) []string {
	if scope.All {
		return []string{dismissalScopeGlobal}
	}
	return []string{dismissalScopeGlobal, dismissalScopeKey(scope)}
}

type fixRefresher interface {
	RefreshFxRates(ctx context.Context, currencies []string) error
}

// Service 财务健康中心服务：注册检查器、汇总 finding、维护忽略与自动修复。
type Service struct {
	repo        *Repository
	checkers    []Checker
	seenCodes   map[string]bool
	categories  []string
	fxRefresher fixRefresher
}

// NewService 创建服务并注册内置检查器。
func NewService(repo *Repository) *Service {
	s := &Service{
		repo:      repo,
		seenCodes: make(map[string]bool),
	}
	for _, checker := range builtinCheckers() {
		_ = s.RegisterChecker(checker)
	}
	return s
}

// SetFxRefresher 注入资产模块的汇率同步能力，供安全自动修复使用。
func (s *Service) SetFxRefresher(refresher fixRefresher) {
	s.fxRefresher = refresher
}

// RegisterChecker 注册扩展检查器；Code 必须唯一。
func (s *Service) RegisterChecker(checker Checker) error {
	if checker == nil {
		return NewHealthError(ErrInvalidRequest, "检查器不能为空")
	}
	code := strings.TrimSpace(checker.Code())
	if code == "" {
		return NewHealthError(ErrInvalidRequest, "检查器 Code 不能为空")
	}
	if s.seenCodes[code] {
		return NewHealthError(ErrInvalidRequest, "检查器 Code 重复: "+code)
	}
	category := strings.TrimSpace(checker.Category())
	if category == "" {
		return NewHealthError(ErrInvalidRequest, "检查器分类不能为空: "+code)
	}
	s.seenCodes[code] = true
	s.checkers = append(s.checkers, checker)
	found := false
	for _, c := range s.categories {
		if c == category {
			found = true
			break
		}
	}
	if !found {
		s.categories = append(s.categories, category)
	}
	return nil
}

// CategoryList 已注册检查分类。
func (s *Service) CategoryList() []string {
	out := make([]string, len(s.categories))
	copy(out, s.categories)
	return out
}

// Run 执行健康检查并合并忽略项，返回按严重级别排序的 finding 列表。
func (s *Service) Run(ctx context.Context, category string, scope AccessScope) (*CheckResponse, error) {
	start := time.Now()
	category = strings.ToLower(strings.TrimSpace(category))
	if category != "" {
		valid := false
		for _, c := range s.categories {
			if c == category {
				valid = true
				break
			}
		}
		if !valid {
			return nil, NewHealthError(ErrInvalidCategory, "未知检查分类: "+category)
		}
	}
	dismissals, err := s.repo.ListDismissals(ctx, visibleDismissalScopeKeys(scope))
	if err != nil {
		return nil, err
	}
	findings := make([]Finding, 0)
	for _, checker := range s.checkers {
		if category != "" && checker.Category() != category {
			continue
		}
		if checker.AdminOnly() && !scope.All {
			continue
		}
		items, err := checker.Check(ctx, s.repo, scope)
		if err != nil {
			return nil, err
		}
		for i := range items {
			item := &items[i]
			if item.Code == "" {
				item.Code = checker.Code()
			}
			if item.Category == "" {
				item.Category = checker.Category()
			}
			if item.Severity == "" {
				item.Severity = SeverityInfo
			}
			finalizeFinding(item)
			if d, ok := dismissals[item.Key+"|"+item.DataHash]; ok {
				item.Dismissed = true
				item.DismissedBy = d.DismissedBy
				item.DismissNote = d.Note
				at := d.UpdatedAt
				item.DismissedAt = &at
			}
			findings = append(findings, *item)
		}
	}
	sortFindings(findings)
	return &CheckResponse{
		CheckedAt:  time.Now().UTC(),
		DurationMS: time.Since(start).Milliseconds(),
		Categories: s.CategoryList(),
		Findings:   findings,
		Summary:    summarizeFindings(findings),
	}, nil
}

// Dismiss 忽略指定 finding；先校验 key 与 data_hash 仍对应当前检查结果。
func (s *Service) Dismiss(ctx context.Context, req *DismissReq, actor string, scope AccessScope) (*Dismissal, error) {
	key := strings.TrimSpace(req.Key)
	dataHash := strings.TrimSpace(req.DataHash)
	if key == "" || dataHash == "" {
		return nil, NewHealthError(ErrInvalidRequest, "key 与 data_hash 不能为空")
	}
	resp, err := s.Run(ctx, "", scope)
	if err != nil {
		return nil, err
	}
	var found *Finding
	for i := range resp.Findings {
		if resp.Findings[i].Key == key && resp.Findings[i].DataHash == dataHash {
			found = &resp.Findings[i]
			break
		}
	}
	if found == nil {
		return nil, NewHealthError(ErrFindingNotFound, "finding 不存在或数据已变化，请重新检查")
	}
	return s.repo.Dismiss(ctx, found.Key, found.DataHash, dismissalScopeKey(scope), found.Code, found.EntityType, found.EntityID, strings.TrimSpace(req.Note), actor)
}

// Fix 执行安全的幂等自动修复并记录修复日志。
func (s *Service) Fix(ctx context.Context, req *FixReq, actor string, scope AccessScope) (*FixResult, error) {
	key := strings.TrimSpace(req.Key)
	dataHash := strings.TrimSpace(req.DataHash)
	action := strings.TrimSpace(req.Action)
	if key == "" || dataHash == "" || action == "" {
		return nil, NewHealthError(ErrInvalidRequest, "key、data_hash 与 action 不能为空")
	}
	resp, err := s.Run(ctx, "", scope)
	if err != nil {
		return nil, err
	}
	var found *Finding
	for i := range resp.Findings {
		if resp.Findings[i].Key == key && resp.Findings[i].DataHash == dataHash {
			found = &resp.Findings[i]
			break
		}
	}
	if found == nil {
		return nil, NewHealthError(ErrFindingNotFound, "finding 不存在或数据已变化，请重新检查")
	}
	if found.FixAction == nil {
		return nil, NewHealthError(ErrUnsupportedAction, "该 finding 没有可用的自动修复动作")
	}
	if found.FixAction.ID != action {
		return nil, NewHealthError(ErrUnsupportedAction, "修复动作与 finding 不匹配")
	}
	status := "success"
	message := ""
	switch action {
	case "fetch_fx":
		currency, _ := found.FixAction.Params["currency"].(string)
		if currency == "" {
			currency = found.EntityID
		}
		if s.fxRefresher == nil {
			status = "failed"
			message = "汇率同步服务不可用"
		} else if err := s.fxRefresher.RefreshFxRates(ctx, []string{currency}); err != nil {
			status = "failed"
			message = err.Error()
		} else {
			message = "已同步 " + currency + " 汇率"
		}
	default:
		return nil, NewHealthError(ErrUnsupportedAction, "不支持的修复动作: "+action)
	}
	logID, err := s.repo.SaveFixLog(ctx, found.Key, found.DataHash, action, status, message, actor)
	if err != nil {
		return nil, err
	}
	return &FixResult{Action: action, Status: status, Message: message, LogID: logID}, nil
}

// ListDismissals 返回忽略项，按更新时间倒序。非管理员只返回当前可见 finding 对应的忽略项。
func (s *Service) ListDismissals(ctx context.Context, scope AccessScope) ([]Dismissal, error) {
	items, err := s.repo.ListDismissals(ctx, visibleDismissalScopeKeys(scope))
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool(nil)
	if !scope.All {
		resp, err := s.Run(ctx, "", scope)
		if err != nil {
			return nil, err
		}
		allowed = make(map[string]bool, len(resp.Findings))
		for _, item := range resp.Findings {
			allowed[item.Key+"|"+item.DataHash] = true
		}
	}
	out := make([]Dismissal, 0, len(items))
	for _, item := range items {
		if allowed != nil && !allowed[item.FindingKey+"|"+item.DataHash] {
			continue
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.After(out[j].UpdatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// finalizeFinding 补齐 Key/DataHash/ID。DataHash 绑定消息与明细，数据变化后忽略自动失效。
func finalizeFinding(f *Finding) {
	if f.Key == "" {
		f.Key = f.Code + ":" + f.EntityType + ":" + f.EntityID
	}
	h := sha256.New()
	parts := []string{
		f.Key, f.Code, f.Severity, f.Category, f.EntityType, f.EntityID,
		f.EntityName, f.Message, f.Detail,
	}
	if f.FixAction != nil {
		parts = append(parts, f.FixAction.ID)
	}
	for _, part := range parts {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	f.DataHash = hex.EncodeToString(h.Sum(nil))
	idSeed := sha256.Sum256([]byte(f.Key + "|" + f.DataHash))
	f.ID = hex.EncodeToString(idSeed[:8])
}

func severityRank(severity string) int {
	switch severity {
	case SeverityCritical:
		return 0
	case SeverityError:
		return 1
	case SeverityWarning:
		return 2
	case SeverityInfo:
		return 3
	default:
		return 4
	}
}

func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(i, j int) bool {
		ri, rj := severityRank(findings[i].Severity), severityRank(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].Category != findings[j].Category {
			return findings[i].Category < findings[j].Category
		}
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Key < findings[j].Key
	})
}

func summarizeFindings(findings []Finding) HealthSummary {
	summary := HealthSummary{Total: len(findings)}
	for _, item := range findings {
		if item.Dismissed {
			summary.Dismissed++
			continue
		}
		summary.Open++
		switch item.Severity {
		case SeverityCritical:
			summary.Critical++
		case SeverityError:
			summary.Error++
		case SeverityWarning:
			summary.Warning++
		case SeverityInfo:
			summary.Info++
		}
	}
	return summary
}
