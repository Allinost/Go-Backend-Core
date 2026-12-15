package food

import "time"

// 美食历史来源类型。
const (
	HistoryKindGroupBuy = "groupbuy"
	HistoryKindDelivery = "delivery"
	HistoryKindHomemade = "homemade"
	HistoryKindDineIn   = "dinein"
)

var validHistoryKinds = map[string]bool{
	HistoryKindGroupBuy: true,
	HistoryKindDelivery: true,
	HistoryKindHomemade: true,
	HistoryKindDineIn:   true,
}

// FoodHistory 已吃过的美食记录。
type FoodHistory struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	MerchantID   *int64    `json:"merchant_id,omitempty"`
	BranchID     *int64    `json:"branch_id,omitempty"`
	OfferID      *int64    `json:"offer_id,omitempty"`
	RecipeID     *int64    `json:"recipe_id,omitempty"`
	EatenAt      string    `json:"eaten_at"`
	Amount       float64   `json:"amount"`
	Rating       float64   `json:"rating"`
	Review       string    `json:"review"`
	Tags         []string  `json:"tags"`
	MerchantName string    `json:"merchant_name,omitempty"`
	BranchName   string    `json:"branch_name,omitempty"`
	OfferTitle   string    `json:"offer_title,omitempty"`
	RecipeName   string    `json:"recipe_name,omitempty"`
	CreatedBy    string    `json:"created_by"`
	UpdatedBy    string    `json:"updated_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ListFoodHistoryReq struct {
	Page       int      `form:"page"`
	PageSize   int      `form:"page_size"`
	Keyword    string   `form:"keyword"`
	Kind       string   `form:"kind"`
	MerchantID int64    `form:"merchant_id"`
	BranchID   int64    `form:"branch_id"`
	OfferID    int64    `form:"offer_id"`
	RecipeID   int64    `form:"recipe_id"`
	MinRating  *float64 `form:"min_rating"`
	MaxRating  *float64 `form:"max_rating"`
	From       string   `form:"from"`
	To         string   `form:"to"`
}

func (r *ListFoodHistoryReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}
func (r *ListFoodHistoryReq) Offset() int { return (r.Page - 1) * r.PageSize }

type CreateFoodHistoryReq struct {
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	MerchantID *int64   `json:"merchant_id"`
	BranchID   *int64   `json:"branch_id"`
	OfferID    *int64   `json:"offer_id"`
	RecipeID   *int64   `json:"recipe_id"`
	EatenAt    string   `json:"eaten_at"`
	Amount     *float64 `json:"amount"`
	Rating     *float64 `json:"rating"`
	Review     string   `json:"review"`
	Tags       []string `json:"tags"`
}

type UpdateFoodHistoryReq struct {
	Kind       *string   `json:"kind"`
	Title      *string   `json:"title"`
	MerchantID *int64    `json:"merchant_id"`
	BranchID   *int64    `json:"branch_id"`
	OfferID    *int64    `json:"offer_id"`
	RecipeID   *int64    `json:"recipe_id"`
	EatenAt    *string   `json:"eaten_at"`
	Amount     *float64  `json:"amount"`
	Rating     *float64  `json:"rating"`
	Review     *string   `json:"review"`
	Tags       *[]string `json:"tags"`
}

type ImportFoodHistoryReq struct {
	Items []CreateFoodHistoryReq `json:"items" binding:"required"`
}

type ImportFoodHistoryResp struct {
	Items []FoodHistory `json:"items"`
	Count int           `json:"count"`
}

type FoodHistoryKindStat struct {
	Kind        string  `json:"kind"`
	Count       int     `json:"count"`
	AvgRating   float64 `json:"avg_rating"`
	TotalAmount float64 `json:"total_amount"`
}

type FoodHistoryStats struct {
	Total       int                   `json:"total"`
	AvgRating   float64               `json:"avg_rating"`
	TotalAmount float64               `json:"total_amount"`
	ByKind      []FoodHistoryKindStat `json:"by_kind"`
}
