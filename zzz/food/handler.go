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

// ListMerchants 店铺列表。
// @Summary 店铺列表
// @Tags food
// @Accept json
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Param keyword query string false "名称/备注/地址"
// @Param province query string false "省"
// @Param city query string false "市"
// @Param district query string false "区"
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=PaginatedResp[Merchant]}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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

// CreateMerchant 新建店铺。
// @Summary 新建店铺
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateMerchantReq true "店铺信息"
// @Success 200 {object} response.Response{data=Merchant}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/merchants [post]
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

// GetMerchant 查询店铺详情。
// @Summary 店铺详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "店铺 ID"
// @Success 200 {object} response.Response{data=Merchant}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/merchants/{id} [get]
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

// UpdateMerchant 修改店铺。
// @Summary 修改店铺
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "店铺 ID"
// @Param body body UpdateMerchantReq true "店铺更新字段"
// @Success 200 {object} response.Response{data=Merchant}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/merchants/{id} [put]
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

// DeleteMerchant 软删除店铺。
// @Summary 删除店铺
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "店铺 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/merchants/{id} [delete]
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
// @Accept json
// @Produce json
// @Param merchant_id query int true "店铺 ID"
// @Param tag_type query string false "pro/con"
// @Success 200 {object} response.Response{data=[]MerchantTag}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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
// @Accept json
// @Produce json
// @Param id path int true "标签 ID"
// @Success 200 {object} response.Response{data=MerchantTag}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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
// @Accept json
// @Produce json
// @Param id path int true "标签 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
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

// ListBranches 查询店铺分店。
// @Summary 分店列表
// @Tags food
// @Accept json
// @Produce json
// @Param merchant_id query int true "店铺 ID"
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=[]Branch}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/branches [get]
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

// CreateBranch 新建分店。
// @Summary 新建分店
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateBranchReq true "分店信息"
// @Success 200 {object} response.Response{data=Branch}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/branches [post]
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

// UpdateBranch 修改分店。
// @Summary 修改分店
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分店 ID"
// @Param body body UpdateBranchReq true "分店更新字段"
// @Success 200 {object} response.Response{data=Branch}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/branches/{id} [put]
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

// DeleteBranch 删除分店。
// @Summary 删除分店
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分店 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/branches/{id} [delete]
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

// ListOffers 查询团购/外卖/到店优惠。
// @Summary 优惠列表
// @Tags food
// @Accept json
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Param keyword query string false "标题/平台/备注"
// @Param merchant_id query int false "店铺 ID"
// @Param branch_id query int false "分店 ID"
// @Param channel query string false "groupbuy/delivery/dinein"
// @Param platform query string false "平台"
// @Param min_price query number false "最低价格"
// @Param max_price query number false "最高价格"
// @Param province query string false "省"
// @Param city query string false "市"
// @Param district query string false "区"
// @Param available_on query string false "指定日期 YYYY-MM-DD"
// @Param day_part query string false "breakfast/lunch/dinner/late_night"
// @Param weekday query int false "周几 1-7"
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=PaginatedResp[Offer]}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers [get]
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

// CreateOffer 新建优惠。
// @Summary 新建优惠
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateOfferReq true "优惠信息"
// @Success 200 {object} response.Response{data=Offer}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers [post]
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

// GetOffer 查询优惠详情。
// @Summary 优惠详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "优惠 ID"
// @Success 200 {object} response.Response{data=Offer}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers/{id} [get]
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

// UpdateOffer 修改优惠。
// @Summary 修改优惠
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "优惠 ID"
// @Param body body UpdateOfferReq true "优惠更新字段"
// @Success 200 {object} response.Response{data=Offer}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers/{id} [put]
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

// DeleteOffer 删除优惠。
// @Summary 删除优惠
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "优惠 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers/{id} [delete]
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

// TodayRecommendations 今日优惠推荐。
// @Summary 今日推荐
// @Tags food
// @Accept json
// @Produce json
// @Param date query string false "日期 YYYY-MM-DD，默认今天"
// @Param day_part query string false "餐段"
// @Param province query string false "省"
// @Param city query string false "市"
// @Param district query string false "区"
// @Param limit query int false "返回数量"
// @Success 200 {object} response.Response{data=[]Offer}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers/recommendations/today [get]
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

// LowPriceCalendar 查询每日最低可用价。
// @Summary 低价日历
// @Tags food
// @Accept json
// @Produce json
// @Param from query string false "开始日期 YYYY-MM-DD"
// @Param to query string false "结束日期 YYYY-MM-DD"
// @Param channel query string false "渠道"
// @Param platform query string false "平台"
// @Param province query string false "省"
// @Param city query string false "市"
// @Param district query string false "区"
// @Success 200 {object} response.Response{data=[]CalendarDay}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/offers/calendar/low-price [get]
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

