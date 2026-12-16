package asset

import (
	"context"
	"math"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Allinost/go-backend-core/internal/modules"
	"github.com/Allinost/go-backend-core/internal/pkg/dataquality"
	"github.com/Allinost/go-backend-core/internal/pkg/response"
	ia "github.com/Allinost/go-backend-core/zzz/ia"
)

// IAValuation 关联投资分析账户的估值快照。
type IAValuation struct {
	AssetAccountID int64   `json:"asset_account_id"`
	IAAccountID    string  `json:"ia_account_id"`
	IAAccountName  string  `json:"ia_account_name"`
	Currency       string  `json:"currency"`
	TotalCost      float64 `json:"total_cost"`
	TotalValue     float64 `json:"total_value"`
	TotalPnL       float64 `json:"total_pnl"`
	PnLRatio       float64 `json:"pnl_ratio"`
	CashBalance    float64 `json:"cash_balance"`
	Positions      int     `json:"positions"`
	Missing        bool    `json:"missing"`
}

// ReconciliationItem 资产账户与 ia 账户的对账行。
type ReconciliationItem struct {
	AssetAccountID int64   `json:"asset_account_id"`
	AssetName      string  `json:"asset_name"`
	IAAccountID    string  `json:"ia_account_id"`
	IAAccountName  string  `json:"ia_account_name"`
	Currency       string  `json:"currency"`
	AssetBalance   float64 `json:"asset_balance"`
	IAValue        float64 `json:"ia_value"`
	Difference     float64 `json:"difference"`
	Status         string  `json:"status"` // ok / diff / missing
}

// ReconciliationResp 对账结果。
type ReconciliationResp struct {
	Items              []ReconciliationItem                `json:"items"`
	LinkedCount        int                                 `json:"linked_count"`
	MatchedCount       int                                 `json:"matched_count"`
	DiffCount          int                                 `json:"diff_count"`
	MissingCount       int                                 `json:"missing_count"`
	AssetTotal         float64                             `json:"asset_total"`
	IATotal            float64                             `json:"ia_total"`
	UnlinkedIAAccounts []string                            `json:"unlinked_ia_accounts"`
	Metrics            map[string]dataquality.MetricResult `json:"metrics,omitempty"`
	DataQuality        string                              `json:"data_quality,omitempty"`
	Warnings           []string                            `json:"warnings,omitempty"`
	AsOf               string                              `json:"as_of,omitempty"`
	Method             string                              `json:"method,omitempty"`
}

func getIAService() (*ia.Service, bool) {
	mod := modules.Get("zzz-ia")
	if mod == nil {
		return nil, false
	}
	m, ok := mod.(*ia.Module)
	if !ok {
		return nil, false
	}
	svc := m.GetService()
	return svc, svc != nil
}

func iaOverview(ctx context.Context, svc *ia.Service) (*ia.OverviewResp, error) {
	return svc.Overview(ctx)
}

// GetIAAccountValuation 读取资产账户关联的 ia 账户估值。
func (h *Handler) GetIAAccountValuation(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	acct, err := h.svc.GetAccount(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	if acct.IAAccountID == nil || *acct.IAAccountID == "" {
		h.fail(c, newErrDetail(ErrParam, "该账户未关联投资分析账户"))
		return
	}
	iaSvc, ok := getIAService()
	if !ok {
		h.fail(c, newErrDetail(ErrParam, "投资分析模块不可用"))
		return
	}
	overview, err := iaOverview(c.Request.Context(), iaSvc)
	if err != nil {
		h.fail(c, err)
		return
	}
	summary, exists := overview.Accounts[*acct.IAAccountID]
	if !exists {
		response.Success(c, IAValuation{
			AssetAccountID: acct.ID, IAAccountID: *acct.IAAccountID,
			Currency: acct.Currency, Missing: true,
		})
		return
	}
	positions, err := iaSvc.ListPositions(c.Request.Context(), &ia.ListPositionsReq{AccountID: *acct.IAAccountID})
	if err != nil {
		h.fail(c, err)
		return
	}
	iaName := *acct.IAAccountID
	if accounts, _, _, lerr := iaSvc.ListAccounts(c.Request.Context(), &ia.ListAccountsReq{Page: 1, PageSize: 100}); lerr == nil {
		for _, a := range accounts {
			if a.ID == *acct.IAAccountID {
				iaName = a.Name
				break
			}
		}
	}
	response.Success(c, IAValuation{
		AssetAccountID: acct.ID, IAAccountID: *acct.IAAccountID, IAAccountName: iaName,
		Currency: acct.Currency, TotalCost: summary.TotalCost, TotalValue: summary.TotalValue,
		TotalPnL: summary.TotalPnL, PnLRatio: summary.PnLRatio, CashBalance: summary.CashBalance,
		Positions: len(positions),
	})
}

// Reconciliation 对比资产账户余额与关联 ia 账户市值。
func (h *Handler) Reconciliation(c *gin.Context) {
	ctx := c.Request.Context()
	subjectID := reportSubjectID(c)
	accounts, err := h.svc.ListAccounts(ctx, &ListAccountsReq{})
	if err != nil {
		h.fail(c, err)
		return
	}
	iaSvc, ok := getIAService()
	if !ok {
		h.fail(c, newErrDetail(ErrParam, "投资分析模块不可用"))
		return
	}
	overview, err := iaOverview(ctx, iaSvc)
	if err != nil {
		h.fail(c, err)
		return
	}
	iaAccounts, _, _, err := iaSvc.ListAccounts(ctx, &ia.ListAccountsReq{Page: 1, PageSize: 100, SubjectID: subjectID})
	if err != nil {
		h.fail(c, err)
		return
	}
	iaName := make(map[string]string, len(iaAccounts))
	for _, a := range iaAccounts {
		iaName[a.ID] = a.Name
	}

	resp := &ReconciliationResp{Items: []ReconciliationItem{}, UnlinkedIAAccounts: []string{}}
	linked := make(map[string]bool)
	for _, a := range accounts {
		if subjectID != nil && (a.SubjectID == nil || *a.SubjectID != *subjectID) {
			continue
		}
		if a.IAAccountID == nil || *a.IAAccountID == "" {
			continue
		}
		linked[*a.IAAccountID] = true
		resp.LinkedCount++
		item := ReconciliationItem{
			AssetAccountID: a.ID, AssetName: a.Name, IAAccountID: *a.IAAccountID,
			IAAccountName: iaName[*a.IAAccountID], Currency: a.Currency, AssetBalance: a.Balance,
		}
		summary, exists := overview.Accounts[*a.IAAccountID]
		if !exists {
			item.Status = "missing"
			resp.MissingCount++
		} else {
			item.IAValue = summary.TotalValue
			item.Difference = round4(a.Balance - summary.TotalValue)
			if math.Abs(item.Difference) < 0.01 {
				item.Status = "ok"
				resp.MatchedCount++
			} else {
				item.Status = "diff"
				resp.DiffCount++
			}
			resp.AssetTotal += a.Balance
			resp.IATotal += summary.TotalValue
		}
		resp.Items = append(resp.Items, item)
	}
	for _, a := range iaAccounts {
		if !linked[a.ID] {
			resp.UnlinkedIAAccounts = append(resp.UnlinkedIAAccounts, a.Name)
		}
	}
	resp.AsOf = time.Now().Format(dateLayout)
	resp.Method = "asset_ia_account_balance_vs_ia_overview_value"
	resp.Metrics, resp.DataQuality, resp.Warnings = reconciliationQuality(resp, resp.AsOf)
	response.Success(c, resp)
}
