package food

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ---------- 美食历史 ----------

func (s *Service) ListFoodHistory(ctx context.Context, req *ListFoodHistoryReq) ([]FoodHistory, bool, int, error) {
	if err := validateHistoryListReq(req); err != nil {
		return nil, false, 0, err
	}
	return s.repo.ListFoodHistory(ctx, req)
}

func (s *Service) FoodHistoryStats(ctx context.Context, req *ListFoodHistoryReq) (*FoodHistoryStats, error) {
	if err := validateHistoryListReq(req); err != nil {
		return nil, err
	}
	return s.repo.FoodHistoryStats(ctx, req)
}

func (s *Service) GetFoodHistory(ctx context.Context, id int64) (*FoodHistory, error) {
	item, err := s.repo.GetFoodHistory(ctx, id)
	if isNotFound(err) {
		return nil, newFoodError(ErrHistoryNotFound)
	}
	return item, err
}

func (s *Service) CreateFoodHistory(ctx context.Context, req *CreateFoodHistoryReq, actor string) (*FoodHistory, error) {
	item, err := s.prepareHistory(ctx, req)
	if err != nil {
		return nil, err
	}
	item.CreatedBy = actor
	item.UpdatedBy = actor
	return s.repo.CreateFoodHistory(ctx, item)
}

func (s *Service) ImportFoodHistory(ctx context.Context, req *ImportFoodHistoryReq, actor string) (*ImportFoodHistoryResp, error) {
	if req == nil || len(req.Items) == 0 {
		return nil, newFoodErrorDetail(ErrParam, "items 不能为空")
	}
	if len(req.Items) > 200 {
		return nil, newFoodErrorDetail(ErrParam, "单次最多导入 200 条美食历史")
	}
	prepared := make([]FoodHistory, 0, len(req.Items))
	for i := range req.Items {
		item, err := s.prepareHistory(ctx, &req.Items[i])
		if err != nil {
			if fe, ok := err.(*FoodError); ok {
				detail := strings.TrimSpace(fe.Detail)
				if detail != "" {
					return nil, newFoodErrorDetail(fe.Code, fmt.Sprintf("第 %d 条: %s", i+1, detail))
				}
				return nil, newFoodErrorDetail(fe.Code, fmt.Sprintf("第 %d 条: %s", i+1, fe.Message()))
			}
			return nil, err
		}
		item.CreatedBy = actor
		item.UpdatedBy = actor
		prepared = append(prepared, *item)
	}
	items, err := s.repo.CreateFoodHistories(ctx, prepared)
	if err != nil {
		return nil, err
	}
	return &ImportFoodHistoryResp{Items: items, Count: len(items)}, nil
}

func (s *Service) UpdateFoodHistory(ctx context.Context, id int64, req *UpdateFoodHistoryReq, actor string) (*FoodHistory, error) {
	item, err := s.GetFoodHistory(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Kind != nil {
		kind, err := normalizeHistoryKind(*req.Kind, "")
		if err != nil {
			return nil, err
		}
		item.Kind = kind
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			return nil, newFoodErrorDetail(ErrParam, "标题不能为空")
		}
		item.Title = title
	}
	if req.MerchantID != nil {
		item.MerchantID = normalizeOptionalID(*req.MerchantID)
	}
	if req.BranchID != nil {
		item.BranchID = normalizeOptionalID(*req.BranchID)
	}
	if req.OfferID != nil {
		item.OfferID = normalizeOptionalID(*req.OfferID)
	}
	if req.RecipeID != nil {
		item.RecipeID = normalizeOptionalID(*req.RecipeID)
	}
	if req.EatenAt != nil {
		value := strings.TrimSpace(*req.EatenAt)
		if value == "" {
			return nil, newFoodErrorDetail(ErrParam, "eaten_at 格式应为 YYYY-MM-DD")
		}
		d, err := parseDate(value)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "eaten_at 格式应为 YYYY-MM-DD")
		}
		item.EatenAt = formatDate(d)
	}
	if req.Amount != nil {
		if *req.Amount < 0 {
			return nil, newFoodError(ErrInvalidPrice)
		}
		item.Amount = *req.Amount
	}
	if req.Rating != nil {
		if *req.Rating < 0 || *req.Rating > 5 {
			return nil, newFoodError(ErrInvalidRating)
		}
		item.Rating = *req.Rating
	}
	if req.Review != nil {
		item.Review = strings.TrimSpace(*req.Review)
	}
	if req.Tags != nil {
		item.Tags = normalizeHistoryTags(*req.Tags)
	}
	if item.OfferID != nil && item.RecipeID != nil {
		return nil, newFoodErrorDetail(ErrParam, "优惠和菜谱不能同时关联")
	}
	if err := s.validateHistoryRefs(ctx, item, false); err != nil {
		return nil, err
	}
	item.UpdatedBy = actor
	if err := s.repo.UpdateFoodHistory(ctx, item); err != nil {
		if isNotFound(err) {
			return nil, newFoodError(ErrHistoryNotFound)
		}
		return nil, err
	}
	return s.GetFoodHistory(ctx, id)
}