// ListStoredValues 查询储值卡。
// @Summary 储值卡列表
// @Tags food
// @Accept json
// @Produce json
// @Param merchant_id query int false "店铺 ID"
// @Param status query string false "active/inactive"
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=[]StoredValue}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values [get]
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

// CreateStoredValue 新建储值卡。
// @Summary 新建储值卡
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateStoredValueReq true "储值卡信息"
// @Success 200 {object} response.Response{data=StoredValue}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values [post]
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

// GetStoredValue 查询储值卡详情。
// @Summary 储值卡详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "储值卡 ID"
// @Success 200 {object} response.Response{data=StoredValue}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values/{id} [get]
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

// UpdateStoredValue 修改储值卡，余额差额写入调整流水。
// @Summary 修改储值卡
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "储值卡 ID"
// @Param body body UpdateStoredValueReq true "储值卡更新字段"
// @Success 200 {object} response.Response{data=StoredValue}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 409 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values/{id} [put]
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

// DeleteStoredValue 删除储值卡。
// @Summary 删除储值卡
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "储值卡 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values/{id} [delete]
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

// ListStoredValueTxns 查询储值卡流水。
// @Summary 储值流水列表
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "储值卡 ID"
// @Param limit query int false "返回条数，默认 100"
// @Success 200 {object} response.Response{data=[]StoredValueTxn}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values/{id}/transactions [get]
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

// CreateStoredValueTxn 新增充值/消费/退款等流水。
// @Summary 新增储值流水
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "储值卡 ID"
// @Param body body CreateStoredValueTxnReq true "储值流水"
// @Success 200 {object} response.Response{data=StoredValueTxn}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 409 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/stored-values/{id}/transactions [post]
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

// ListRecipeCategories 查询菜谱分类。
// @Summary 菜谱分类列表
// @Tags food
// @Accept json
// @Produce json
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=[]RecipeCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipe-categories [get]
func (h *Handler) ListRecipeCategories(c *gin.Context) {
	items, err := h.svc.ListRecipeCategories(c.Request.Context(), c.Query("include_deleted") == "true")
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateRecipeCategory 新建菜谱分类。
// @Summary 新建菜谱分类
// @Tags food
// @Accept json
// @Produce json
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=RecipeCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipe-categories [post]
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

// UpdateRecipeCategory 修改菜谱分类。
// @Summary 修改菜谱分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=RecipeCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipe-categories/{id} [put]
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

// DeleteRecipeCategory 删除菜谱分类。
// @Summary 删除菜谱分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipe-categories/{id} [delete]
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

// ListRecipes 查询菜谱/模板。
// @Summary 菜谱列表
// @Tags food
// @Accept json
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Param keyword query string false "关键词"
// @Param category_id query int false "分类 ID"
// @Param status query string false "draft/published"
// @Param is_template query bool false "是否模板"
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=PaginatedResp[Recipe]}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes [get]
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

// CreateRecipe 新建菜谱。
// @Summary 新建菜谱
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateRecipeReq true "菜谱信息"
// @Success 200 {object} response.Response{data=Recipe}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes [post]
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

// GetRecipe 查询菜谱详情。
// @Summary 菜谱详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Success 200 {object} response.Response{data=Recipe}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id} [get]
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

// UpdateRecipe 修改菜谱。
// @Summary 修改菜谱
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param body body UpdateRecipeReq true "菜谱更新字段"
// @Success 200 {object} response.Response{data=Recipe}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id} [put]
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

// DeleteRecipe 删除菜谱。
// @Summary 删除菜谱
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id} [delete]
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

// GetRecipeGraph 查询菜谱画布、耗时与关键路径。
// @Summary 获取菜谱图
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Success 200 {object} response.Response{data=RecipeGraphResp}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/graph [get]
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

// SaveRecipeGraph 保存并校验菜谱画布。
// @Summary 保存菜谱图
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param body body SaveRecipeGraphReq true "菜谱节点、边与用量"
// @Success 200 {object} response.Response{data=RecipeGraphResp}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/graph [put]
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

// PublishRecipe 发布菜谱并生成版本快照。
// @Summary 发布菜谱
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param body body PublishRecipeReq false "发布说明"
// @Success 200 {object} response.Response{data=RecipeVersion}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/publish [post]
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

// ListRecipeVersions 查询菜谱历史版本。
// @Summary 菜谱版本列表
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Success 200 {object} response.Response{data=[]RecipeVersion}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/versions [get]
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

// GetRecipeVersion 查询菜谱版本快照。
// @Summary 菜谱版本详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param version_no path int true "版本号"
// @Success 200 {object} response.Response{data=RecipeVersion}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/versions/{version_no} [get]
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

