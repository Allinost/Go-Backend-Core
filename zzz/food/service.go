package food

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// Service 美食管理业务逻辑。
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// ---------- 店铺 ----------

func (s *Service) ListMerchants(ctx context.Context, req *ListMerchantsReq) ([]Merchant, bool, int, error) {
	return s.repo.ListMerchants(ctx, req)
}

func (s *Service) GetMerchant(ctx context.Context, id int64) (*Merchant, error) {
	m, err := s.repo.GetMerchant(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrMerchantNotFound)
	}
	return m, err
}

func (s *Service) CreateMerchant(ctx context.Context, req *CreateMerchantReq, actor string) (*Merchant, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodError(ErrMerchantRequired)
	}
	rating := 0.0
	if req.Rating != nil {
		rating = *req.Rating
	}
	if rating < 0 || rating > 5 {
		return nil, newFoodError(ErrInvalidRating)
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	m := &Merchant{
		Name: req.Name, Category: req.Category, Rating: rating, Note: req.Note,
		AddressDefault: req.AddressDefault, Status: status, CreatedBy: actor, UpdatedBy: actor,
	}
	return s.repo.CreateMerchant(ctx, m, req.Pros, req.Cons)
}

func (s *Service) UpdateMerchant(ctx context.Context, id int64, req *UpdateMerchantReq, actor string) (*Merchant, error) {
	m, err := s.GetMerchant(ctx, id)
	if err != nil {
		return nil, err
	}
	replaceTags := false
	var pros, cons []string
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newFoodError(ErrMerchantRequired)
		}
		m.Name = *req.Name
	}
	if req.Category != nil {
		m.Category = *req.Category
	}
	if req.Rating != nil {
		if *req.Rating < 0 || *req.Rating > 5 {
			return nil, newFoodError(ErrInvalidRating)
		}
		m.Rating = *req.Rating
	}
	if req.Note != nil {
		m.Note = *req.Note
	}
	if req.AddressDefault != nil {
		m.AddressDefault = *req.AddressDefault
	}
	if req.Status != nil {
		m.Status = *req.Status
	}
	if req.Pros != nil {
		pros = *req.Pros
		replaceTags = true
	} else {
		pros = m.Pros
	}
	if req.Cons != nil {
		cons = *req.Cons
		replaceTags = true
	} else {
		cons = m.Cons
	}
	m.UpdatedBy = actor
	if err := s.repo.UpdateMerchant(ctx, m, pros, cons, replaceTags); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrMerchantNotFound)
		}
		return nil, err
	}
	return s.GetMerchant(ctx, id)
}

func (s *Service) DeleteMerchant(ctx context.Context, id int64) error {
	if err := s.repo.DeleteMerchant(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrMerchantNotFound)
		}
		return err
	}
	return nil
}

// ---------- 店铺优缺点/标签 ----------

func validateMerchantTag(tagType, tag string) (string, string, error) {
	tagType = strings.ToLower(strings.TrimSpace(tagType))
	if tagType == "" {
		tagType = "pro"
	}
	if tagType != "pro" && tagType != "con" {
		return "", "", newFoodErrorDetail(ErrParam, "tag_type 仅支持 pro/con")
	}
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", "", newFoodErrorDetail(ErrParam, "标签内容不能为空")
	}
	if utf8.RuneCountInString(tag) > 64 {
		return "", "", newFoodErrorDetail(ErrParam, "标签内容不能超过 64 个字符")
	}
	return tagType, tag, nil
}

func (s *Service) ListMerchantTags(ctx context.Context, req *ListMerchantTagsReq) ([]MerchantTag, error) {
	if req == nil || req.MerchantID <= 0 {
		return nil, newFoodErrorDetail(ErrParam, "merchant_id 必须为正整数")
	}
	tagType := strings.ToLower(strings.TrimSpace(req.TagType))
	if tagType != "" && tagType != "pro" && tagType != "con" {
		return nil, newFoodErrorDetail(ErrParam, "tag_type 仅支持 pro/con")
	}
	if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
		return nil, err
	}
	return s.repo.ListMerchantTags(ctx, req.MerchantID, tagType)
}

func (s *Service) GetMerchantTag(ctx context.Context, id int64) (*MerchantTag, error) {
	t, err := s.repo.GetMerchantTag(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrMerchantTagNotFound)
	}
	return t, err
}

