package asset

import (
	"encoding/csv"
	"errors"
	"strconv"

	appErr "github.com/Allinost/go-backend-core/internal/pkg/errors"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	svcAuth "github.com/Allinost/go-backend-core/internal/services/auth"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	svc  *Service
	rbac *svcAuth.RBACService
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

// ---------- 分类 ----------

func (h *Handler) ListCategories(c *gin.Context) {
	var req ListCategoriesReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListCategories(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateCategory(c *gin.Context) {
	var req CreateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateCategory(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateCategory(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteCategory(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 账户 ----------

func (h *Handler) ListAccounts(c *gin.Context) {
	var req ListAccountsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListAccounts(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	uid := int64(c.GetUint("user_id"))
	admin := h.rbac != nil && h.rbac.IsAdmin(uint(uid))
	items, err = h.svc.FilterReadableAccounts(c.Request.Context(), items, uid, admin)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateAccount(c *gin.Context) {
	var req CreateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateAccount(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetAccount(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetAccount(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateAccount(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateAccountReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateAccount(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteAccount(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteAccount(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 条目 ----------

func (h *Handler) ListItems(c *gin.Context) {
	var req ListItemsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListItems(c.Request.Context(), &req)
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
	item, err := h.svc.CreateItem(c.Request.Context(), &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetItem(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetItem(c.Request.Context(), id)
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
	var req UpdateItemReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateItem(c.Request.Context(), id, &req, actorName(c))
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
	response.Success(c, gin.H{})
}

func (h *Handler) AddItemStoredValueTxn(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req AssetStoredValueTxnReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.AddItemStoredValueTxn(c.Request.Context(), id, &req, actorName(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ---------- 估值 ----------

func (h *Handler) ListValuations(c *gin.Context) {
	var req ListValuationsReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ListValuations(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateValuation(c *gin.Context) {
	var req CreateValuationReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateValuation(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// ---------- 流水 ----------

func (h *Handler) ListLedger(c *gin.Context) {
	var req ListLedgerReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, hasMore, total, err := h.svc.ListLedger(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, PaginatedResp[Ledger]{Items: items, HasMore: hasMore, Total: total})
}

func (h *Handler) ExportLedger(c *gin.Context) {
	var req ListLedgerReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.ParamErr(c, err.Error())
		return
	}
	items, err := h.svc.ExportLedger(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="asset-ledger.csv"`)
	w := csv.NewWriter(c.Writer)
	w.Write([]string{"id", "occurred_at", "entry_type", "amount", "currency", "account_id", "item_id", "category_id", "source", "external_id", "note"})
	for _, l := range items {
		w.Write([]string{
			strconv.FormatInt(l.ID, 10),
			l.OccurredAt.Format("2006-01-02 15:04:05"),
			l.EntryType,
			strconv.FormatFloat(l.Amount, 'f', 2, 64),
			l.Currency,
			optInt64(l.AccountID),
			optInt64(l.ItemID),
			optInt64(l.CategoryID),
			l.Source,
			l.ExternalID,
			l.Note,
		})
	}
	w.Flush()
}

func optInt64(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func (h *Handler) CreateLedger(c *gin.Context) {
	var req CreateLedgerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateLedger(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

// BatchCreateLedger 批量导入流水（单次最多 10000 条）。
func (h *Handler) BatchCreateLedger(c *gin.Context) {
	var req BatchCreateLedgerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	res, err := h.svc.CreateLedgerBatch(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handler) GetLedger(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetLedger(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateLedger(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateLedgerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateLedger(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteLedger(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteLedger(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 报表 / 汇率 ----------

// Overview 资产总览。scope 为空时保持旧行为；传入 person/family/include_managed/include_hidden 时按主体口径过滤。
func (h *Handler) Overview(c *gin.Context) {
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	item, err := h.svc.ScopedOverview(c.Request.Context(), c.Query("scope"), subjectID)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) MonthlyBill(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	month, _ := strconv.Atoi(c.Query("month"))
	item, err := h.svc.MonthlyBill(c.Request.Context(), year, month)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) YearlyBill(c *gin.Context) {
	year, _ := strconv.Atoi(c.Query("year"))
	item, err := h.svc.YearlyBill(c.Request.Context(), year)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GenerateSnapshot(c *gin.Context) {
	var req struct {
		SnapDate string `json:"snap_date"`
	}
	_ = c.ShouldBindJSON(&req)
	item, err := h.svc.GenerateSnapshot(c.Request.Context(), req.SnapDate)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ListSnapshots(c *gin.Context) {
	items, err := h.svc.ListSnapshots(c.Request.Context(), c.Query("from"), c.Query("to"))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) ChartComposition(c *gin.Context) {
	item, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ChartTrend(c *gin.Context) {
	months, _ := strconv.Atoi(c.DefaultQuery("months", "12"))
	item, err := h.svc.ChartTrend(c.Request.Context(), months)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) ListFxRates(c *gin.Context) {
	items, err := h.svc.ListFxRates(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) UpsertFxRate(c *gin.Context) {
	var req UpsertFxRateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.UpsertFxRate(c.Request.Context(), &req); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 图表偏好 ----------

func userIDFromCtx(c *gin.Context) int64 {
	if v, ok := c.Get("user_id"); ok {
		if id, ok := v.(uint); ok {
			return int64(id)
		}
	}
	return 0
}

func (h *Handler) ListChartPreferences(c *gin.Context) {
	items, err := h.svc.ListChartPreferences(c.Request.Context(), userIDFromCtx(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) UpsertChartPreference(c *gin.Context) {
	var req UpsertChartPrefReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	if err := h.svc.UpsertChartPreference(c.Request.Context(), userIDFromCtx(c), &req); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) DeleteChartPreference(c *gin.Context) {
	if err := h.svc.DeleteChartPreference(c.Request.Context(), userIDFromCtx(c), c.Param("key")); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

// ---------- 退休方案 ----------

func (h *Handler) ListRetirementPlans(c *gin.Context) {
	items, err := h.svc.ListRetirementPlans(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, items)
}

func (h *Handler) CreateRetirementPlan(c *gin.Context) {
	var req CreateRetirementPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.CreateRetirementPlan(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) GetRetirementPlan(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	item, err := h.svc.GetRetirementPlan(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) UpdateRetirementPlan(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req UpdateRetirementPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.UpdateRetirementPlan(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) DeleteRetirementPlan(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteRetirementPlan(c.Request.Context(), id); err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, gin.H{})
}

func (h *Handler) SimulateRetirementPlan(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	var req SimulateRetirementReq
	if err := c.ShouldBindJSON(&req); err != nil {
		req = SimulateRetirementReq{}
	}
	item, err := h.svc.SimulateRetirementPlan(c.Request.Context(), id, &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) SimulateRetirement(c *gin.Context) {
	var req SimulateRetirementReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.ParamErr(c, "参数错误: "+err.Error())
		return
	}
	item, err := h.svc.SimulateRetirement(c.Request.Context(), &req)
	if err != nil {
		h.fail(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) fail(c *gin.Context, err error) {
	var ae *AssetError
	if errors.As(err, &ae) {
		code := appErr.CodeParamErr
		switch ae.Code {
		case ErrCategoryNotFound, ErrAccountNotFound, ErrItemNotFound, ErrLedgerNotFound,
			ErrSubjectNotFound, ErrSubjectMemberNotFound, ErrShareNotFound,
			ErrJournalNotFound, ErrTrashNotFound, ErrBudgetNotFound, ErrBudgetGroupNotFound, ErrRuleNotFound,
			ErrPolicyNotFound, ErrPremiumNotFound, ErrReminderNotFound:
			code = appErr.CodeNotFound
		case ErrSubjectCycle, ErrSubjectHasChildren, ErrSubjectHasAccounts, ErrInvalidParentSubject,
			ErrJournalUnbalanced, ErrMissingFxRate, ErrJournalVoided,
			ErrAccountHasPostings, ErrAccountLinked, ErrSystemAccount:
			code = appErr.CodeParamErr
		}
		response.Fail(c, appErr.New(code, ae.Message()).WithDetail(ae.Detail))
		return
	}
	response.Fail(c, appErr.Wrap(appErr.CodeSystemErr, "资产服务错误", err))
}