func (s *Service) DeleteFoodHistory(ctx context.Context, id int64) error {
	if err := s.repo.DeleteFoodHistory(ctx, id); err != nil {
		if isNotFound(err) {
			return newFoodError(ErrHistoryNotFound)
		}
		return err
	}
	return nil
}

func (s *Service) prepareHistory(ctx context.Context, req *CreateFoodHistoryReq) (*FoodHistory, error) {
	if req == nil {
		return nil, newFoodErrorDetail(ErrParam, "请求不能为空")
	}
	offerID := normalizeOptionalIDValue(req.OfferID)
	recipeID := normalizeOptionalIDValue(req.RecipeID)
	if offerID != nil && recipeID != nil {
		return nil, newFoodErrorDetail(ErrParam, "优惠和菜谱不能同时关联")
	}

	item := &FoodHistory{
		Title:  strings.TrimSpace(req.Title),
		Review: strings.TrimSpace(req.Review),
		Tags:   normalizeHistoryTags(req.Tags),
	}

	// 先根据关联来源推断默认类型与可自动带入的信息。
	inferredKind := ""
	if offerID != nil {
		offer, err := s.repo.GetOffer(ctx, *offerID)
		if err != nil {
			if isNotFound(err) {
				return nil, newFoodError(ErrOfferNotFound)
			}
			return nil, err
		}
		item.OfferID = offerID
		item.OfferTitle = offer.Title
		if item.Title == "" {
			item.Title = offer.Title
		}
		item.MerchantID = normalizeOptionalID(offer.MerchantID)
		item.BranchID = offer.BranchID
		if req.Amount == nil {
			v := offer.Price
			item.Amount = v
		}
		inferredKind = historyKindFromChannel(offer.Channel)
	}
	if recipeID != nil {
		recipe, err := s.repo.GetRecipe(ctx, *recipeID)
		if err != nil {
			if isNotFound(err) {
				return nil, newFoodErrorDetail(ErrParam, "菜谱不存在")
			}
			return nil, err
		}
		item.RecipeID = recipeID
		item.RecipeName = recipe.Name
		if item.Title == "" {
			item.Title = recipe.Name
		}
		if req.Amount == nil {
			item.Amount = recipe.TotalCost
		}
		inferredKind = HistoryKindHomemade
	}

	kind, err := normalizeHistoryKind(req.Kind, inferredKind)
	if err != nil {
		return nil, err
	}
	item.Kind = kind
	if item.Title == "" {
		return nil, newFoodErrorDetail(ErrParam, "标题不能为空，可填写标题或选择关联优惠/菜谱")
	}

	eatenAt := strings.TrimSpace(req.EatenAt)
	if eatenAt == "" {
		item.EatenAt = time.Now().Format(dateLayout)
	} else {
		d, err := parseDate(eatenAt)
		if err != nil {
			return nil, newFoodErrorDetail(ErrParam, "eaten_at 格式应为 YYYY-MM-DD")
		}
		item.EatenAt = formatDate(d)
	}

	if req.Amount != nil {
		if *req.Amount < 0 {
			return nil, newFoodError(ErrInvalidPrice)
		}
		item.Amount = *req.Amount
	}
	if req.Rating != nil {
		if *req.Rating < 0 || *req.Rating > 5 {
			return nil, newFoodError(ErrInvalidRating)
		}
		item.Rating = *req.Rating
	}

	if item.MerchantID == nil && req.MerchantID != nil {
		item.MerchantID = normalizeOptionalIDValue(req.MerchantID)
	}
	if item.BranchID == nil && req.BranchID != nil {
		item.BranchID = normalizeOptionalIDValue(req.BranchID)
	}
	if err := s.validateHistoryRefs(ctx, item, true); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) validateHistoryRefs(ctx context.Context, item *FoodHistory, allowFill bool) error {
	if item.MerchantID != nil {
		if _, err := s.GetMerchant(ctx, *item.MerchantID); err != nil {
			return err
		}
	}
	if item.BranchID != nil {
		branch, err := s.GetBranch(ctx, *item.BranchID)
		if err != nil {
			return err
		}
		if item.MerchantID == nil {
			if allowFill {
				id := branch.MerchantID
				item.MerchantID = &id
			}
		} else if branch.MerchantID != *item.MerchantID {
			return newFoodError(ErrBranchMismatch)
		}
	}
	if item.OfferID != nil {
		offer, err := s.repo.GetOffer(ctx, *item.OfferID)
		if err != nil {
			if isNotFound(err) {
				return newFoodError(ErrOfferNotFound)
			}
			return err
		}
		if item.MerchantID == nil && offer.MerchantID > 0 {
			if allowFill {
				id := offer.MerchantID
				item.MerchantID = &id
			}
		}
		if item.BranchID == nil && offer.BranchID != nil && allowFill {
			item.BranchID = offer.BranchID
		}
	}
	if item.RecipeID != nil {
		if _, err := s.repo.GetRecipe(ctx, *item.RecipeID); err != nil {
			if isNotFound(err) {
				return newFoodErrorDetail(ErrParam, "菜谱不存在")
			}
			return err
		}
	}
	return nil
}

