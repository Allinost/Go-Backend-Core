// Package food 美食管理模块：团购外卖、储值、优缺点标签，以及后续私人厨房。
package food

import (
	"context"
	"fmt"

	"github.com/Allinost/go-backend-core/internal/config"
	"github.com/Allinost/go-backend-core/internal/database"
	"github.com/Allinost/go-backend-core/internal/middleware"
	"github.com/Allinost/go-backend-core/internal/modules"
	coreAuth "github.com/Allinost/go-backend-core/internal/modules/auth"
	"github.com/Allinost/go-backend-core/internal/pkg/logger"
	"github.com/Allinost/go-backend-core/internal/services/action"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

// Module 美食管理模块。
type Module struct {
	repo   *Repository
	svc    *Service
	h      *Handler
	authMW gin.HandlerFunc
	rbac   *svcAuth.RBACService
}

// NewModule 创建美食管理模块。
func NewModule() *Module { return &Module{} }

// Name 返回模块名称，路由前缀 /api/v1/zzz-food。
func (m *Module) Name() string { return "zzz-food" }

// AddStoredValueTxnByID 供其他模块（如资产管理）发起储值充值/消费。
func (m *Module) AddStoredValueTxnByID(ctx context.Context, cardID int64, txnType string, amount float64, note string) error {
	_, err := m.svc.AddStoredValueTxn(ctx, cardID, &CreateStoredValueTxnReq{TxnType: txnType, Amount: amount, Note: note})
	return err
}

// Init 初始化 PG 仓库、服务、权限与路由。
func (m *Module) Init(cfg *config.Config) error {
	pg := database.DB.Postgres["main"]
	if pg == nil || pg.SQLDB == nil {
		return fmt.Errorf("food: PostgreSQL 连接不可用")
	}
	m.repo = NewRepository(pg.SQLDB)
	m.svc = NewService(m.repo)
	m.h = NewHandler(m.svc)

	authMod := modules.Get("auth")
	if authMod == nil {
		return fmt.Errorf("food: auth 模块未注册")
	}
	am, ok := authMod.(*coreAuth.Module)
	if !ok {
		return fmt.Errorf("food: auth 模块类型异常")
	}
	m.authMW = am.AuthMiddleware()
	m.rbac = am.RBAC()
	if err := SeedPermissions(m.rbac); err != nil {
		return err
	}

	type actionProvider interface {
		Actions() *action.Registry
	}
	if provider, ok := modules.Get("integration").(actionProvider); ok {
		if registry := provider.Actions(); registry != nil {
			if err := RegisterActions(registry, m.svc); err != nil {
				logger.Error().Err(err).Msg("food: 注册集成动作失败")
			}
		}
	}
	logger.Info().Msg("food: 美食管理模块初始化完成")
	return nil
}

// Close 关闭模块资源。
func (m *Module) Close() error { return nil }

// RegisterRoutes 注册美食管理路由。
func (m *Module) RegisterRoutes(r *gin.RouterGroup) {
	r.Use(m.authMW)
	need := func(resource, action string) gin.HandlerFunc {
		return middleware.RequirePermission(m.rbac, resource, action)
	}

	// 店铺
	r.GET("/merchants", need("food.merchant", "read"), m.h.ListMerchants)
	r.POST("/merchants", need("food.merchant", "create"), m.h.CreateMerchant)
	r.GET("/merchants/:id", need("food.merchant", "read"), m.h.GetMerchant)
	r.PUT("/merchants/:id", need("food.merchant", "update"), m.h.UpdateMerchant)
	r.DELETE("/merchants/:id", need("food.merchant", "delete"), m.h.DeleteMerchant)

	// 店铺优缺点/标签
	r.GET("/merchant-tags", need("food.merchant", "read"), m.h.ListMerchantTags)
	r.POST("/merchant-tags", need("food.merchant", "create"), m.h.CreateMerchantTag)
	r.GET("/merchant-tags/:id", need("food.merchant", "read"), m.h.GetMerchantTag)
	r.PUT("/merchant-tags/:id", need("food.merchant", "update"), m.h.UpdateMerchantTag)
	r.DELETE("/merchant-tags/:id", need("food.merchant", "delete"), m.h.DeleteMerchantTag)

	// 分店
	r.GET("/branches", need("food.merchant", "read"), m.h.ListBranches)
	r.POST("/branches", need("food.merchant", "create"), m.h.CreateBranch)
	r.PUT("/branches/:id", need("food.merchant", "update"), m.h.UpdateBranch)
	r.DELETE("/branches/:id", need("food.merchant", "delete"), m.h.DeleteBranch)

	// 优惠：静态路由必须在 :id 之前
	r.GET("/offers/recommendations/today", need("food.offer", "read"), m.h.TodayRecommendations)
	r.GET("/offers/calendar/low-price", need("food.offer", "read"), m.h.LowPriceCalendar)
	r.GET("/offers", need("food.offer", "read"), m.h.ListOffers)
	r.POST("/offers", need("food.offer", "create"), m.h.CreateOffer)
	r.GET("/offers/:id", need("food.offer", "read"), m.h.GetOffer)
	r.PUT("/offers/:id", need("food.offer", "update"), m.h.UpdateOffer)
	r.DELETE("/offers/:id", need("food.offer", "delete"), m.h.DeleteOffer)

	// 美食历史（静态路径必须在 :id 之前）
	r.GET("/history/stats", need("food.history", "read"), m.h.FoodHistoryStats)
	r.POST("/history/import", need("food.history", "create"), m.h.ImportFoodHistory)
	r.GET("/history", need("food.history", "read"), m.h.ListFoodHistory)
	r.POST("/history", need("food.history", "create"), m.h.CreateFoodHistory)
	r.GET("/history/:id", need("food.history", "read"), m.h.GetFoodHistory)
	r.PUT("/history/:id", need("food.history", "update"), m.h.UpdateFoodHistory)
	r.DELETE("/history/:id", need("food.history", "delete"), m.h.DeleteFoodHistory)

	// 储值
	r.GET("/stored-values", need("food.stored_value", "read"), m.h.ListStoredValues)
	r.POST("/stored-values", need("food.stored_value", "create"), m.h.CreateStoredValue)
	r.GET("/stored-values/:id", need("food.stored_value", "read"), m.h.GetStoredValue)
	r.PUT("/stored-values/:id", need("food.stored_value", "update"), m.h.UpdateStoredValue)
	r.DELETE("/stored-values/:id", need("food.stored_value", "delete"), m.h.DeleteStoredValue)
	r.GET("/stored-values/:id/transactions", need("food.stored_value", "read"), m.h.ListStoredValueTxns)
	r.POST("/stored-values/:id/transactions", need("food.stored_value", "create"), m.h.CreateStoredValueTxn)

	// 菜谱分类 / 菜谱
	r.GET("/recipe-categories", need("food.recipe", "read"), m.h.ListRecipeCategories)
	r.POST("/recipe-categories", need("food.recipe", "create"), m.h.CreateRecipeCategory)
	r.PUT("/recipe-categories/:id", need("food.recipe", "update"), m.h.UpdateRecipeCategory)
	r.DELETE("/recipe-categories/:id", need("food.recipe", "delete"), m.h.DeleteRecipeCategory)

	r.GET("/recipes", need("food.recipe", "read"), m.h.ListRecipes)
	r.POST("/recipes", need("food.recipe", "create"), m.h.CreateRecipe)
	r.GET("/recipes/:id", need("food.recipe", "read"), m.h.GetRecipe)
	r.PUT("/recipes/:id", need("food.recipe", "update"), m.h.UpdateRecipe)
	r.DELETE("/recipes/:id", need("food.recipe", "delete"), m.h.DeleteRecipe)
	r.GET("/recipes/:id/graph", need("food.recipe", "read"), m.h.GetRecipeGraph)
	r.PUT("/recipes/:id/graph", need("food.recipe", "update"), m.h.SaveRecipeGraph)
	r.POST("/recipes/:id/copy", need("food.recipe", "create"), m.h.CopyRecipe)
	r.GET("/recipes/:id/scale", need("food.recipe", "read"), m.h.ScaleRecipe)
	r.POST("/recipes/:id/publish", need("food.recipe", "update"), m.h.PublishRecipe)
	r.GET("/recipes/:id/versions", need("food.recipe", "read"), m.h.ListRecipeVersions)
	r.GET("/recipes/:id/versions/:version_no", need("food.recipe", "read"), m.h.GetRecipeVersion)
	r.POST("/recipes/:id/versions/:version_no/restore", need("food.recipe", "update"), m.h.RestoreRecipeVersion)

	// 厨具
	r.GET("/utensil-categories", need("food.recipe", "read"), m.h.ListUtensilCategories)
	r.POST("/utensil-categories", need("food.recipe", "create"), m.h.CreateUtensilCategory)
	r.PUT("/utensil-categories/:id", need("food.recipe", "update"), m.h.UpdateUtensilCategory)
	r.DELETE("/utensil-categories/:id", need("food.recipe", "delete"), m.h.DeleteUtensilCategory)
	r.GET("/utensils", need("food.recipe", "read"), m.h.ListUtensils)
	r.POST("/utensils", need("food.recipe", "create"), m.h.CreateUtensil)
	r.PUT("/utensils/:id", need("food.recipe", "update"), m.h.UpdateUtensil)
	r.DELETE("/utensils/:id", need("food.recipe", "delete"), m.h.DeleteUtensil)
	r.GET("/utensils/:id/functions", need("food.recipe", "read"), m.h.ListUtensilFunctions)
	r.POST("/utensils/:id/functions", need("food.recipe", "create"), m.h.CreateUtensilFunction)
	r.PUT("/utensil-functions/:id", need("food.recipe", "update"), m.h.UpdateUtensilFunction)
	r.DELETE("/utensil-functions/:id", need("food.recipe", "delete"), m.h.DeleteUtensilFunction)

	// 食材/调料
	r.GET("/item-categories", need("food.recipe", "read"), m.h.ListItemCategories)
	r.POST("/item-categories", need("food.recipe", "create"), m.h.CreateItemCategory)
	r.PUT("/item-categories/:id", need("food.recipe", "update"), m.h.UpdateItemCategory)
	r.DELETE("/item-categories/:id", need("food.recipe", "delete"), m.h.DeleteItemCategory)
	r.GET("/items", need("food.recipe", "read"), m.h.ListItems)
	r.POST("/items", need("food.recipe", "create"), m.h.CreateItem)
	r.PUT("/items/:id", need("food.recipe", "update"), m.h.UpdateItem)
	r.DELETE("/items/:id", need("food.recipe", "delete"), m.h.DeleteItem)
	r.GET("/items/:id/prices", need("food.recipe", "read"), m.h.ListItemPrices)
	r.POST("/items/:id/prices", need("food.recipe", "create"), m.h.CreateItemPrice)
}

var _ interface {
	Name() string
	Init(*config.Config) error
	Close() error
	RegisterRoutes(*gin.RouterGroup)
} = (*Module)(nil)
