package food

import (
	"errors"
	"strconv"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// Handler 美食管理 HTTP 处理器。
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func actorName(c *gin.Context) string {
	if v, ok := c.Get("username"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func pathID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		response.ParamErr(c, param+" 必须是正整数")
		return 0, false
	}
	return id, true
}

func queryID(c *gin.Context, key string) int64 {
	id, _ := strconv.ParseInt(c.Query(key), 10, 64)
	return id
}

// ---------- 店铺 ----------

// @Summary 店铺列表
// @Tags food
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Param keyword query string false "名称/备注/地址"
// @Param province query string false "省"
// @Param city query string false "市"
// @Param district query string false "区"
// @Router /zzz-food/merchants [get]
func (h *Handler) ListMerchants(c *gin.Context) {
	var req ListMerchantsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListMerchants(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, PaginatedResp[Merchant]{Items: items, HasMore: hasMore, Total: total})
}

func (h *Handler) CreateMerchant(c *gin.Context) {
	var req CreateMerchantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateMerchant(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetMerchant(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetMerchant(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateMerchant(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateMerchantReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateMerchant(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteMerchant(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteMerchant(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 店铺优缺点/标签 ----------

// ListMerchantTags 查询店铺标签。
// @Summary 店铺标签列表
// @Tags food
// @Produce json
// @Param merchant_id query int true "店铺 ID"
// @Param tag_type query string false "pro/con"
// @Success 200 {object} response.Response{data=[]MerchantTag}
// @Router /zzz-food/merchant-tags [get]
func (h *Handler) ListMerchantTags(c *gin.Context) {
	var req ListMerchantTagsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	items, err := h.svc.ListMerchantTags(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateMerchantTag 新建店铺标签。
// @Summary 新建店铺标签
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateMerchantTagReq true "标签"
// @Success 200 {object} response.Response{data=MerchantTag}
// @Router /zzz-food/merchant-tags [post]
func (h *Handler) CreateMerchantTag(c *gin.Context) {
	var req CreateMerchantTagReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateMerchantTag(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetMerchantTag 查询店铺标签详情。
// @Summary 店铺标签详情
// @Tags food
// @Produce json
// @Param id path int true "标签 ID"
// @Success 200 {object} response.Response{data=MerchantTag}
// @Router /zzz-food/merchant-tags/{id} [get]
func (h *Handler) GetMerchantTag(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetMerchantTag(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateMerchantTag 修改店铺标签。
// @Summary 修改店铺标签
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "标签 ID"
// @Param body body UpdateMerchantTagReq true "标签更新"
// @Success 200 {object} response.Response{data=MerchantTag}
// @Router /zzz-food/merchant-tags/{id} [put]
func (h *Handler) UpdateMerchantTag(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateMerchantTagReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateMerchantTag(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteMerchantTag 删除店铺标签。
// @Summary 删除店铺标签
// @Tags food
// @Produce json
// @Param id path int true "标签 ID"
// @Success 200 {object} response.Response{data=object}
// @Router /zzz-food/merchant-tags/{id} [delete]
func (h *Handler) DeleteMerchantTag(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteMerchantTag(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 分店 ----------

func (h *Handler) ListBranches(c *gin.Context) {
	merchantID := queryID(c, "merchant_id")
	if merchantID <= 0 {
		response.ParamErr(c, "merchant_id 必须为正整数")
		return
	}
	items, err := h.svc.ListBranches(c.Request.Context(), merchantID, c.Query("include_deleted") == "true")
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateBranch(c *gin.Context) {
	var req CreateBranchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateBranch(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateBranch(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateBranchReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateBranch(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteBranch(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteBranch(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 优惠 ----------

func (h *Handler) ListOffers(c *gin.Context) {
	var req ListOffersReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListOffers(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, PaginatedResp[Offer]{Items: items, HasMore: hasMore, Total: total})
}

func (h *Handler) CreateOffer(c *gin.Context) {
	var req CreateOfferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateOffer(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetOffer(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetOffer(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateOffer(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateOfferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateOffer(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteOffer(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteOffer(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// TodayRecommendations 今日推荐。
func (h *Handler) TodayRecommendations(c *gin.Context) {
	var req RecommendationReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.TodayRecommendations(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// LowPriceCalendar 低价日历。
func (h *Handler) LowPriceCalendar(c *gin.Context) {
	var req LowPriceCalendarReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.LowPriceCalendar(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// ---------- 储值 ----------

func (h *Handler) ListStoredValues(c *gin.Context) {
	var req ListStoredValuesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListStoredValues(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateStoredValue(c *gin.Context) {
	var req CreateStoredValueReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateStoredValue(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetStoredValue(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetStoredValue(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateStoredValue(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateStoredValueReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateStoredValue(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteStoredValue(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteStoredValue(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) ListStoredValueTxns(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	items, err := h.svc.ListStoredValueTxns(c.Request.Context(), id, limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateStoredValueTxn(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateStoredValueTxnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.AddStoredValueTxn(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ---------- 菜谱 ----------

func (h *Handler) ListRecipeCategories(c *gin.Context) {
	items, err := h.svc.ListRecipeCategories(c.Request.Context(), c.Query("include_deleted") == "true")
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateRecipeCategory(c *gin.Context) {
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateRecipeCategory(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateRecipeCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateRecipeCategory(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteRecipeCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteRecipeCategory(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) ListRecipes(c *gin.Context) {
	var req ListRecipesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListRecipes(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, PaginatedResp[Recipe]{Items: items, HasMore: hasMore, Total: total})
}

func (h *Handler) CreateRecipe(c *gin.Context) {
	var req CreateRecipeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateRecipe(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetRecipe(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateRecipeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateRecipe(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteRecipe(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) GetRecipeGraph(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetRecipeGraph(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) SaveRecipeGraph(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req SaveRecipeGraphReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.SaveRecipeGraph(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) PublishRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req PublishRecipeReq
	_ = c.ShouldBindJSON(&req)
	item, err := h.svc.PublishRecipe(c.Request.Context(), id, req.Note, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ListRecipeVersions(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.svc.ListRecipeVersions(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) GetRecipeVersion(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	versionNo, err := strconv.Atoi(c.Param("version_no"))
	if err != nil || versionNo <= 0 {
		response.ParamErr(c, "version_no 必须是正整数")
		return
	}
	item, err := h.svc.GetRecipeVersion(c.Request.Context(), id, versionNo)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) RestoreRecipeVersion(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	versionNo, err := strconv.Atoi(c.Param("version_no"))
	if err != nil || versionNo <= 0 {
		response.ParamErr(c, "version_no 必须是正整数")
		return
	}
	item, err := h.svc.RestoreRecipeVersion(c.Request.Context(), id, versionNo, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) CopyRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.CopyRecipe(c.Request.Context(), id, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ScaleRecipe(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	target, _ := strconv.Atoi(c.DefaultQuery("target_servings", "0"))
	item, err := h.svc.ScaleRecipe(c.Request.Context(), id, target)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ---------- 厨具 ----------

func (h *Handler) ListUtensilCategories(c *gin.Context) {
	items, err := h.svc.ListUtensilCategories(c.Request.Context(), c.Query("include_deleted") == "true")
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateUtensilCategory(c *gin.Context) {
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateUtensilCategory(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateUtensilCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateUtensilCategory(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteUtensilCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteUtensilCategory(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListUtensils(c *gin.Context) {
	items, err := h.svc.ListUtensils(c.Request.Context(), queryID(c, "category_id"), c.Query("keyword"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateUtensil(c *gin.Context) {
	var req CreateUtensilReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateUtensil(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateUtensil(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateUtensilReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateUtensil(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteUtensil(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteUtensil(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListUtensilFunctions(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.svc.ListUtensilFunctions(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateUtensilFunction(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateUtensilFunctionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateUtensilFunction(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateUtensilFunction(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateUtensilFunctionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateUtensilFunction(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteUtensilFunction(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteUtensilFunction(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, nil)
}

// ---------- 食材/调料 ----------

func (h *Handler) ListItemCategories(c *gin.Context) {
	items, err := h.svc.ListItemCategories(c.Request.Context(), c.Query("kind"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateItemCategory(c *gin.Context) {
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateItemCategory(c.Request.Context(), &req, c.Query("kind"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateItemCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateItemCategory(c.Request.Context(), id, &req, c.Query("kind"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteItemCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteItemCategory(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListItems(c *gin.Context) {
	items, err := h.svc.ListItems(c.Request.Context(), c.Query("kind"), queryID(c, "category_id"), c.Query("keyword"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateItem(c *gin.Context) {
	var req CreateItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateItem(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateItem(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateItem(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteItem(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteItem(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) ListItemPrices(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	items, err := h.svc.ListItemPrices(c.Request.Context(), id, limit)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateItemPrice(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req CreateItemPriceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateItemPrice(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ---------- 美食历史 ----------

func (h *Handler) ListFoodHistory(c *gin.Context) {
	var req ListFoodHistoryReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListFoodHistory(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, PaginatedResp[FoodHistory]{Items: items, HasMore: hasMore, Total: total})
}

func (h *Handler) FoodHistoryStats(c *gin.Context) {
	var req ListFoodHistoryReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	stats, err := h.svc.FoodHistoryStats(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, stats)
}

func (h *Handler) GetFoodHistory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetFoodHistory(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) CreateFoodHistory(c *gin.Context) {
	var req CreateFoodHistoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateFoodHistory(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ImportFoodHistory(c *gin.Context) {
	var req ImportFoodHistoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	resp, err := h.svc.ImportFoodHistory(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) UpdateFoodHistory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateFoodHistoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateFoodHistory(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteFoodHistory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteFoodHistory(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) fail(c *gin.Context, err error) {
	var fe *FoodError
	if errors.As(err, &fe) {
		code := appErr.CodeParamErr
		switch fe.Code {
		case ErrMerchantNotFound, ErrBranchNotFound, ErrOfferNotFound, ErrStoredValueNotFound,
			ErrUtensilNotFound, ErrUtensilFuncNotFound, ErrItemNotFound, ErrCategoryNotFound, ErrHistoryNotFound,
			ErrMerchantTagNotFound:
			code = appErr.CodeNotFound
		}
		response.Fail(c, appErr.New(code, fe.Message()).WithDetail(fe.Detail))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "美食服务错误", err))
}