func (s *Service) CreateMerchantTag(ctx context.Context, req *CreateMerchantTagReq) (*MerchantTag, error) {
	if req == nil || req.MerchantID <= 0 {
		return nil, newFoodErrorDetail(ErrParam, "merchant_id 必须为正整数")
	}
	tagType, tag, err := validateMerchantTag(req.TagType, req.Tag)
	if err != nil {
		return nil, err
	}
	if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
		return nil, err
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	return s.repo.CreateMerchantTag(ctx, &MerchantTag{
		MerchantID: req.MerchantID, TagType: tagType, Tag: tag, SortOrder: sortOrder,
	})
}

func (s *Service) UpdateMerchantTag(ctx context.Context, id int64, req *UpdateMerchantTagReq) (*MerchantTag, error) {
	if req == nil {
		return nil, newFoodErrorDetail(ErrParam, "请求不能为空")
	}
	t, err := s.GetMerchantTag(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.TagType != nil {
		t.TagType = *req.TagType
	}
	if req.Tag != nil {
		t.Tag = *req.Tag
	}
	if req.SortOrder != nil {
		t.SortOrder = *req.SortOrder
	}
	tagType, tag, err := validateMerchantTag(t.TagType, t.Tag)
	if err != nil {
		return nil, err
	}
	t.TagType, t.Tag = tagType, tag
	if err := s.repo.UpdateMerchantTag(ctx, t); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrMerchantTagNotFound)
		}
		return nil, err
	}
	return s.GetMerchantTag(ctx, id)
}

func (s *Service) DeleteMerchantTag(ctx context.Context, id int64) error {
	if err := s.repo.DeleteMerchantTag(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrMerchantTagNotFound)
		}
		return err
	}
	return nil
}

// ---------- 分店 ----------

func (s *Service) ListBranches(ctx context.Context, merchantID int64, includeDeleted bool) ([]Branch, error) {
	if _, err := s.GetMerchant(ctx, merchantID); err != nil {
		return nil, err
	}
	return s.repo.ListBranches(ctx, merchantID, includeDeleted)
}

func (s *Service) GetBranch(ctx context.Context, id int64) (*Branch, error) {
	b, err := s.repo.GetBranch(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrBranchNotFound)
	}
	return b, err
}

func (s *Service) CreateBranch(ctx context.Context, req *CreateBranchReq, actor string) (*Branch, error) {
	if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, newFoodErrorDetail(ErrParam, "分店名称不能为空")
	}
	if err := validatePoint(req.Lat, req.Lng); err != nil {
		return nil, err
	}
	b := &Branch{
		MerchantID: req.MerchantID, Name: req.Name, Province: req.Province, City: req.City,
		District: req.District, Address: req.Address, Lat: req.Lat, Lng: req.Lng, Phone: req.Phone,
		BusinessHours: req.BusinessHours, Note: req.Note, SortOrder: req.SortOrder,
		CreatedBy: actor, UpdatedBy: actor,
	}
	return s.repo.CreateBranch(ctx, b)
}

func (s *Service) UpdateBranch(ctx context.Context, id int64, req *UpdateBranchReq, actor string) (*Branch, error) {
	b, err := s.GetBranch(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			return nil, newFoodErrorDetail(ErrParam, "分店名称不能为空")
		}
		b.Name = *req.Name
	}
	if req.Province != nil {
		b.Province = *req.Province
	}
	if req.City != nil {
		b.City = *req.City
	}
	if req.District != nil {
		b.District = *req.District
	}
	if req.Address != nil {
		b.Address = *req.Address
	}
	if req.Lat != nil {
		b.Lat = req.Lat
	}
	if req.Lng != nil {
		b.Lng = req.Lng
	}
	if err := validatePoint(b.Lat, b.Lng); err != nil {
		return nil, err
	}
	if req.Phone != nil {
		b.Phone = *req.Phone
	}
	if req.BusinessHours != nil {
		b.BusinessHours = *req.BusinessHours
	}
	if req.Note != nil {
		b.Note = *req.Note
	}
	if req.SortOrder != nil {
		b.SortOrder = *req.SortOrder
	}
	b.UpdatedBy = actor
	if err := s.repo.UpdateBranch(ctx, b); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrBranchNotFound)
		}
		return nil, err
	}
	return s.GetBranch(ctx, id)
}