// RestoreRecipeVersion 使用历史快照恢复菜谱。
// @Summary 恢复菜谱版本
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param version_no path int true "版本号"
// @Success 200 {object} response.Response{data=RecipeGraphResp}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/versions/{version_no}/restore [post]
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

// CopyRecipe 复制菜谱及其画布与用量。
// @Summary 复制菜谱
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "源菜谱 ID"
// @Success 200 {object} response.Response{data=Recipe}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/copy [post]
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

// ScaleRecipe 按目标份数缩放用量与成本。
// @Summary 菜谱份量换算
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "菜谱 ID"
// @Param target_servings query int false "目标份数，默认基础份数"
// @Success 200 {object} response.Response{data=RecipeScaleResp}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/recipes/{id}/scale [get]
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

// ListUtensilCategories 查询厨具分类。
// @Summary 厨具分类列表
// @Tags food
// @Accept json
// @Produce json
// @Param include_deleted query bool false "是否包含已删除"
// @Success 200 {object} response.Response{data=[]UtensilCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-categories [get]
func (h *Handler) ListUtensilCategories(c *gin.Context) {
	items, err := h.svc.ListUtensilCategories(c.Request.Context(), c.Query("include_deleted") == "true")
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateUtensilCategory 新建厨具分类。
// @Summary 新建厨具分类
// @Tags food
// @Accept json
// @Produce json
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=UtensilCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-categories [post]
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

// UpdateUtensilCategory 修改厨具分类。
// @Summary 修改厨具分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=UtensilCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-categories/{id} [put]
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

// DeleteUtensilCategory 删除厨具分类。
// @Summary 删除厨具分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-categories/{id} [delete]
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

// ListUtensils 查询厨具。
// @Summary 厨具列表
// @Tags food
// @Accept json
// @Produce json
// @Param category_id query int false "分类 ID"
// @Param keyword query string false "名称关键词"
// @Success 200 {object} response.Response{data=[]Utensil}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils [get]
func (h *Handler) ListUtensils(c *gin.Context) {
	items, err := h.svc.ListUtensils(c.Request.Context(), queryID(c, "category_id"), c.Query("keyword"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateUtensil 新建厨具。
// @Summary 新建厨具
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateUtensilReq true "厨具信息"
// @Success 200 {object} response.Response{data=Utensil}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils [post]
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

// UpdateUtensil 修改厨具。
// @Summary 修改厨具
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具 ID"
// @Param body body CreateUtensilReq true "厨具信息"
// @Success 200 {object} response.Response{data=Utensil}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils/{id} [put]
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

// DeleteUtensil 删除厨具。
// @Summary 删除厨具
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils/{id} [delete]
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

// ListUtensilFunctions 查询厨具功能。
// @Summary 厨具功能列表
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具 ID"
// @Success 200 {object} response.Response{data=[]UtensilFunction}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils/{id}/functions [get]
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

// CreateUtensilFunction 新建厨具功能。
// @Summary 新建厨具功能
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具 ID"
// @Param body body CreateUtensilFunctionReq true "厨具功能"
// @Success 200 {object} response.Response{data=UtensilFunction}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensils/{id}/functions [post]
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

// UpdateUtensilFunction 修改厨具功能。
// @Summary 修改厨具功能
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具功能 ID"
// @Param body body CreateUtensilFunctionReq true "厨具功能更新"
// @Success 200 {object} response.Response{data=UtensilFunction}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-functions/{id} [put]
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

// DeleteUtensilFunction 删除厨具功能。
// @Summary 删除厨具功能
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "厨具功能 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/utensil-functions/{id} [delete]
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

// ListItemCategories 查询食材/调料分类。
// @Summary 食材分类列表
// @Tags food
// @Accept json
// @Produce json
// @Param kind query string false "item/seasoning"
// @Success 200 {object} response.Response{data=[]ItemCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/item-categories [get]
func (h *Handler) ListItemCategories(c *gin.Context) {
	items, err := h.svc.ListItemCategories(c.Request.Context(), c.Query("kind"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateItemCategory 新建食材/调料分类。
// @Summary 新建食材分类
// @Tags food
// @Accept json
// @Produce json
// @Param kind query string false "item/seasoning"
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=ItemCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/item-categories [post]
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

// UpdateItemCategory 修改食材/调料分类。
// @Summary 修改食材分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Param kind query string false "item/seasoning"
// @Param body body CategoryReq true "分类信息"
// @Success 200 {object} response.Response{data=ItemCategory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/item-categories/{id} [put]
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

// DeleteItemCategory 删除食材/调料分类。
// @Summary 删除食材分类
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "分类 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/item-categories/{id} [delete]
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

// ListItems 查询食材/调料。
// @Summary 食材列表
// @Tags food
// @Accept json
// @Produce json
// @Param kind query string false "item/seasoning"
// @Param category_id query int false "分类 ID"
// @Param keyword query string false "名称关键词"
// @Success 200 {object} response.Response{data=[]Item}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items [get]
func (h *Handler) ListItems(c *gin.Context) {
	items, err := h.svc.ListItems(c.Request.Context(), c.Query("kind"), queryID(c, "category_id"), c.Query("keyword"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateItem 新建食材/调料。
// @Summary 新建食材
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateItemReq true "食材信息"
// @Success 200 {object} response.Response{data=Item}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items [post]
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

// UpdateItem 修改食材/调料。
// @Summary 修改食材
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "食材 ID"
// @Param body body CreateItemReq true "食材信息"
// @Success 200 {object} response.Response{data=Item}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items/{id} [put]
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

// DeleteItem 删除食材/调料。
// @Summary 删除食材
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "食材 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items/{id} [delete]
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

// ListItemPrices 查询食材价格快照。
// @Summary 食材价格列表
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "食材 ID"
// @Param limit query int false "返回条数，默认 50"
// @Success 200 {object} response.Response{data=[]ItemPrice}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items/{id}/prices [get]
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

// CreateItemPrice 新增食材价格快照。
// @Summary 新增食材价格
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "食材 ID"
// @Param body body CreateItemPriceReq true "价格快照"
// @Success 200 {object} response.Response{data=ItemPrice}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/items/{id}/prices [post]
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

// ListFoodHistory 查询已吃记录。
// @Summary 美食历史列表
// @Tags food
// @Accept json
// @Produce json
// @Param page query int false "页码"
// @Param page_size query int false "每页数量"
// @Param keyword query string false "关键词（标题/评价/店铺/优惠/菜谱）"
// @Param kind query string false "类型：groupbuy/delivery/homemade/dinein"
// @Param merchant_id query int false "店铺 ID"
// @Param branch_id query int false "分店 ID"
// @Param offer_id query int false "优惠 ID"
// @Param recipe_id query int false "菜谱 ID"
// @Param min_rating query number false "最低评分"
// @Param max_rating query number false "最高评分"
// @Param from query string false "开始日期 YYYY-MM-DD"
// @Param to query string false "结束日期 YYYY-MM-DD"
// @Success 200 {object} response.Response{data=PaginatedResp[FoodHistory]}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history [get]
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

// FoodHistoryStats 查询已吃记录回顾统计。
// @Summary 美食历史统计
// @Tags food
// @Accept json
// @Produce json
// @Param keyword query string false "关键词（标题/评价/店铺/优惠/菜谱）"
// @Param kind query string false "类型：groupbuy/delivery/homemade/dinein"
// @Param merchant_id query int false "店铺 ID"
// @Param branch_id query int false "分店 ID"
// @Param offer_id query int false "优惠 ID"
// @Param recipe_id query int false "菜谱 ID"
// @Param min_rating query number false "最低评分"
// @Param max_rating query number false "最高评分"
// @Param from query string false "开始日期 YYYY-MM-DD"
// @Param to query string false "结束日期 YYYY-MM-DD"
// @Success 200 {object} response.Response{data=FoodHistoryStats}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history/stats [get]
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

// GetFoodHistory 查询已吃记录详情。
// @Summary 美食历史详情
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Response{data=FoodHistory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history/{id} [get]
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

// CreateFoodHistory 新建已吃记录。
// @Summary 新建美食历史
// @Tags food
// @Accept json
// @Produce json
// @Param body body CreateFoodHistoryReq true "已吃记录"
// @Success 200 {object} response.Response{data=FoodHistory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history [post]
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

// ImportFoodHistory 批量导入已吃记录（最多 200 条）。
// @Summary 批量导入美食历史
// @Tags food
// @Accept json
// @Produce json
// @Param body body ImportFoodHistoryReq true "美食历史导入请求"
// @Success 200 {object} response.Response{data=ImportFoodHistoryResp}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history/import [post]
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

// UpdateFoodHistory 修改已吃记录。
// @Summary 修改美食历史
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "记录 ID"
// @Param body body UpdateFoodHistoryReq true "已吃记录更新字段"
// @Success 200 {object} response.Response{data=FoodHistory}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history/{id} [put]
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

// DeleteFoodHistory 软删除已吃记录。
// @Summary 删除美食历史
// @Tags food
// @Accept json
// @Produce json
// @Param id path int true "记录 ID"
// @Success 200 {object} response.Response{data=object}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 403 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Security BearerAuth
// @Router /zzz-food/history/{id} [delete]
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
