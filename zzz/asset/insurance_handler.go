package asset

import (
	"strconv"

	"github.com/Allinost/go-backend-core/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListInsurancePolicies 保单列表。
// @Summary      保单列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]InsurancePolicy}
// @Router       /zzz-asset/insurance/policies [get]
func (h *Handler) ListInsurancePolicies(c *gin.Context) {
	var req ListInsurancePoliciesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListInsurancePolicies(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// CreateInsurancePolicy 创建保单。
// @Summary      创建保单
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        body  body  CreateInsurancePolicyReq  true  "保单"
// @Success      200  {object}  response.Response{data=InsurancePolicy}
// @Router       /zzz-asset/insurance/policies [post]
func (h *Handler) CreateInsurancePolicy(c *gin.Context) {
	var req CreateInsurancePolicyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateInsurancePolicy(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// GetInsurancePolicy 保单详情。
// @Summary      保单详情
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "保单 ID"
// @Success      200  {object}  response.Response{data=InsurancePolicy}
// @Router       /zzz-asset/insurance/policies/{id} [get]
func (h *Handler) GetInsurancePolicy(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetInsurancePolicy(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// UpdateInsurancePolicy 更新保单。
// @Summary      更新保单
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                       true  "保单 ID"
// @Param        body  body  UpdateInsurancePolicyReq  true  "保单"
// @Success      200  {object}  response.Response{data=InsurancePolicy}
// @Router       /zzz-asset/insurance/policies/{id} [put]
func (h *Handler) UpdateInsurancePolicy(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateInsurancePolicyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateInsurancePolicy(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// DeleteInsurancePolicy 删除保单。
// @Summary      删除保单
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "保单 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/insurance/policies/{id} [delete]
func (h *Handler) DeleteInsurancePolicy(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteInsurancePolicy(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListInsured 被保人列表。
// @Summary      被保人列表
// @Tags         zzz-asset
// @Produce      json
// @Param        id  path  int  true  "保单 ID"
// @Success      200  {object}  response.Response{data=[]Insured}
// @Router       /zzz-asset/insurance/policies/{id}/insureds [get]
func (h *Handler) ListInsured(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	items, err := h.svc.ListInsured(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// AddInsured 添加被保人。
// @Summary      添加被保人
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int            true  "保单 ID"
// @Param        body  body  AddInsuredReq  true  "被保人"
// @Success      200  {object}  response.Response{data=Insured}
// @Router       /zzz-asset/insurance/policies/{id}/insureds [post]
func (h *Handler) AddInsured(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req AddInsuredReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.AddInsured(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// RemoveInsured 移除被保人。
// @Summary      移除被保人
// @Tags         zzz-asset
// @Produce      json
// @Param        id          path  int  true  "保单 ID"
// @Param        insured_id  path  int  true  "被保人 ID"
// @Success      200  {object}  response.Response
// @Router       /zzz-asset/insurance/policies/{id}/insureds/{insured_id} [delete]
func (h *Handler) RemoveInsured(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	insuredID, err := strconv.ParseInt(c.Param("insured_id"), 10, 64)
	if err != nil || insuredID <= 0 {
		response.ParamErr(c, "insured_id 必须是正整数")
		return
	}
	if err := h.svc.RemoveInsured(c.Request.Context(), id, insuredID); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ListPremiums 缴费期次列表。
// @Summary      缴费期次列表
// @Tags         zzz-asset
// @Produce      json
// @Success      200  {object}  response.Response{data=[]InsurancePremium}
// @Router       /zzz-asset/insurance/premiums [get]
func (h *Handler) ListPremiums(c *gin.Context) {
	var req ListPremiumsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListPremiums(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// GeneratePremiums 生成缴费计划。
// @Summary      生成缴费计划
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int                   true  "保单 ID"
// @Param        body  body  GeneratePremiumsReq   true  "生成参数"
// @Success      200  {object}  response.Response{data=[]InsurancePremium}
// @Router       /zzz-asset/insurance/policies/{id}/premiums [post]
func (h *Handler) GeneratePremiums(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req GeneratePremiumsReq
	_ = c.ShouldBindJSON(&req)
	items, err := h.svc.GeneratePremiums(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

// PayPremium 缴纳保费并生成复式凭证。
// @Summary      缴纳保费
// @Tags         zzz-asset
// @Accept       json
// @Produce      json
// @Param        id    path  int            true  "缴费期次 ID"
// @Param        body  body  PayPremiumReq  true  "付款账户"
// @Success      200  {object}  response.Response{data=Journal}
// @Router       /zzz-asset/insurance/premiums/{id}/pay [post]
func (h *Handler) PayPremium(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req PayPremiumReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.PayPremium(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}
