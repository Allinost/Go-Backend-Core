package goals

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const goalDateLayout = "2006-01-02"

// AccessScope 当前调用者的目标访问范围。
type AccessScope struct {
	UserID int64
	All    bool
}

// Service 理财目标业务逻辑：CRUD、账户份额估值与储蓄投影。
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
func round6(v float64) float64 { return math.Round(v*1000000) / 1000000 }

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func parseGoalDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, newErr(ErrInvalidDate, "目标日期不能为空，格式应为 YYYY-MM-DD")
	}
	t, err := time.ParseInLocation(goalDateLayout, value, time.Local)
	if err != nil {
		return time.Time{}, newErrDetail(ErrInvalidDate, "目标日期格式错误，应为 YYYY-MM-DD: %s", value)
	}
	return t, nil
}

func monthsBetween(from, to time.Time) int {
	months := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
	if months < 0 {
		return 0
	}
	return months
}

func normalizeSubjectID(id *int64) *int64 {
	if id == nil || *id <= 0 {
		return nil
	}
	v := *id
	return &v
}

func appendWarning(warnings []string, msg string) []string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return warnings
	}
	for _, w := range warnings {
		if w == msg {
			return warnings
		}
	}
	return append(warnings, msg)
}

func validateGoalShape(g *Goal) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return newErr(ErrInvalidParams, "目标名称不能为空")
	}
	if len([]rune(g.Name)) > 120 {
		return newErr(ErrInvalidParams, "目标名称不能超过 120 个字符")
	}
	g.Description = strings.TrimSpace(g.Description)
	g.Note = strings.TrimSpace(g.Note)
	g.GoalType = strings.ToLower(strings.TrimSpace(g.GoalType))
	if g.GoalType == "" {
		g.GoalType = GoalTypeCustom
	}
	if len(g.GoalType) > 32 {
		return newErr(ErrInvalidParams, "目标类型不能超过 32 个字符")
	}
	if !isFinite(g.TargetAmount) || g.TargetAmount <= 0 {
		return newErr(ErrInvalidAmount, "目标金额必须大于 0")
	}
	if _, err := parseGoalDate(g.TargetDate); err != nil {
		return err
	}
	g.TargetDate = strings.TrimSpace(g.TargetDate)
	g.Currency = strings.ToUpper(strings.TrimSpace(g.Currency))
	if g.Currency == "" {
		g.Currency = "CNY"
	}
	if g.Currency != "CNY" {
		return newErr(ErrInvalidCurrency, "目标币种当前仅支持 CNY（估值口径统一为 CNY）")
	}
	if !isFinite(g.MonthlyContribution) || g.MonthlyContribution < 0 {
		return newErr(ErrInvalidAmount, "每月储蓄投入不能为负数")
	}
	for name, val := range map[string]float64{
		"conservative_return": g.ConservativeReturn,
		"base_return":         g.BaseReturn,
		"optimistic_return":   g.OptimisticReturn,
	} {
		if !isFinite(val) || val < -0.5 || val > 1 {
			return newErrDetail(ErrInvalidReturn, "%s 应在 -0.5 到 1 之间", name)
		}
	}
	if g.ConservativeReturn > g.BaseReturn || g.BaseReturn > g.OptimisticReturn {
		return newErr(ErrInvalidReturn, "三情景收益率需满足 保守 <= 基准 <= 乐观")
	}
	g.Status = strings.ToLower(strings.TrimSpace(g.Status))
	if g.Status == "" {
		g.Status = GoalStatusActive
	}
	if !validGoalStatuses[g.Status] {
		return newErr(ErrInvalidStatus, "目标状态仅支持 active/paused/archived")
	}
	g.TargetAmount = round4(g.TargetAmount)
	g.MonthlyContribution = round4(g.MonthlyContribution)
	g.ConservativeReturn = round6(g.ConservativeReturn)
	g.BaseReturn = round6(g.BaseReturn)
	g.OptimisticReturn = round6(g.OptimisticReturn)
	return nil
}

func (s *Service) validateGoalSubject(ctx context.Context, g *Goal, scope AccessScope) error {
	if g.SubjectID == nil {
		return nil
	}
	exists, allowed, err := s.repo.SubjectAccessible(ctx, *g.SubjectID, scope.UserID, scope.All)
	if err != nil {
		return err
	}
	if !exists {
		return newErr(ErrSubjectNotFound, "财务主体不存在")
	}
	if !allowed {
		return newErr(ErrGoalForbidden, "无权使用指定财务主体")
	}
	return nil
}

