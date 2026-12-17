package ia

import "time"

const (
	LotStatusOpen   = "open"
	LotStatusClosed = "closed"
)

// Lot 成本批次（对应 zzz_ia_lot）。
type Lot struct {
	ID                int64     `json:"id"`
	AccountID         string    `json:"account_id"`
	AccountName       string    `json:"account_name,omitempty"`
	AssetID           string    `json:"asset_id"`
	AssetCode         string    `json:"asset_code,omitempty"`
	AssetName         string    `json:"asset_name,omitempty"`
	OpenTransactionID int64     `json:"open_transaction_id"`
	Method            string    `json:"method"`
	Status            string    `json:"status"`
	Currency          string    `json:"currency"`
	OriginalShares    float64   `json:"original_shares"`
	RemainingShares   float64   `json:"remaining_shares"`
	UnitCost          float64   `json:"unit_cost"`
	OriginalCost      float64   `json:"original_cost"`
	RemainingCost     float64   `json:"remaining_cost"`
	RealizedPnL       float64   `json:"realized_pnl"`
	OpenedAt          string    `json:"opened_at"`
	ClosedAt          string    `json:"closed_at,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type ListLotsReq struct {
	AccountID string `form:"account_id"`
	AssetID   string `form:"asset_id"`
	Method    string `form:"method"`
	Status    string `form:"status"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

func (r *ListLotsReq) Normalize()  { normalizePage(&r.Page, &r.PageSize) }
func (r *ListLotsReq) Offset() int { return (r.Page - 1) * r.PageSize }

type LotSummary struct {
	OpenLots    int     `json:"open_lots"`
	ClosedLots  int     `json:"closed_lots"`
	OpenShares  float64 `json:"open_shares"`
	OpenCost    float64 `json:"open_cost"`
	RealizedPnL float64 `json:"realized_pnl"`
}

type LotBackfillResult struct {
	AccountsProcessed int      `json:"accounts_processed"`
	AssetsProcessed   int      `json:"assets_processed"`
	Lots              int      `json:"lots"`
	Validated         bool     `json:"validated"`
	Errors            []string `json:"errors"`
}

type LotListResp struct {
	Items    []Lot      `json:"items"`
	HasMore  bool       `json:"has_more"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
	Summary  LotSummary `json:"summary"`
}
