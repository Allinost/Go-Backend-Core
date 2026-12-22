package rebalance

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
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

func parseAsOfDate(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local), nil
	}
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(value), time.Local)
	if err != nil {
		return time.Time{}, newErr(ErrInvalidDate, "as_of 日期格式错误，应为 YYYY-MM-DD")
	}
	return t, nil
}

func normalizeClass(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func defaultAccountAssetClass(accountType string) string {
	switch normalizeClass(accountType) {
	case "bank_card", "cash", "stored_value":
		return "cash"
	case "investment":
		return "equity"
	default:
		return "other"
	}
}

func defaultItemAssetClass(itemType string) string {
	switch normalizeClass(itemType) {
	case "stored_value":
		return "cash"
	default:
		return "other"
	}
}

func defaultIAAssetClass(assetType string) string {
	switch normalizeClass(assetType) {
	case "stock":
		return "equity"
	case "etf":
		return "etf"
	case "fund":
		return "fund"
	case "deposit":
		return "cash"
	case "wealth":
		return "fixed_income"
	default:
		if v := normalizeClass(assetType); v != "" {
			return v
		}
		return "other"
	}
}

func wsAssetAmountToCNY(amount float64, currency string, rates map[string]float64) (float64, bool) {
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

func wsIARateToCNY(rates map[string]float64, currency string) (float64, bool) {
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

func addWSWarning(warnings []string, msg string) []string {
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

// ComputeWorksheet 纯计算函数：按资产分类聚合当前持仓 CNY 价值，对比配置模型目标权重计算偏离、是否触发再平衡与买卖建议。
func ComputeWorksheet(in worksheetInput) (*WorksheetResp, error) {
	if in.Profile == nil {
		return nil, newErr(ErrInvalidParams, "配置模型不能为空")
	}
	asOf := in.AsOf
	if asOf.IsZero() {
		now := time.Now()
		asOf = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	}
	asOfStr := asOf.Format("2006-01-02")
	warnings := make([]string, 0)
	if asOfStr != time.Now().Format("2006-01-02") {
		warnings = addWSWarning(warnings, "as_of="+asOfStr+" 仅为估值标签日，历史日期不会回放当时行情，当前值仍按最新价格与余额计算")
	}
	classValues := map[string]float64{}

	for _, a := range in.Accounts {
		if !a.IncludeInAssets || a.AccountType == "expense" || a.AccountType == "revenue" {
			continue
		}
		if a.AccountType == "credit_card" || a.LiquidityClass == "liability" {
			continue
		}
		linkedIA := strings.TrimSpace(a.IAAccountID)
		if linkedIA != "" && in.IAExists[linkedIA] {
			// 关联 IA 包装账户由 IA 持仓/现金按资产分类计入，避免重复计算。
			continue
		}
		cls := normalizeClass(a.AssetClass)
		if cls == "" {
			cls = defaultAccountAssetClass(a.AccountType)
		}
		value, ok := wsAssetAmountToCNY(a.Balance, a.Currency, in.AssetFx)
		if !ok {
			warnings = addWSWarning(warnings, "资产账户「"+a.Name+"」缺少 "+strings.ToUpper(strings.TrimSpace(a.Currency))+"->CNY 汇率，已从工作表跳过")
			continue
		}
		classValues[cls] += value
	}

	for _, it := range in.Items {
		if !it.IncludeInAssets || it.ItemType == "renewal" {
			continue
		}
		cls := normalizeClass(it.AssetClass)
		if cls == "" {
			cls = defaultItemAssetClass(it.ItemType)
		}
		amount := it.Balance
		if amount == 0 {
			amount = it.Amount
		}
		value, ok := wsAssetAmountToCNY(amount, it.Currency, in.AssetFx)
		if !ok {
			warnings = addWSWarning(warnings, "独立资产条目「"+it.Name+"」缺少 "+strings.ToUpper(strings.TrimSpace(it.Currency))+"->CNY 汇率，已从工作表跳过")
			continue
		}
		classValues[cls] += value
	}

	for _, h := range in.IAHoldings {
		cls := normalizeClass(h.AssetClass)
		if cls == "" {
			cls = defaultIAAssetClass(h.AssetType)
		}
		rate, ok := wsIARateToCNY(in.IAFx, h.Currency)
		if !ok {
			warnings = addWSWarning(warnings, "投资持仓缺少 "+strings.ToUpper(strings.TrimSpace(h.Currency))+"->CNY 汇率，已从工作表跳过")
			continue
		}
		classValues[cls] += h.Value * rate
	}

	for _, c := range in.IACash {
		rate, ok := wsIARateToCNY(in.IAFx, c.Currency)
		if !ok {
			warnings = addWSWarning(warnings, "投资账户现金缺少 "+strings.ToUpper(strings.TrimSpace(c.Currency))+"->CNY 汇率，已从工作表跳过")
			continue
		}
		classValues["cash"] += c.Balance * rate
	}

	total := 0.0
	for _, v := range classValues {
		total += v
	}
	total = round4(total)

	targetMap := make(map[string]Target, len(in.Targets))
	targetSum := 0.0
	for _, t := range in.Targets {
		cls := normalizeClass(t.AssetClass)
		targetMap[cls] = t
		targetSum += t.TargetPercent
	}
	if len(in.Targets) == 0 {
		warnings = addWSWarning(warnings, "配置模型尚未设置目标权重")
	} else if math.Abs(targetSum-100) > 0.01 {
		warnings = addWSWarning(warnings, "配置模型目标权重合计不为 100%")
	}

	classSet := map[string]bool{}
	for cls := range classValues {
		classSet[cls] = true
	}
	for cls := range targetMap {
		classSet[cls] = true
	}
	rows := make([]WorksheetRow, 0, len(classSet))
	for cls := range classSet {
		current := classValues[cls]
		currentPct := 0.0
		if total > 1e-9 {
			currentPct = current / total * 100
		}
		target := targetMap[cls]
		targetPct := target.TargetPercent
		tolerance := target.TolerancePercent
		if tolerance <= 0 {
			tolerance = in.Profile.DriftThresholdPercent
		}
		deviation := currentPct - targetPct
		breach := total > 1e-9 && math.Abs(deviation) > tolerance+1e-9
		targetValue := total * targetPct / 100
		diff := targetValue - current
		action := "hold"
		if breach {
			if diff > 1e-9 {
				action = "buy"
			} else if diff < -1e-9 {
				action = "sell"
			}
		}
		trade := 0.0
		if action != "hold" {
			trade = math.Abs(diff)
		}
		rows = append(rows, WorksheetRow{
			AssetClass: cls, CurrentValueCNY: round4(current), CurrentPercent: round4(currentPct),
			TargetPercent: round4(targetPct), DeviationPercent: round4(deviation),
			TolerancePercent: round4(tolerance), Breach: breach,
			DifferenceValueCNY: round4(diff), Action: action, TradeAmountCNY: round4(trade),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].TargetPercent != rows[j].TargetPercent {
			return rows[i].TargetPercent > rows[j].TargetPercent
		}
		return rows[i].AssetClass < rows[j].AssetClass
	})

	breachCount := 0
	tradeTotal := 0.0
	for _, r := range rows {
		if r.Breach {
			breachCount++
		}
		tradeTotal += r.TradeAmountCNY
	}
	makeMetric := func(value float64, method string) dataquality.MetricResult {
		if len(warnings) > 0 {
			return dataquality.Partial(value, asOfStr, method, warnings...)
		}
		return dataquality.Available(value, asOfStr, method)
	}
	metrics := map[string]dataquality.MetricResult{
		"total_value":  makeMetric(total, "sum_asset_and_ia_holdings_by_asset_class_cny"),
		"breach_count": makeMetric(float64(breachCount), "count_classes_with_abs_deviation_gt_tolerance"),
		"trade_total":  makeMetric(round4(tradeTotal), "sum_abs_difference_value_for_breached_classes_cny"),
	}
	ordered := []dataquality.MetricResult{metrics["total_value"], metrics["breach_count"], metrics["trade_total"]}
	return &WorksheetResp{
		ProfileID: in.Profile.ID, ProfileName: in.Profile.Name, AsOf: asOfStr,
		Currency: "CNY", DriftThresholdPercent: round4(in.Profile.DriftThresholdPercent),
		TotalValueCNY: total, Rows: rows, Metrics: metrics,
		DataQuality: dataquality.Aggregate(ordered...), Warnings: warnings,
		Method: "asset_and_ia_holdings_by_asset_class_vs_target_weights",
	}, nil
}

func (s *Service) loadWorksheet(ctx context.Context, p *Profile, asOf time.Time) (*WorksheetResp, error) {
	accounts, err := s.repo.ListWorksheetAccounts(ctx, p.SubjectID)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListWorksheetItems(ctx, p.SubjectID)
	if err != nil {
		return nil, err
	}
	assetFx, err := s.repo.WorksheetAssetFx(ctx)
	if err != nil {
		return nil, err
	}
	iaExists, err := s.repo.WorksheetIAExists(ctx, p.SubjectID)
	if err != nil {
		return nil, err
	}
	iaHoldings, err := s.repo.WorksheetIAHoldings(ctx, p.SubjectID)
	if err != nil {
		return nil, err
	}
	iaCash, err := s.repo.WorksheetIACash(ctx, p.SubjectID)
	if err != nil {
		return nil, err
	}
	iaFx, err := s.repo.WorksheetIAFx(ctx)
	if err != nil {
		return nil, err
	}
	targets, err := s.repo.ListTargets(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	return ComputeWorksheet(worksheetInput{
		Profile: p, Targets: targets, AsOf: asOf, Accounts: accounts, Items: items,
		AssetFx: assetFx, IAExists: iaExists, IAHoldings: iaHoldings, IACash: iaCash, IAFx: iaFx,
	})
}

func (s *Service) Worksheet(ctx context.Context, profileID int64, scope AccessScope, asOfStr string) (*WorksheetResp, error) {
	p, err := s.loadAccessibleProfile(ctx, profileID, scope)
	if err != nil {
		return nil, err
	}
	asOf, err := parseAsOfDate(asOfStr)
	if err != nil {
		return nil, err
	}
	return s.loadWorksheet(ctx, p, asOf)
}

func BuildWorksheetCSV(ws *WorksheetResp) ([]byte, error) {
	if ws == nil {
		return nil, newErr(ErrInvalidParams, "工作表结果不能为空")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	header := []string{
		"asset_class", "current_value_cny", "current_percent", "target_percent",
		"deviation_percent", "tolerance_percent", "breach", "difference_value_cny",
		"action", "trade_amount_cny",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, r := range ws.Rows {
		row := []string{
			r.AssetClass,
			strconv.FormatFloat(r.CurrentValueCNY, 'f', 4, 64),
			strconv.FormatFloat(r.CurrentPercent, 'f', 4, 64),
			strconv.FormatFloat(r.TargetPercent, 'f', 4, 64),
			strconv.FormatFloat(r.DeviationPercent, 'f', 4, 64),
			strconv.FormatFloat(r.TolerancePercent, 'f', 4, 64),
			strconv.FormatBool(r.Breach),
			strconv.FormatFloat(r.DifferenceValueCNY, 'f', 4, 64),
			r.Action,
			strconv.FormatFloat(r.TradeAmountCNY, 'f', 4, 64),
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

func (s *Service) ExportWorksheetCSV(ctx context.Context, profileID int64, scope AccessScope, asOfStr string) ([]byte, error) {
	ws, err := s.Worksheet(ctx, profileID, scope, asOfStr)
	if err != nil {
		return nil, err
	}
	return BuildWorksheetCSV(ws)
}

func (s *Service) CreateDraft(ctx context.Context, profileID int64, req *CreateDraftReq, actor string, scope AccessScope) (*Draft, error) {
	if req == nil {
		return nil, newErr(ErrInvalidParams, "请求不能为空")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, newErr(ErrInvalidParams, "草案名称不能为空")
	}
	if len([]rune(name)) > 120 {
		return nil, newErr(ErrInvalidParams, "草案名称不能超过 120 个字符")
	}
	p, err := s.loadAccessibleProfile(ctx, profileID, scope)
	if err != nil {
		return nil, err
	}
	asOf, err := parseAsOfDate(req.AsOf)
	if err != nil {
		return nil, err
	}
	ws, err := s.loadWorksheet(ctx, p, asOf)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(ws)
	if err != nil {
		return nil, err
	}
	return s.repo.CreateDraft(ctx, &Draft{
		ProfileID: p.ID, OwnerUserID: scope.UserID, Name: name, AsOf: ws.AsOf, CreatedBy: actor,
	}, payload)
}

func (s *Service) ListDrafts(ctx context.Context, profileID int64, scope AccessScope) (*DraftListResp, error) {
	if _, err := s.loadAccessibleProfile(ctx, profileID, scope); err != nil {
		return nil, err
	}
	items, err := s.repo.ListDrafts(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return &DraftListResp{Items: items}, nil
}

func (s *Service) GetDraft(ctx context.Context, draftID int64, scope AccessScope) (*Draft, error) {
	d, err := s.repo.GetDraft(ctx, draftID)
	if err == sql.ErrNoRows {
		return nil, newErr(ErrDraftNotFound, "再平衡草案不存在")
	}
	if err != nil {
		return nil, err
	}
	if _, err := s.loadAccessibleProfile(ctx, d.ProfileID, scope); err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Service) DeleteDraft(ctx context.Context, draftID int64, scope AccessScope) error {
	d, err := s.repo.GetDraft(ctx, draftID)
	if err == sql.ErrNoRows {
		return newErr(ErrDraftNotFound, "再平衡草案不存在")
	}
	if err != nil {
		return err
	}
	if _, err := s.loadAccessibleProfile(ctx, d.ProfileID, scope); err != nil {
		return err
	}
	if err := s.repo.DeleteDraft(ctx, draftID); err != nil {
		if err == sql.ErrNoRows {
			return newErr(ErrDraftNotFound, "再平衡草案不存在")
		}
		return err
	}
	return nil
}