func (s *Service) ensureGoalAccess(ctx context.Context, g *Goal, scope AccessScope) error {
	if scope.All || g.OwnerUserID == scope.UserID {
		return nil
	}
	if g.SubjectID != nil {
		_, allowed, err := s.repo.SubjectAccessible(ctx, *g.SubjectID, scope.UserID, false)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return newErr(ErrGoalForbidden, "无权访问该理财目标")
}

// validateGoalAccountSubject 校验绑定账户所属财务主体对当前调用者可见；无主体历史账户保持兼容。
func (s *Service) validateGoalAccountSubject(ctx context.Context, info *GoalAccountInfo, scope AccessScope) error {
	if scope.All || info == nil || info.SubjectID == nil || *info.SubjectID <= 0 {
		return nil
	}
	exists, allowed, err := s.repo.SubjectAccessible(ctx, *info.SubjectID, scope.UserID, false)
	if err != nil {
		return err
	}
	if !exists || !allowed {
		return newErr(ErrGoalForbidden, "无权绑定该账户所属财务主体")
	}
	return nil
}

func (s *Service) loadAccessibleGoal(ctx context.Context, id int64, scope AccessScope) (*Goal, error) {
	g, err := s.repo.GetGoal(ctx, id)
	if err == sql.ErrNoRows {
		return nil, newErr(ErrGoalNotFound, "理财目标不存在")
	}
	if err != nil {
		return nil, err
	}
	if err := s.ensureGoalAccess(ctx, g, scope); err != nil {
		return nil, err
	}
	return g, nil
}

// CreateGoal 创建理财目标。
func (s *Service) CreateGoal(ctx context.Context, req *CreateGoalReq, actor string, scope AccessScope) (*GoalView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	base := 0.05
	if req.BaseReturn != nil {
		base = *req.BaseReturn
	}
	conservative := base - 0.02
	if req.ConservativeReturn != nil {
		conservative = *req.ConservativeReturn
	}
	optimistic := base + 0.03
	if req.OptimisticReturn != nil {
		optimistic = *req.OptimisticReturn
	}
	g := &Goal{
		SubjectID: normalizeSubjectID(req.SubjectID), OwnerUserID: scope.UserID,
		Name: req.Name, Description: req.Description, GoalType: req.GoalType,
		TargetAmount: req.TargetAmount, TargetDate: req.TargetDate, Currency: req.Currency,
		MonthlyContribution: req.MonthlyContribution,
		ConservativeReturn:  conservative, BaseReturn: base, OptimisticReturn: optimistic,
		Status: req.Status, Note: req.Note, CreatedBy: actor, UpdatedBy: actor,
	}
	if err := validateGoalShape(g); err != nil {
		return nil, err
	}
	if err := s.validateGoalSubject(ctx, g, scope); err != nil {
		return nil, err
	}
	created, err := s.repo.CreateGoal(ctx, g)
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, created)
}

