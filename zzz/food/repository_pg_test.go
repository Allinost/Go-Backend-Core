package food

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Allinost/go-backend-core/internal/testutil"
)

func newPGFoodService(t *testing.T) (*Service, *Repository) {
	t.Helper()
	db := testutil.OpenPG(t)
	require.NoError(t, testutil.ApplyMigrations(t, db))
	repo := NewRepository(db)
	return NewService(repo), repo
}

// TestRepositoryFoodPostgres 覆盖美食模块在 PostgreSQL 上的主要路径：
// 店铺/优缺点、分店、优惠规则、推荐/低价日历、储值流水、菜谱图/发布/复制/份量换算/搜索。
func TestRepositoryFoodPostgres(t *testing.T) {
	ctx := context.Background()
	svc, repo := newPGFoodService(t)
	today := time.Now().Format("2006-01-02")

	rating := 4.6
	merchant, err := svc.CreateMerchant(ctx, &CreateMerchantReq{
		Name: "测试面馆", Category: "面食", Rating: &rating,
		AddressDefault: "上海市浦东新区世纪大道 1 号",
		Pros:           []string{"味道好", "出餐快"},
		Cons:           []string{"停车难"},
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, merchant.ID)

	got, err := svc.GetMerchant(ctx, merchant.ID)
	require.NoError(t, err)
	require.Len(t, got.Pros, 2)
	require.Len(t, got.Cons, 1)

	branch, err := svc.CreateBranch(ctx, &CreateBranchReq{
		MerchantID: merchant.ID, Name: "世纪大道店", Province: "上海市", City: "上海市",
		District: "浦东新区", Address: "世纪大道 1 号", Lat: floatPtr(31.23), Lng: floatPtr(121.47),
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, branch.ID)

	offer, err := svc.CreateOffer(ctx, &CreateOfferReq{
		MerchantID: merchant.ID, BranchID: &branch.ID, Title: "双人牛肉面套餐",
		Channel: "groupbuy", Platform: "美团", Price: 39.9, OriginalPrice: 58,
		ValidFrom: &today, ValidTo: &today,
		Rules: []OfferRuleReq{{
			Weekday: []int16{1, 2, 3, 4, 5, 6, 7}, DayPart: []string{"lunch", "dinner"}, DayScope: "any",
		}},
	}, "tester")
	require.NoError(t, err)
	require.NotZero(t, offer.ID)

	offers, _, totalOffers, err := svc.ListOffers(ctx, &ListOffersReq{Page: 1, PageSize: 20, Keyword: "牛肉面"})
	require.NoError(t, err)
	require.Equal(t, 1, totalOffers)
	require.Len(t, offers, 1)
	require.InDelta(t, 39.9, offers[0].Price, 1e-6)
	require.NotNil(t, offers[0].Lat)
	require.NotNil(t, offers[0].Lng)

	recs, err := svc.TodayRecommendations(ctx, &RecommendationReq{Date: today, Limit: 10})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(recs), 1)

	calendar, err := svc.LowPriceCalendar(ctx, &LowPriceCalendarReq{From: today, To: today})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(calendar), 1)

	// 储值：开卡 100 + 充值 50 - 消费 30 = 120
	card, err := svc.CreateStoredValue(ctx, &CreateStoredValueReq{
		MerchantID: merchant.ID, BranchID: &branch.ID, CardName: "面馆储值卡",
		Balance: floatPtr(100), Principal: floatPtr(100), Bonus: floatPtr(0), Currency: "CNY",
	}, "tester")
	require.NoError(t, err)
	var linkedAssetItemID int64
	err = repo.queryRow(ctx, `INSERT INTO zzz_asset_item (name, item_type, balance, food_card_id) VALUES ('关联资产储值', 'stored_value', 100, ?) RETURNING id`, card.ID).Scan(&linkedAssetItemID)
	require.NoError(t, err)
	_, err = svc.AddStoredValueTxn(ctx, card.ID, &CreateStoredValueTxnReq{TxnType: StoredTxnRecharge, Amount: 50, Note: "充值"})
	require.NoError(t, err)
	txn, err := svc.AddStoredValueTxn(ctx, card.ID, &CreateStoredValueTxnReq{TxnType: StoredTxnConsume, Amount: 30, Note: "吃面"})
	require.NoError(t, err)
	require.InDelta(t, 120, txn.BalanceAfter, 1e-6)
	var syncedBalance float64
	err = repo.queryRow(ctx, `SELECT balance FROM zzz_asset_item WHERE id = ?`, linkedAssetItemID).Scan(&syncedBalance)
	require.NoError(t, err)
	require.InDelta(t, 120, syncedBalance, 1e-6)

	// 食材
	item, err := svc.CreateItem(ctx, &CreateItemReq{Kind: "ingredient", Name: "鸡蛋", Unit: "个", DefaultPrice: 1})
	require.NoError(t, err)
	require.NotZero(t, item.ID)

	// 菜谱 + 图
	recipe, err := svc.CreateRecipe(ctx, &CreateRecipeReq{
		Name: "番茄炒蛋", Description: "家常菜", BaseServings: 2,
	}, "tester")
	require.NoError(t, err)

	graph, err := svc.SaveRecipeGraph(ctx, recipe.ID, &SaveRecipeGraphReq{
		Nodes: []RecipeNodeReq{
			{NodeKey: "start", NodeType: NodeStart, Name: "开始"},
			{NodeKey: "step1", NodeType: NodeStep, Name: "炒蛋", Config: map[string]any{"duration_seconds": 600}},
			{NodeKey: "item1", NodeType: NodeItem, RefID: &item.ID, Name: "鸡蛋"},
			{NodeKey: "end", NodeType: NodeEnd, Name: "完成"},
		},
		Edges: []RecipeEdgeReq{
			{FromNodeKey: "start", ToNodeKey: "step1", EdgeType: EdgeFlow},
			{FromNodeKey: "step1", ToNodeKey: "end", EdgeType: EdgeFlow},
			{FromNodeKey: "item1", ToNodeKey: "step1", EdgeType: EdgeInput},
		},
		Items: []RecipeItemReq{
			{NodeKey: "item1", ItemID: item.ID, Quantity: 3, Unit: "个", Price: 1},
		},
	}, "tester")
	require.NoError(t, err)
	require.Equal(t, 600, graph.TotalDurationSecs)
	require.InDelta(t, 3, graph.Recipe.TotalCost, 1e-6)

	// 关键词搜索覆盖节点/食材名
	found, _, totalFound, err := svc.ListRecipes(ctx, &ListRecipesReq{Page: 1, PageSize: 20, Keyword: "鸡蛋"})
	require.NoError(t, err)
	require.Equal(t, 1, totalFound)
	require.Len(t, found, 1)

	// 发布 / 份量换算 / 复制
	version, err := svc.PublishRecipe(ctx, recipe.ID, "首次发布", "tester")
	require.NoError(t, err)
	require.NotZero(t, version.VersionNo)

	scaled, err := svc.ScaleRecipe(ctx, recipe.ID, 4)
	require.NoError(t, err)
	require.Equal(t, 4, scaled.TargetServings)
	require.Len(t, scaled.Items, 1)
	require.InDelta(t, 6, scaled.Items[0].Quantity, 1e-6)

	copied, err := svc.CopyRecipe(ctx, recipe.ID, "tester")
	require.NoError(t, err)
	require.NotEqual(t, recipe.ID, copied.ID)
	require.Contains(t, copied.Name, "副本")

	// 厨具分类 / 厨具 / 功能
	utensilCategory, err := svc.CreateUtensilCategory(ctx, &CategoryReq{Name: "锅具"})
	require.NoError(t, err)
	utensil, err := svc.CreateUtensil(ctx, &CreateUtensilReq{CategoryID: &utensilCategory.ID, Name: "炒锅", Unit: "个"})
	require.NoError(t, err)
	fn, err := svc.CreateUtensilFunction(ctx, utensil.ID, &CreateUtensilFunctionReq{
		Name: "炒", DurationMode: "range", DurationMinSeconds: 300, DurationMaxSeconds: 600,
	})
	require.NoError(t, err)
	require.NotZero(t, fn.ID)
	utensilFunctions, err := svc.ListUtensilFunctions(ctx, utensil.ID)
	require.NoError(t, err)
	require.Len(t, utensilFunctions, 1)

	// 食材分类 / 价格快照
	itemCategory, err := svc.CreateItemCategory(ctx, &CategoryReq{Name: "蔬菜"}, "ingredient")
	require.NoError(t, err)
	item2, err := svc.CreateItem(ctx, &CreateItemReq{
		CategoryID: &itemCategory.ID, Kind: "ingredient", Name: "番茄", Unit: "个", DefaultPrice: 2,
	})
	require.NoError(t, err)
	price, err := svc.CreateItemPrice(ctx, item2.ID, &CreateItemPriceReq{Price: 2.5, Source: "manual"})
	require.NoError(t, err)
	require.NotZero(t, price.ID)
	prices, err := svc.ListItemPrices(ctx, item2.ID, 10)
	require.NoError(t, err)
	require.Len(t, prices, 1)

	// 菜谱更新 / 版本恢复
	newRecipeName := "番茄炒蛋（改）"
	updatedRecipe, err := svc.UpdateRecipe(ctx, recipe.ID, &UpdateRecipeReq{Name: &newRecipeName}, "tester")
	require.NoError(t, err)
	require.Equal(t, newRecipeName, updatedRecipe.Name)
	restored, err := svc.RestoreRecipeVersion(ctx, recipe.ID, version.VersionNo, "tester")
	require.NoError(t, err)
	require.Equal(t, "番茄炒蛋", restored.Recipe.Name)
	require.Equal(t, 600, restored.TotalDurationSecs)
}

func floatPtr(v float64) *float64 { return &v }
