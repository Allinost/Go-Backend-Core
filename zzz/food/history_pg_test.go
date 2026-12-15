package food

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRepositoryFoodHistoryPostgres(t *testing.T) {
	ctx := context.Background()
	svc, _ := newPGFoodService(t)

	merchant, err := svc.CreateMerchant(ctx, &CreateMerchantReq{Name: "历史测试烤肉店"}, "tester")
	require.NoError(t, err)
	offer, err := svc.CreateOffer(ctx, &CreateOfferReq{
		MerchantID: merchant.ID, Title: "双人烤肉套餐", Channel: ChannelGroupBuy, Platform: "美团", Price: 88.5,
	}, "tester")
	require.NoError(t, err)
	recipe, err := svc.CreateRecipe(ctx, &CreateRecipeReq{Name: "番茄炒蛋", BaseServings: 2}, "tester")
	require.NoError(t, err)

	// 手动记录：外卖
	rating := 4.5
	amount := 32.0
	manual, err := svc.CreateFoodHistory(ctx, &CreateFoodHistoryReq{
		Kind: HistoryKindDelivery, Title: "黄焖鸡米饭", MerchantID: &merchant.ID,
		EatenAt: "2026-12-01", Amount: &amount, Rating: &rating, Review: "汤汁很香，米饭略硬",
		Tags: []string{"工作日", "工作日", " 外卖 "},
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, manual.ID)
	require.Equal(t, HistoryKindDelivery, manual.Kind)
	require.Equal(t, "2026-12-01", manual.EatenAt)
	require.Equal(t, "历史测试烤肉店", manual.MerchantName)
	require.Equal(t, []string{"工作日", "外卖"}, manual.Tags)

	// 从优惠导入：自动带入标题、店铺、金额
	offerRating := 5.0
	fromOffer, err := svc.CreateFoodHistory(ctx, &CreateFoodHistoryReq{
		OfferID: &offer.ID, EatenAt: "2026-12-02", Rating: &offerRating, Review: "肉量足",
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, HistoryKindGroupBuy, fromOffer.Kind)
	require.Equal(t, "双人烤肉套餐", fromOffer.Title)
	require.Equal(t, merchant.ID, *fromOffer.MerchantID)
	require.InDelta(t, 88.5, fromOffer.Amount, 1e-6)
	require.Equal(t, "双人烤肉套餐", fromOffer.OfferTitle)

	// 从菜谱导入：识别为自制菜
	recipeRating := 4.0
	fromRecipe, err := svc.CreateFoodHistory(ctx, &CreateFoodHistoryReq{
		RecipeID: &recipe.ID, EatenAt: "2026-12-03", Rating: &recipeRating, Review: "咸淡刚好",
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, HistoryKindHomemade, fromRecipe.Kind)
	require.Equal(t, "番茄炒蛋", fromRecipe.Title)
	require.Equal(t, recipe.ID, *fromRecipe.RecipeID)
	require.Equal(t, "番茄炒蛋", fromRecipe.RecipeName)

	// 批量导入
	imported, err := svc.ImportFoodHistory(ctx, &ImportFoodHistoryReq{Items: []CreateFoodHistoryReq{
		{Kind: HistoryKindHomemade, Title: "葱油拌面", EatenAt: "2026-12-04", Rating: &recipeRating},
		{Kind: HistoryKindGroupBuy, Title: "火锅双人餐", EatenAt: "2026-12-05"},
	}}, "tester")
	require.NoError(t, err)
	require.Equal(t, 2, imported.Count)
	require.Len(t, imported.Items, 2)

	// 列表筛选、搜索、评分和日期范围
	list, hasMore, total, err := svc.ListFoodHistory(ctx, &ListFoodHistoryReq{Page: 1, PageSize: 20, Kind: HistoryKindHomemade})
	require.NoError(t, err)
	require.False(t, hasMore)
	require.Equal(t, 2, total)
	require.Len(t, list, 2)

	search, _, searchTotal, err := svc.ListFoodHistory(ctx, &ListFoodHistoryReq{Page: 1, PageSize: 20, Keyword: "番茄"})
	require.NoError(t, err)
	require.Equal(t, 1, searchTotal)
	require.Equal(t, "番茄炒蛋", search[0].Title)

	minRating := 4.5
	highRated, _, highTotal, err := svc.ListFoodHistory(ctx, &ListFoodHistoryReq{Page: 1, PageSize: 20, MinRating: &minRating})
	require.NoError(t, err)
	require.Equal(t, 2, highTotal)
	require.Len(t, highRated, 2)

	ranged, _, rangedTotal, err := svc.ListFoodHistory(ctx, &ListFoodHistoryReq{
		Page: 1, PageSize: 20, From: "2026-12-02", To: "2026-12-04",
	})
	require.NoError(t, err)
	require.Equal(t, 3, rangedTotal)
	require.Len(t, ranged, 3)

	// 统计
	stats, err := svc.FoodHistoryStats(ctx, &ListFoodHistoryReq{})
	require.NoError(t, err)
	require.Equal(t, 5, stats.Total)
	require.InDelta(t, (4.5+5+4+4+0)/5.0, stats.AvgRating, 1e-6)
	require.InDelta(t, 32+88.5, stats.TotalAmount, 1e-6)
	require.Len(t, stats.ByKind, 3)

	// 更新评分与评价
	newRating := 3.5
	newReview := "第二次吃有点咸"
	updated, err := svc.UpdateFoodHistory(ctx, manual.ID, &UpdateFoodHistoryReq{
		Rating: &newRating, Review: &newReview, Tags: &[]string{"回顾"},
	}, "tester")
	require.NoError(t, err)
	require.InDelta(t, 3.5, updated.Rating, 1e-6)
	require.Equal(t, newReview, updated.Review)
	require.Equal(t, []string{"回顾"}, updated.Tags)

	// 非法参数
	badRating := 6.0
	_, err = svc.CreateFoodHistory(ctx, &CreateFoodHistoryReq{Kind: HistoryKindGroupBuy, Title: "非法评分", Rating: &badRating}, "tester")
	require.Error(t, err)
	_, err = svc.CreateFoodHistory(ctx, &CreateFoodHistoryReq{Kind: "unknown", Title: "非法类型"}, "tester")
	require.Error(t, err)
	_, err = svc.ImportFoodHistory(ctx, &ImportFoodHistoryReq{Items: []CreateFoodHistoryReq{
		{Kind: HistoryKindGroupBuy, Title: "合法"},
		{Kind: "unknown", Title: "非法"},
	}}, "tester")
	require.Error(t, err)
	_, _, totalAfterFailedImport, err := svc.ListFoodHistory(ctx, &ListFoodHistoryReq{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, 5, totalAfterFailedImport, "批量导入失败不应留下部分数据")

	// 删除后不可见，重复删除返回不存在
	require.NoError(t, svc.DeleteFoodHistory(ctx, manual.ID))
	_, err = svc.GetFoodHistory(ctx, manual.ID)
	require.Error(t, err)
	require.Error(t, svc.DeleteFoodHistory(ctx, manual.ID))
}