// UpdateGoal 更新理财目标。
func (s *Service) UpdateGoal(ctx context.Context, id int64, req *UpdateGoalReq, actor string, scope AccessScope) (*GoalView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	g, err := s.loadAccessibleGoal(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if req.SubjectID != nil {
		g.SubjectID = normalizeSubjectID(req.SubjectID)
	}
	if req.Name != nil {
		g.Name = *req.Name
	}
	if req.Description != nil {
		g.Description = *req.Description
	}
	if req.GoalType != nil {
		g.GoalType = *req.GoalType
	}
	if req.TargetAmount != nil {
		g.TargetAmount = *req.TargetAmount
	}
	if req.TargetDate != nil {
		g.TargetDate = *req.TargetDate
	}
	if req.Currency != nil {
		g.Currency = *req.Currency
	}
	if req.MonthlyContribution != nil {
		g.MonthlyContribution = *req.MonthlyContribution
	}
	if req.ConservativeReturn != nil {
		g.ConservativeReturn = *req.ConservativeReturn
	}
	if req.BaseReturn != nil {
		g.BaseReturn = *req.BaseReturn
	}
	if req.OptimisticReturn != nil {
		g.OptimisticReturn = *req.OptimisticReturn
	}
	if req.Status != nil {
		g.Status = *req.Status
	}
	if req.Note != nil {
		g.Note = *req.Note
	}
	g.UpdatedBy = actor
	if err := validateGoalShape(g); err != nil {
		return nil, err
	}
	if err := s.validateGoalSubject(ctx, g, scope); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateGoal(ctx, g); err != nil {
		if err == sql.ErrNoRows {
			return nil, newErr(ErrGoalNotFound, "理财目标不存在")
		}
		return nil, err
	}
	updated, err := s.repo.GetGoal(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, updated)
}

// DeleteGoal 软删除理财目标。
func (s *Service) DeleteGoal(ctx context.Context, id int64, actor string, scope AccessScope) error {
	if _, err := s.loadAccessibleGoal(ctx, id, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteGoal(ctx, id, actor); err != nil {
		if err == sql.ErrNoRows {
			return newErr(ErrGoalNotFound, "理财目标不存在")
		}
		return err
	}
	return nil
}

// ListGoals 查询目标列表与汇总，并计算每个目标的账户估值与进度。
func (s *Service) ListGoals(ctx context.Context, req *ListGoalsReq, scope AccessScope) (*GoalListResp, error) {
	if req == nil {
		req = &ListGoalsReq{}
	}
	req.Normalize()
	rows, err := s.repo.ListGoals(ctx, req, scope)
	if err != nil {
		return nil, err
	}
	goalPtrs := make([]*Goal, len(rows))
	for i := range rows {
		goalPtrs[i] = &rows[i]
	}
	views, err := s.buildViews(ctx, goalPtrs)
	if err != nil {
		return nil, err
	}
	summary := GoalSummary{}
	for i := range views {
		view := &views[i]
		summary.Goals++
		if view.Status == GoalStatusActive {
			summary.Active++
		}
		if view.TargetAmount > 0 && view.CurrentValue+1e-6 >= view.TargetAmount {
			summary.Achieved++
		}
		summary.TotalTargetAmount += view.TargetAmount
		summary.TotalCurrentValue += view.CurrentValue
	}
	summary.TotalTargetAmount = round4(summary.TotalTargetAmount)
	summary.TotalCurrentValue = round4(summary.TotalCurrentValue)
	if summary.TotalTargetAmount > 0 {
		summary.OverallProgressPercent = round2(summary.TotalCurrentValue / summary.TotalTargetAmount * 100)
	}
	total := len(views)
	start := req.Offset()
	if start > total {
		start = total
	}
	end := start + req.PageSize
	if end > total {
		end = total
	}
	items := make([]GoalView, 0, end-start)
	items = append(items, views[start:end]...)
	return &GoalListResp{
		Items: items, HasMore: end < total, Total: total, Page: req.Page, PageSize: req.PageSize,
		Summary: summary,
	}, nil
}

// GetGoal 返回目标详情（含账户份额估值与进度）。
func (s *Service) GetGoal(ctx context.Context, id int64, scope AccessScope) (*GoalView, error) {
	g, err := s.loadAccessibleGoal(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	return s.buildView(ctx, g)
}

// ListGoalShares 返回目标账户份额与估值明细。
func (s *Service) ListGoalShares(ctx context.Context, id int64, scope AccessScope) (*GoalSharesResp, error) {
	view, err := s.GetGoal(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	return &GoalSharesResp{
		Items: view.Shares, Breakdown: view.ShareBreakdown,
		CurrentValue: view.CurrentValue, Warnings: view.Warnings,
	}, nil
}

// ReplaceGoalShares 全量替换目标账户份额，并校验账户存在性与跨目标份额合计不超过 100%。
func (s *Service) ReplaceGoalShares(ctx context.Context, id int64, req *ReplaceSharesReq, scope AccessScope) (*GoalView, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	if _, err := s.loadAccessibleGoal(ctx, id, scope); err != nil {
		return nil, err
	}
	if len(req.Items) > 100 {
		return nil, newErr(ErrInvalidParams, "单个目标最多关联 100 个账户份额")
	}
	normalized := make([]GoalShareItem, 0, len(req.Items))
	seen := make(map[string]bool, len(req.Items))
	for _, item := range req.Items {
		kind := strings.ToLower(strings.TrimSpace(item.AccountKind))
		if kind == "" {
			kind = AccountKindAsset
		}
		if !validAccountKinds[kind] {
			return nil, newErr(ErrInvalidAccountKind, "账户类型仅支持 asset 或 ia")
		}
		accountID := strings.TrimSpace(item.AccountID)
		if accountID == "" {
			return nil, newErr(ErrAccountNotFound, "账户 ID 不能为空")
		}
		if !isFinite(item.SharePercent) || item.SharePercent <= 0 || item.SharePercent > 100 {
			return nil, newErr(ErrInvalidShare, "账户份额百分比需在 0 到 100 之间")
		}
		share := round4(item.SharePercent)
		key := kind + "|" + accountID
		if seen[key] {
			return nil, newErr(ErrDuplicateShare, "同一账户不能重复设置份额")
		}
		seen[key] = true

		var info *GoalAccountInfo
		var err error
		if kind == AccountKindAsset {
			numericID, perr := strconv.ParseInt(accountID, 10, 64)
			if perr != nil || numericID <= 0 {
				return nil, newErr(ErrAccountNotFound, "资产账户不存在")
			}
			info, err = s.repo.GetAssetAccountForGoal(ctx, numericID)
			if err == sql.ErrNoRows {
				return nil, newErr(ErrAccountNotFound, "资产账户不存在")
			}
		} else {
			info, err = s.repo.GetIAAccountForGoal(ctx, accountID)
			if err == sql.ErrNoRows {
				return nil, newErr(ErrAccountNotFound, "投资分析账户不存在")
			}
		}
		if err != nil {
			return nil, err
		}
		if err := s.validateGoalAccountSubject(ctx, info, scope); err != nil {
			return nil, err
		}
		normalized = append(normalized, GoalShareItem{
			AccountKind: kind, AccountID: accountID, SharePercent: share,
		})
	}
	// 跨目标份额上限在 ReplaceShares 事务内加锁复核，避免并发写入突破 100%。
	if err := s.repo.ReplaceShares(ctx, id, normalized); err != nil {
		return nil, err
	}
	return s.GetGoal(ctx, id, scope)
}

func (s *Service) lookupGoalAccount(ctx context.Context, kind, accountID string) (*GoalAccountInfo, error) {
	switch kind {
	case AccountKindAsset:
		numericID, err := strconv.ParseInt(accountID, 10, 64)
		if err != nil || numericID <= 0 {
			return nil, sql.ErrNoRows
		}
		return s.repo.GetAssetAccountForGoal(ctx, numericID)
	case AccountKindIA:
		return s.repo.GetIAAccountForGoal(ctx, accountID)
	default:
		return nil, sql.ErrNoRows
	}
}

func assetAmountToCNY(amount float64, currency string, rates map[string]float64) (float64, bool) {
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if ccy == "" || ccy == "CNY" {
		return amount, true
	}
	rate := rates[ccy]
	if rate <= 0 {
		return 0, false
	}
	return amount * rate, true
}

func iaRateToCNY(rates map[string]float64, currency string) (float64, bool) {
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if ccy == "" || ccy == "CNY" {
		return 1, true
	}
	for _, key := range []string{"CNY->" + ccy, ccy + "->CNY"} {
		if rate := rates[key]; rate > 0 {
			return rate, true
		}
	}
	return 0, false
}

// buildView 计算单个目标当前价值、进度与账户份额明细。
func (s *Service) buildView(ctx context.Context, g *Goal) (*GoalView, error) {
	views, err := s.buildViews(ctx, []*Goal{g})
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return nil, sql.ErrNoRows
	}
	return &views[0], nil
}

// buildViews 批量计算多个目标的当前价值、进度与账户份额明细，合并份额/汇率/账户读取避免 N+1。
func (s *Service) buildViews(ctx context.Context, goals []*Goal) ([]GoalView, error) {
	views := make([]GoalView, 0, len(goals))
	if len(goals) == 0 {
		return views, nil
	}
	goalIDs := make([]int64, len(goals))
	for i, g := range goals {
		goalIDs[i] = g.ID
	}
	sharesByGoal, err := s.repo.ListSharesByGoals(ctx, goalIDs)
	if err != nil {
		return nil, err
	}
	assetIDs := make([]int64, 0)
	iaIDs := make([]string, 0)
	seenAsset := make(map[int64]bool)
	seenIA := make(map[string]bool)
	for _, g := range goals {
		for _, sh := range sharesByGoal[g.ID] {
			switch sh.AccountKind {
			case AccountKindAsset:
				id, perr := strconv.ParseInt(sh.AccountID, 10, 64)
				if perr == nil && id > 0 && !seenAsset[id] {
					seenAsset[id] = true
					assetIDs = append(assetIDs, id)
				}
			case AccountKindIA:
				if !seenIA[sh.AccountID] {
					seenIA[sh.AccountID] = true
					iaIDs = append(iaIDs, sh.AccountID)
				}
			}
		}
	}
	var assetFx, iaFx map[string]float64
	assetAccounts := make(map[int64]*GoalAccountInfo)
	iaAccounts := make(map[string]*GoalAccountInfo)
	iaValues := make(map[string]map[string]float64)
	if len(assetIDs) > 0 {
		assetFx, err = s.repo.AssetFxRatesToCNY(ctx)
		if err != nil {
			return nil, err
		}
		assetAccounts, err = s.repo.GetAssetAccountsByIDs(ctx, assetIDs)
		if err != nil {
			return nil, err
		}
	}
	if len(iaIDs) > 0 {
		iaFx, err = s.repo.IAFxRates(ctx)
		if err != nil {
			return nil, err
		}
		iaAccounts, err = s.repo.GetIAAccountsByIDs(ctx, iaIDs)
		if err != nil {
			return nil, err
		}
		iaValues, err = s.repo.IAAccountValuesByCurrencyBatch(ctx, iaIDs)
		if err != nil {
			return nil, err
		}
	}
	for _, g := range goals {
		shares := sharesByGoal[g.ID]
		if shares == nil {
			shares = make([]GoalAccountShare, 0)
		}
		view := GoalView{
			Goal: *g, Shares: shares, ShareBreakdown: make([]GoalShareValue, 0, len(shares)),
		}
		for i := range shares {
			sh := &shares[i]
			breakdown := GoalShareValue{
				AccountKind: sh.AccountKind, AccountID: sh.AccountID, SharePercent: sh.SharePercent,
			}
			var info *GoalAccountInfo
			switch sh.AccountKind {
			case AccountKindAsset:
				if id, perr := strconv.ParseInt(sh.AccountID, 10, 64); perr == nil && id > 0 {
					info = assetAccounts[id]
				}
			case AccountKindIA:
				info = iaAccounts[sh.AccountID]
			}
			if info == nil {
				warn := fmt.Sprintf("关联账户不存在或已删除（%s:%s）", sh.AccountKind, sh.AccountID)
				breakdown.Warning = warn
				view.Warnings = appendWarning(view.Warnings, warn)
				view.ShareBreakdown = append(view.ShareBreakdown, breakdown)
				continue
			}
			sh.AccountName = info.Name
			sh.AccountCurrency = info.Currency
			breakdown.AccountName = info.Name
			breakdown.Currency = info.Currency

			var valueCNY float64
			var warnings []string
			missingRate := false
			if sh.AccountKind == AccountKindAsset {
				valueCNY, _ = assetAmountToCNY(info.Balance, info.Currency, assetFx)
				if _, ok := assetAmountToCNY(0, info.Currency, assetFx); !ok {
					missingRate = true
					warnings = append(warnings, fmt.Sprintf("资产账户「%s」缺少 %s->CNY 汇率，未计入目标估值", info.Name, strings.ToUpper(info.Currency)))
				}
			} else {
				for ccy, amount := range iaValues[sh.AccountID] {
					rate, ok := iaRateToCNY(iaFx, ccy)
					if !ok {
						missingRate = true
						warnings = append(warnings, fmt.Sprintf("投资账户「%s」缺少 %s->CNY 汇率，未计入目标估值", info.Name, ccy))
						continue
					}
					valueCNY += amount * rate
				}
			}
			valueCNY = round4(valueCNY)
			allocated := round4(valueCNY * sh.SharePercent / 100)
			breakdown.AccountValueCNY = valueCNY
			breakdown.AllocatedValue = allocated
			breakdown.MissingRate = missingRate
			if len(warnings) > 0 {
				breakdown.Warning = strings.Join(warnings, "；")
				for _, w := range warnings {
					view.Warnings = appendWarning(view.Warnings, w)
				}
			}
			view.CurrentValue += allocated
			view.ShareBreakdown = append(view.ShareBreakdown, breakdown)
		}
		view.Shares = shares
		view.CurrentValue = round4(view.CurrentValue)
		if view.TargetAmount > 0 {
			view.ProgressPercent = round2(view.CurrentValue / view.TargetAmount * 100)
			view.RemainingAmount = round4(math.Max(0, view.TargetAmount-view.CurrentValue))
		}
		now := time.Now()
		asOf := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
		if target, err := parseGoalDate(view.TargetDate); err == nil {
			view.MonthsRemaining = monthsBetween(asOf, target)
		}
		views = append(views, view)
	}
	return views, nil
}

// GetGoalProjection 计算目标储蓄投影（三情景、里程碑与基准曲线）。
func (s *Service) GetGoalProjection(ctx context.Context, id int64, scope AccessScope, asOfStr string, monthsOverride int) (*GoalProjection, error) {
	view, err := s.GetGoal(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	asOf := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if strings.TrimSpace(asOfStr) != "" {
		t, perr := parseGoalDate(asOfStr)
		if perr != nil {
			return nil, perr
		}
		asOf = t
	}
	if monthsOverride < 0 {
		return nil, newErr(ErrInvalidParams, "months 必须为正整数")
	}
	return ComputeProjection(view, asOf, monthsOverride), nil
}

func monthlyRateFor(annualReturn float64) float64 {
	return math.Pow(1+annualReturn, 1.0/12) - 1
}

// futureValue 计算按月复利与月末定投后的终值。
func futureValue(present, monthlyContribution, annualReturn float64, months int) float64 {
	if months <= 0 {
		return present
	}
	m := monthlyRateFor(annualReturn)
	n := float64(months)
	if math.Abs(m) < 1e-12 {
		return present + monthlyContribution*n
	}
	factor := math.Pow(1+m, n)
	return present*factor + monthlyContribution*(factor-1)/m
}

// requiredMonthly 计算在给定期限内达到目标所需的每月投入（不足 0 时返回 0）。
func requiredMonthly(target, present, annualReturn float64, months int) float64 {
	if months <= 0 {
		return 0
	}
	m := monthlyRateFor(annualReturn)
	n := float64(months)
	var pmt float64
	if math.Abs(m) < 1e-12 {
		pmt = (target - present) / n
	} else {
		factor := math.Pow(1+m, n)
		pmt = (target - present*factor) * m / (factor - 1)
	}
	if pmt < 0 || !isFinite(pmt) {
		return 0
	}
	return pmt
}

func monthsUntilTarget(amount, present, monthlyContribution, annualReturn float64, maxMonths int) (int, bool) {
	if present+1e-9 >= amount {
		return 0, true
	}
	for month := 1; month <= maxMonths; month++ {
		if futureValue(present, monthlyContribution, annualReturn, month)+1e-9 >= amount {
			return month, true
		}
	}
	return 0, false
}

// ComputeProjection 纯函数：基于目标视图与估值日计算三情景储蓄投影、里程碑与月度基准曲线。
func ComputeProjection(view *GoalView, asOf time.Time, monthsOverride int) *GoalProjection {
	if view == nil {
		return nil
	}
	asOf = time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, asOf.Location())
	monthsRemaining := 0
	targetDateValid := false
	targetTime, err := parseGoalDate(view.TargetDate)
	if err == nil {
		targetDateValid = true
		monthsRemaining = monthsBetween(asOf, targetTime)
	}
	horizon := monthsRemaining
	if monthsOverride > 0 {
		horizon = monthsOverride
	}
	warnings := make([]string, 0, len(view.Warnings))
	for _, w := range view.Warnings {
		warnings = appendWarning(warnings, w)
	}
	if horizon > 600 {
		horizon = 600
		warnings = appendWarning(warnings, "投影期限超过 600 个月，已截断为 50 年")
	}
	if horizon < 0 {
		horizon = 0
	}
	if monthsOverride == 0 && targetDateValid && targetTime.Before(asOf) {
		warnings = appendWarning(warnings, "目标日期早于估值日，剩余月数为 0")
	}

	specs := []struct {
		name string
		ret  float64
	}{
		{name: "conservative", ret: view.ConservativeReturn},
		{name: "base", ret: view.BaseReturn},
		{name: "optimistic", ret: view.OptimisticReturn},
	}
	scenarios := make([]ProjectionScenario, 0, len(specs))
	for _, spec := range specs {
		future := futureValue(view.CurrentValue, view.MonthlyContribution, spec.ret, horizon)
		reachedDate := ""
		if month, ok := monthsUntilTarget(view.TargetAmount, view.CurrentValue, view.MonthlyContribution, spec.ret, horizon); ok {
			reachedDate = asOf.AddDate(0, month, 0).Format(goalDateLayout)
		}
		scenarios = append(scenarios, ProjectionScenario{
			Name: spec.name, AnnualReturn: round6(spec.ret), MonthlyRate: round6(monthlyRateFor(spec.ret)),
			FutureValue: round4(future), Gap: round4(future - view.TargetAmount),
			OnTrack: future+1e-6 >= view.TargetAmount, TargetReachedDate: reachedDate,
		})
	}

	curve := make([]ProjectionPoint, 0, horizon+1)
	for month := 0; month <= horizon; month++ {
		curve = append(curve, ProjectionPoint{
			Month: month, Date: asOf.AddDate(0, month, 0).Format(goalDateLayout),
			Conservative: round4(futureValue(view.CurrentValue, view.MonthlyContribution, view.ConservativeReturn, month)),
			Base:         round4(futureValue(view.CurrentValue, view.MonthlyContribution, view.BaseReturn, month)),
			Optimistic:   round4(futureValue(view.CurrentValue, view.MonthlyContribution, view.OptimisticReturn, month)),
		})
	}

	milestones := make([]ProjectionMilestone, 0, 4)
	for _, pct := range []float64{0.25, 0.5, 0.75, 1.0} {
		targetValue := round4(view.TargetAmount * pct)
		m := ProjectionMilestone{
			Percent: pct, Label: fmt.Sprintf("%.0f%%", pct*100), TargetValue: targetValue,
			Achieved: view.CurrentValue+1e-6 >= targetValue,
		}
		if !m.Achieved {
			if month, ok := monthsUntilTarget(targetValue, view.CurrentValue, view.MonthlyContribution, view.BaseReturn, horizon); ok && month > 0 {
				m.ProjectedDate = asOf.AddDate(0, month, 0).Format(goalDateLayout)
				monthCopy := month
				m.MonthsFromNow = &monthCopy
			}
		}
		milestones = append(milestones, m)
	}

	required := 0.0
	if horizon > 0 && view.CurrentValue+1e-6 < view.TargetAmount {
		required = round4(requiredMonthly(view.TargetAmount, view.CurrentValue, view.BaseReturn, horizon))
	}
	progress := 0.0
	if view.TargetAmount > 0 {
		progress = round2(view.CurrentValue / view.TargetAmount * 100)
	}
	return &GoalProjection{
		GoalID: view.ID, AsOf: asOf.Format(goalDateLayout),
		CurrentValue: round4(view.CurrentValue), TargetAmount: round4(view.TargetAmount),
		ProgressPercent: progress, MonthsRemaining: monthsRemaining, HorizonMonths: horizon,
		RequiredMonthlyContribution: required, Scenarios: scenarios,
		Milestones: milestones, Curve: curve, Warnings: warnings,
	}
}

// BuildProjectionCSV 将目标三情景月度投影导出为 CSV。
func BuildProjectionCSV(proj *GoalProjection) ([]byte, error) {
	if proj == nil {
		return nil, newErr(ErrInvalidParams, "投影结果不能为空")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{
		"month", "date", "conservative_value", "base_value", "optimistic_value",
		"target_amount", "base_progress_percent",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, p := range proj.Curve {
		progress := 0.0
		if proj.TargetAmount > 0 {
			progress = p.Base / proj.TargetAmount * 100
		}
		row := []string{
			strconv.Itoa(p.Month), p.Date,
			strconv.FormatFloat(p.Conservative, 'f', 4, 64),
			strconv.FormatFloat(p.Base, 'f', 4, 64),
			strconv.FormatFloat(p.Optimistic, 'f', 4, 64),
			strconv.FormatFloat(proj.TargetAmount, 'f', 4, 64),
			strconv.FormatFloat(progress, 'f', 2, 64),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