func validateHistoryListReq(req *ListFoodHistoryReq) error {
	if req.Kind != "" && !validHistoryKinds[req.Kind] {
		return newFoodErrorDetail(ErrParam, "类型非法（groupbuy/delivery/homemade/dinein）")
	}
	if req.MinRating != nil && (*req.MinRating < 0 || *req.MinRating > 5) {
		return newFoodError(ErrInvalidRating)
	}
	if req.MaxRating != nil && (*req.MaxRating < 0 || *req.MaxRating > 5) {
		return newFoodError(ErrInvalidRating)
	}
	if req.MinRating != nil && req.MaxRating != nil && *req.MinRating > *req.MaxRating {
		return newFoodErrorDetail(ErrParam, "min_rating 不能大于 max_rating")
	}
	var from, to time.Time
	var err error
	if strings.TrimSpace(req.From) != "" {
		from, err = parseDate(req.From)
		if err != nil {
			return newFoodErrorDetail(ErrParam, "from 格式应为 YYYY-MM-DD")
		}
	}
	if strings.TrimSpace(req.To) != "" {
		to, err = parseDate(req.To)
		if err != nil {
			return newFoodErrorDetail(ErrParam, "to 格式应为 YYYY-MM-DD")
		}
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return newFoodErrorDetail(ErrParam, "to 不能早于 from")
	}
	return nil
}

func normalizeHistoryKind(raw, fallback string) (string, error) {
	kind := strings.ToLower(strings.TrimSpace(raw))
	if kind == "" {
		kind = fallback
	}
	if kind == "" {
		kind = HistoryKindGroupBuy
	}
	if !validHistoryKinds[kind] {
		return "", newFoodErrorDetail(ErrParam, "类型非法（groupbuy/delivery/homemade/dinein）")
	}
	return kind, nil
}

func historyKindFromChannel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case HistoryKindDelivery:
		return HistoryKindDelivery
	case HistoryKindDineIn:
		return HistoryKindDineIn
	case HistoryKindHomemade:
		return HistoryKindHomemade
	default:
		return HistoryKindGroupBuy
	}
}

func normalizeOptionalIDValue(v *int64) *int64 {
	if v == nil || *v <= 0 {
		return nil
	}
	id := *v
	return &id
}

func normalizeOptionalID(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	id := v
	return &id
}

func normalizeHistoryTags(tags []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		result = append(result, tag)
		if len(result) >= 20 {
			break
		}
	}
	return result
}