func (s *Service) DeleteBranch(ctx context.Context, id int64) error {
	if err := s.repo.DeleteBranch(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrBranchNotFound)
		}
		return err
	}
	return nil
}

func validatePoint(lat, lng *float64) error {
	if lat != nil && (*lat < -90 || *lat > 90) {
		return newFoodErrorDetail(ErrParam, "纬度必须在 -90 到 90 之间")
	}
	if lng != nil && (*lng < -180 || *lng > 180) {
		return newFoodErrorDetail(ErrParam, "经度必须在 -180 到 180 之间")
	}
	return nil
}

// ---------- 优惠 ----------

func (s *Service) ListOffers(ctx context.Context, req *ListOffersReq) ([]Offer, bool, int, error) {
	if req.AvailableOn != "" || req.DayPart != "" || req.Weekday > 0 {
		all, err := s.repo.AllOffersForRecommendation(ctx, req)
		if err != nil {
			return nil, false, 0, err
		}
		filtered, err := filterOffers(all, req)
		if err != nil {
			return nil, false, 0, err
		}
		req.Normalize()
		total := len(filtered)
		start := req.Offset()
		if start > total {
			start = total
		}
		end := start + req.PageSize
		if end > total {
			end = total
		}
		return filtered[start:end], end < total, total, nil
	}
	return s.repo.ListOffers(ctx, req)
}

func filterOffers(items []Offer, req *ListOffersReq) ([]Offer, error) {
	date := time.Now()
	if req.AvailableOn != "" {
		d, err := parseDate(req.AvailableOn)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "available_on 格式应为 YYYY-MM-DD")
		}
		date = d
	}
	if req.DayPart != "" && !validDayParts[req.DayPart] {
		return nil, newFoodError(ErrInvalidDayPart)
	}
	result := make([]Offer, 0, len(items))
	for _, item := range items {
		if req.AvailableOn != "" {
			if !OfferAvailableOn(&item, date, req.DayPart) {
				continue
			}
		} else {
			// 列表筛选不按“今天”判断，只按周几/餐段规则过滤（同一条规则需同时满足）。
			if (req.Weekday > 0 || req.DayPart != "") && !offerMatchesRuleFilters(item, req.Weekday, req.DayPart) {
				continue
			}
		}
		item.Available = true
		item.NextDates = nextAvailableDates(&item, date, 7)
		result = append(result, item)
	}
	return result, nil
}

// offerMatchesRuleFilters 校验周几/餐段筛选：规则之间 OR，但同一条规则内需同时满足两个条件。
func offerMatchesRuleFilters(offer Offer, weekday int, dayPart string) bool {
	if len(offer.Rules) == 0 {
		return true
	}
	for _, rule := range offer.Rules {
		weekdayOK := weekday == 0 || len(rule.Weekday) == 0
		if !weekdayOK {
			for _, w := range rule.Weekday {
				if int(w) == weekday {
					weekdayOK = true
					break
				}
			}
		}
		if !weekdayOK {
			continue
		}
		dayPartOK := dayPart == "" || len(rule.DayPart) == 0
		if !dayPartOK {
			for _, part := range rule.DayPart {
				if part == dayPart {
					dayPartOK = true
					break
				}
			}
		}
		if dayPartOK {
			return true
		}
	}
	return false
}

func offerMatchesDayPart(offer Offer, dayPart string) bool {
	if dayPart == "" {
		return true
	}
	if len(offer.Rules) == 0 {
		return true
	}
	for _, rule := range offer.Rules {
		if len(rule.DayPart) == 0 {
			return true
		}
		for _, part := range rule.DayPart {
			if part == dayPart {
				return true
			}
		}
	}
	return false
}

func offerMatchesWeekday(offer Offer, weekday int) bool {
	if len(offer.Rules) == 0 {
		return true
	}
	for _, rule := range offer.Rules {
		if len(rule.Weekday) == 0 {
			return true
		}
		for _, w := range rule.Weekday {
			if int(w) == weekday {
				return true
			}
		}
	}
	return false
}

func (s *Service) GetOffer(ctx context.Context, id int64) (*Offer, error) {
	o, err := s.repo.GetOffer(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrOfferNotFound)
	}
	return o, err
}

