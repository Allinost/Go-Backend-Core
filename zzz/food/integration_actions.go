package food

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/pkg/authz"
	"github.com/Allinost/go-backend-core/internal/services/action"
)

// RegisterActions 把美食查询能力注册为 MCP/集成动作。
func RegisterActions(registry *action.Registry, svc *Service) error {
	if registry == nil || svc == nil {
		return nil
	}
	definitions := []action.Definition{
		{
			Name:        "food.merchant.list",
			Description: "查询店铺/分店，支持关键词与省市区筛选",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListMerchantsReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListMerchants(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "food.offer.list",
			Description: "查询团购/外卖优惠，支持区域、渠道、价格、餐段筛选",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListOffersReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListOffers(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "food.offer.today",
			Description: "今日推荐（可指定餐段/区域）",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params RecommendationReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.TodayRecommendations(ctx, &params)
			},
		},
		{
			Name:        "food.calendar.low_price",
			Description: "低价日历：未来日期每天最低可用价",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params LowPriceCalendarReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.LowPriceCalendar(ctx, &params)
			},
		},
		{
			Name:        "food.stored_value.list",
			Description: "查询储值卡与余额",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListStoredValuesReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListStoredValues(ctx, &params)
			},
		},
		{
			Name:        "food.stored_value.txn",
			Description: "储值卡充值/消费/退款/退卡/调整，返回交易后余额",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					CardID int64 `json:"card_id"`
					CreateStoredValueTxnReq
				}
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				if params.CardID <= 0 {
					return nil, newFoodErrorDetail(ErrParam, "card_id 必须为正整数")
				}
				return svc.AddStoredValueTxn(ctx, params.CardID, &params.CreateStoredValueTxnReq)
			},
		},
		{
			Name:        "food.merchant_tag.list",
			Description: "查询店铺优缺点/标签，参数 {merchant_id, tag_type?: pro/con}",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListMerchantTagsReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ListMerchantTags(ctx, &params)
			},
		},
		{
			Name:        "food.merchant_tag.create",
			Description: "新建店铺标签，参数 {merchant_id, tag_type: pro/con, tag, sort_order?}",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateMerchantTagReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateMerchantTag(ctx, &params)
			},
		},
		{
			Name:        "food.merchant_tag.update",
			Description: "修改店铺标签，参数 {id, tag_type?, tag?, sort_order?}",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
					UpdateMerchantTagReq
				}
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				if params.ID <= 0 {
					return nil, newFoodErrorDetail(ErrParam, "id 必须为正整数")
				}
				return svc.UpdateMerchantTag(ctx, params.ID, &params.UpdateMerchantTagReq)
			},
		},
		{
			Name:        "food.merchant_tag.delete",
			Description: "删除店铺标签，参数 {id}",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params struct {
					ID int64 `json:"id"`
				}
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				if params.ID <= 0 {
					return nil, newFoodErrorDetail(ErrParam, "id 必须为正整数")
				}
				if err := svc.DeleteMerchantTag(ctx, params.ID); err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "id": params.ID}, nil
			},
		},
		{
			Name:        "food.recipe.list",
			Description: "查询菜谱/菜单，支持分类、关键词、模板筛选",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListRecipesReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListRecipes(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "food.history.list",
			Description: "查询吃过的美食历史（团购/外卖/自制菜），支持类型、评分、日期、关键词筛选",
			Scopes:      []string{authz.ScopeOwnerRead},
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ListFoodHistoryReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				items, hasMore, total, err := svc.ListFoodHistory(ctx, &params)
				if err != nil {
					return nil, err
				}
				return map[string]any{"items": items, "has_more": hasMore, "total": total}, nil
			},
		},
		{
			Name:        "food.history.create",
			Description: "记录一顿美食历史：团购/外卖/自制菜、评分、评价、花费，可关联 offer_id 或 recipe_id",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params CreateFoodHistoryReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.CreateFoodHistory(ctx, &params, req.Actor)
			},
		},
		{
			Name:        "food.history.import",
			Description: "批量导入美食历史，items 为历史记录数组",
			Scopes:      []string{authz.ScopeOwnerWrite},
			Mutating:    true,
			Handler: func(ctx context.Context, req action.Request) (any, error) {
				var params ImportFoodHistoryReq
				if err := decodeFoodParams(req, &params); err != nil {
					return nil, err
				}
				return svc.ImportFoodHistory(ctx, &params, req.Actor)
			},
		},
	}
	for _, def := range definitions {
		if err := registry.Register(def); err != nil {
			return fmt.Errorf("food: 注册动作 %s 失败: %w", def.Name, err)
		}
	}
	return nil
}

func decodeFoodParams(req action.Request, target any) error {
	if len(req.Params) == 0 {
		return nil
	}
	if err := json.Unmarshal(req.Params, target); err != nil {
		return newFoodErrorDetail(ErrParam, "参数解析失败: "+err.Error())
	}
	return nil
}