func (s *Service) CreateOffer(ctx context.Context, req *CreateOfferReq, actor string) (*Offer, error) {
	if _, err := s.GetMerchant(ctx, req.MerchantID); err != nil {
		return nil, err
	}
	if req.BranchID != nil {
		b, err := s.GetBranch(ctx, *req.BranchID)
		if err != nil {
			return nil, err
		}
		if b.MerchantID != req.MerchantID {
			return nil, newFoodError(ErrBranchMismatch)
		}
	}
	channel := req.Channel
	if channel == "" {
		channel = ChannelGroupBuy
	}
	if !validChannels[channel] {
		return nil, newFoodError(ErrInvalidChannel)
	}
	if req.Price < 0 || req.OriginalPrice < 0 {
		return nil, newFoodError(ErrInvalidPrice)
	}
	validFrom, err := parseOptionalDate(req.ValidFrom)
	if err != nil {
		return nil, newFoodErrorDetail(ErrParam, "valid_from 格式应为 YYYY-MM-DD")
	}
	validTo, err := parseOptionalDate(req.ValidTo)
	if err != nil {
		return nil, newFoodErrorDetail(ErrParam, "valid_to 格式应为 YYYY-MM-DD")
	}
	rules, err := buildRules(req.Rules)
	if err != nil {
		return nil, err
	}
	status := req.Status
	if status == "" {
		status = "active"
	}
	o := &Offer{
		MerchantID: req.MerchantID, BranchID: req.BranchID, Title: req.Title, Channel: channel,
		Platform: req.Platform, Price: req.Price, OriginalPrice: req.OriginalPrice, PurchaseURL: req.PurchaseURL,
		ValidFrom: validFrom, ValidTo: validTo, Stock: req.Stock, Status: status, Note: req.Note,
		Rules: rules, CreatedBy: actor, UpdatedBy: actor,
	}
	return s.repo.CreateOffer(ctx, o)
}

func (s *Service) UpdateOffer(ctx context.Context, id int64, req *UpdateOfferReq, actor string) (*Offer, error) {
	o, err := s.GetOffer(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.BranchID != nil {
		b, err := s.GetBranch(ctx, *req.BranchID)
		if err != nil {
			return nil, err
		}
		if b.MerchantID != o.MerchantID {
			return nil, newFoodError(ErrBranchMismatch)
		}
		o.BranchID = req.BranchID
	}
	if req.Title != nil {
		o.Title = *req.Title
	}
	if req.Channel != nil {
		if !validChannels[*req.Channel] {
			return nil, newFoodError(ErrInvalidChannel)
		}
		o.Channel = *req.Channel
	}
	if req.Platform != nil {
		o.Platform = *req.Platform
	}
	if req.Price != nil {
		if *req.Price < 0 {
			return nil, newFoodError(ErrInvalidPrice)
		}
		o.Price = *req.Price
	}
	if req.OriginalPrice != nil {
		if *req.OriginalPrice < 0 {
			return nil, newFoodError(ErrInvalidPrice)
		}
		o.OriginalPrice = *req.OriginalPrice
	}
	if req.PurchaseURL != nil {
		o.PurchaseURL = *req.PurchaseURL
	}
	if req.ValidFrom != nil {
		d, err := parseOptionalDate(req.ValidFrom)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "valid_from 格式应为 YYYY-MM-DD")
		}
		o.ValidFrom = d
	}
	if req.ValidTo != nil {
		d, err := parseOptionalDate(req.ValidTo)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "valid_to 格式应为 YYYY-MM-DD")
		}
		o.ValidTo = d
	}
	if req.Stock != nil {
		o.Stock = req.Stock
	}
	if req.Status != nil {
		o.Status = *req.Status
	}
	if req.Note != nil {
		o.Note = *req.Note
	}
	replaceRules := false
	if req.Rules != nil {
		rules, err := buildRules(*req.Rules)
		if err != nil {
			return nil, err
		}
		o.Rules = rules
		replaceRules = true
	}
	o.UpdatedBy = actor
	if err := s.repo.UpdateOffer(ctx, o, replaceRules); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrOfferNotFound)
		}
		return nil, err
	}
	return s.GetOffer(ctx, id)
}

func (s *Service) DeleteOffer(ctx context.Context, id int64) error {
	if err := s.repo.DeleteOffer(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrOfferNotFound)
		}
		return err
	}
	return nil
}

// TodayRecommendations 今日推荐。
func (s *Service) TodayRecommendations(ctx context.Context, req *RecommendationReq) ([]Offer, error) {
	date := time.Now()
	if req.Date != "" {
		d, err := parseDate(req.Date)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "date 格式应为 YYYY-MM-DD")
		}
		date = d
	}
	if req.DayPart != "" && !validDayParts[req.DayPart] {
		return nil, newFoodError(ErrInvalidDayPart)
	}
	offers, err := s.repo.AllOffersForRecommendation(ctx, &ListOffersReq{
		Province: req.Province, City: req.City, District: req.District,
	})
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return RankRecommendations(offers, date, req.DayPart, limit), nil
}

// LowPriceCalendar 低价日历。
func (s *Service) LowPriceCalendar(ctx context.Context, req *LowPriceCalendarReq) ([]CalendarDay, error) {
	from := time.Now()
	to := from.AddDate(0, 0, 29)
	if req.From != "" {
		d, err := parseDate(req.From)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "from 格式应为 YYYY-MM-DD")
		}
		from = d
	}
	if req.To != "" {
		d, err := parseDate(req.To)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "to 格式应为 YYYY-MM-DD")
		}
		to = d
	}
	if to.Before(from) {
		return nil, newFoodErrorDetail(ErrParam, "to 不能早于 from")
	}
	if to.Sub(from).Hours()/24 > 180 {
		return nil, newFoodErrorDetail(ErrParam, "日历范围不能超过 180 天")
	}
	offers, err := s.repo.AllOffersForRecommendation(ctx, &ListOffersReq{
		Channel: req.Channel, Platform: req.Platform,
		Province: req.Province, City: req.City, District: req.District,
	})
	if err != nil {
		return nil, err
	}
	return BuildLowPriceCalendar(offers, from, to), nil
}

// ---------- 校验 ----------

func parseOptionalDate(value *string) (*time.Time, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil, nil
	}
	d, err := parseDate(*value)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func buildRules(reqs []OfferRuleReq) ([]OfferRule, error) {
	rules := make([]OfferRule, 0, len(reqs))
	for _, req := range reqs {
		scope := req.DayScope
		if scope == "" {
			scope = DayScopeAny
		}
		if !validDayScopes[scope] {
			return nil, newFoodError(ErrInvalidDayScope)
		}
		for _, part := range req.DayPart {
			if !validDayParts[part] {
				return nil, newFoodError(ErrInvalidDayPart)
			}
		}
		for _, weekday := range req.Weekday {
			if weekday < 1 || weekday > 7 {
				return nil, newFoodErrorDetail(ErrParam, "weekday 必须在 1-7")
			}
		}
		if err := validateClock(req.StartTime); err != nil {
			return nil, err
		}
		if err := validateClock(req.EndTime); err != nil {
			return nil, err
		}
		if req.ValidFrom != nil {
			if _, err := parseOptionalDate(req.ValidFrom); err != nil {
				return nil, newFoodErrorDetail(ErrParam, "rule.valid_from 格式应为 YYYY-MM-DD")
			}
		}
		if req.ValidTo != nil {
			if _, err := parseOptionalDate(req.ValidTo); err != nil {
				return nil, newFoodErrorDetail(ErrParam, "rule.valid_to 格式应为 YYYY-MM-DD")
			}
		}
		rules = append(rules, OfferRule{
			Weekday: req.Weekday, DayPart: req.DayPart, DayScope: scope,
			StartTime: req.StartTime, EndTime: req.EndTime, ValidFrom: req.ValidFrom, ValidTo: req.ValidTo, Note: req.Note,
		})
	}
	return rules, nil
}

func validateClock(value *string) error {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	s := strings.TrimSpace(*value)
	for _, layout := range []string{"15:04", "15:04:05"} {
		if _, err := time.Parse(layout, s); err == nil {
			return nil
		}
	}
	return newFoodError(ErrInvalidRuleTime)
}

// Ping 检查数据库。
func (s *Service) Ping(ctx context.Context) error { return s.repo.Ping(ctx) }
