package food

import (
	"strings"
	"time"
)

// 优惠渠道
const (
	ChannelGroupBuy = "groupbuy"
	ChannelDelivery = "delivery"
	ChannelDineIn   = "dinein"
)

// 餐段
const (
	DayPartBreakfast = "breakfast"
	DayPartLunch     = "lunch"
	DayPartDinner    = "dinner"
	DayPartLateNight = "late_night"
)

// 可用日范围
const (
	DayScopeAny     = "any"
	DayScopeWorkday = "workday"
	DayScopeWeekend = "weekend"
	DayScopeHoliday = "holiday"
)

var validChannels = map[string]bool{ChannelGroupBuy: true, ChannelDelivery: true, ChannelDineIn: true}
var validDayParts = map[string]bool{DayPartBreakfast: true, DayPartLunch: true, DayPartDinner: true, DayPartLateNight: true}
var validDayScopes = map[string]bool{DayScopeAny: true, DayScopeWorkday: true, DayScopeWeekend: true, DayScopeHoliday: true}

// Merchant 店铺。
type Merchant struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	Category       string     `json:"category"`
	Rating         float64    `json:"rating"`
	Note           string     `json:"note"`
	AddressDefault string     `json:"address_default"`
	Status         string     `json:"status"`
	Deleted        bool       `json:"deleted"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedBy      string     `json:"created_by"`
	UpdatedBy      string     `json:"updated_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Pros           []string   `json:"pros,omitempty"`
	Cons           []string   `json:"cons,omitempty"`
}

// Branch 分店。
type Branch struct {
	ID            int64          `json:"id"`
	MerchantID    int64          `json:"merchant_id"`
	Name          string         `json:"name"`
	Province      string         `json:"province"`
	City          string         `json:"city"`
	District      string         `json:"district"`
	Address       string         `json:"address"`
	Lat           *float64       `json:"lat,omitempty"`
	Lng           *float64       `json:"lng,omitempty"`
	Phone         string         `json:"phone"`
	BusinessHours map[string]any `json:"business_hours,omitempty"`
	Note          string         `json:"note"`
	SortOrder     int            `json:"sort_order"`
	Deleted       bool           `json:"deleted"`
	DeletedAt     *time.Time     `json:"deleted_at,omitempty"`
	CreatedBy     string         `json:"created_by"`
	UpdatedBy     string         `json:"updated_by"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// OfferRule 优惠可用规则。
type OfferRule struct {
	ID        int64    `json:"id"`
	OfferID   int64    `json:"offer_id"`
	Weekday   []int16  `json:"weekday"`
	DayPart   []string `json:"day_part"`
	DayScope  string   `json:"day_scope"`
	StartTime *string  `json:"start_time,omitempty"`
	EndTime   *string  `json:"end_time,omitempty"`
	ValidFrom *string  `json:"valid_from,omitempty"`
	ValidTo   *string  `json:"valid_to,omitempty"`
	Note      string   `json:"note"`
}

// Offer 团购/外卖/到店优惠。
type Offer struct {
	ID            int64       `json:"id"`
	MerchantID    int64       `json:"merchant_id"`
	BranchID      *int64      `json:"branch_id,omitempty"`
	Title         string      `json:"title"`
	Channel       string      `json:"channel"`
	Platform      string      `json:"platform"`
	Price         float64     `json:"price"`
	OriginalPrice float64     `json:"original_price"`
	PurchaseURL   string      `json:"purchase_url"`
	ValidFrom     *time.Time  `json:"valid_from,omitempty"`
	ValidTo       *time.Time  `json:"valid_to,omitempty"`
	Stock         *int        `json:"stock,omitempty"`
	Status        string      `json:"status"`
	Note          string      `json:"note"`
	Rules         []OfferRule `json:"rules"`
	Deleted       bool        `json:"deleted"`
	DeletedAt     *time.Time  `json:"deleted_at,omitempty"`
	CreatedBy     string      `json:"created_by"`
	UpdatedBy     string      `json:"updated_by"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`

	// 列表展示字段
	MerchantName string   `json:"merchant_name,omitempty"`
	BranchName   string   `json:"branch_name,omitempty"`
	Province     string   `json:"province,omitempty"`
	City         string   `json:"city,omitempty"`
	District     string   `json:"district,omitempty"`
	Rating       float64  `json:"rating,omitempty"`
	Available    bool     `json:"available,omitempty"`
	Lat          *float64 `json:"lat,omitempty"`
	Lng          *float64 `json:"lng,omitempty"`
	NextDates    []string `json:"next_dates,omitempty"`
}

// 储值流水类型。
const (
	StoredTxnRecharge = "recharge"
	StoredTxnBonus    = "bonus"
	StoredTxnConsume  = "consume"
	StoredTxnRefund   = "refund"
	StoredTxnWithdraw = "withdraw"
	StoredTxnAdjust   = "adjust"
)

var validStoredTxnTypes = map[string]bool{
	StoredTxnRecharge: true, StoredTxnBonus: true, StoredTxnConsume: true, StoredTxnRefund: true,
	StoredTxnWithdraw: true, StoredTxnAdjust: true,
}

// 储值卡状态。
const (
	StoredValueStatusActive   = "active"
	StoredValueStatusInactive = "inactive"
)

var validStoredValueStatuses = map[string]bool{
	StoredValueStatusActive: true, StoredValueStatusInactive: true,
}

func normalizeStoredValueStatus(raw string) (string, error) {
	status := strings.ToLower(strings.TrimSpace(raw))
	if !validStoredValueStatuses[status] {
		return "", newFoodErrorDetail(ErrParam, "status 仅支持 active/inactive")
	}
	return status, nil
}

// StoredValue 储值卡。
type StoredValue struct {
	ID           int64      `json:"id"`
	MerchantID   int64      `json:"merchant_id"`
	BranchID     *int64     `json:"branch_id,omitempty"`
	CardName     string     `json:"card_name"`
	Balance      float64    `json:"balance"`
	Principal    float64    `json:"principal"`
	Bonus        float64    `json:"bonus"`
	Currency     string     `json:"currency"`
	ExpireAt     *time.Time `json:"expire_at,omitempty"`
	Status       string     `json:"status"`
	Note         string     `json:"note"`
	Deleted      bool       `json:"deleted"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	MerchantName string     `json:"merchant_name,omitempty"`
	BranchName   string     `json:"branch_name,omitempty"`
}

// StoredValueTxn 储值流水。
type StoredValueTxn struct {
	ID           int64     `json:"id"`
	CardID       int64     `json:"card_id"`
	TxnType      string    `json:"txn_type"`
	Amount       float64   `json:"amount"`
	BalanceAfter float64   `json:"balance_after"`
	OccurredAt   time.Time `json:"occurred_at"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

// MerchantTag 优缺点/标签。
type MerchantTag struct {
	ID         int64  `json:"id"`
	MerchantID int64  `json:"merchant_id"`
	TagType    string `json:"tag_type"`
	Tag        string `json:"tag"`
	SortOrder  int    `json:"sort_order"`
}

// CalendarDay 低价日历中的一天。
type CalendarDay struct {
	Date        string  `json:"date"`
	Weekday     int     `json:"weekday"`
	OfferID     int64   `json:"offer_id,omitempty"`
	Title       string  `json:"title,omitempty"`
	Price       float64 `json:"price,omitempty"`
	MerchantID  int64   `json:"merchant_id,omitempty"`
	Merchant    string  `json:"merchant,omitempty"`
	Branch      string  `json:"branch,omitempty"`
	Platform    string  `json:"platform,omitempty"`
	Channel     string  `json:"channel,omitempty"`
	Available   bool    `json:"available"`
	EmptyReason string  `json:"empty_reason,omitempty"`
	// 基础日历信息（用于前端标注节假日/调休工作日）。
	DayType     string `json:"day_type,omitempty"`
	IsWorkday   bool   `json:"is_workday"`
	IsHoliday   bool   `json:"is_holiday"`
	HolidayName string `json:"holiday_name,omitempty"`
}

// PaginatedResp 分页响应。
type PaginatedResp[T any] struct {
	Items   []T  `json:"items"`
	HasMore bool `json:"has_more"`
	Total   int  `json:"total"`
}

// ---------- 请求 ----------

type ListMerchantsReq struct {
	Page           int    `form:"page"`
	PageSize       int    `form:"page_size"`
	Keyword        string `form:"keyword"`
	Province       string `form:"province"`
	City           string `form:"city"`
	District       string `form:"district"`
	IncludeDeleted bool   `form:"include_deleted"`
}

func (r *ListMerchantsReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}
func (r *ListMerchantsReq) Offset() int { return (r.Page - 1) * r.PageSize }

type CreateMerchantReq struct {
	Name           string   `json:"name" binding:"required"`
	Category       string   `json:"category"`
	Rating         *float64 `json:"rating"`
	Note           string   `json:"note"`
	AddressDefault string   `json:"address_default"`
	Status         string   `json:"status"`
	Pros           []string `json:"pros"`
	Cons           []string `json:"cons"`
}

type UpdateMerchantReq struct {
	Name           *string   `json:"name"`
	Category       *string   `json:"category"`
	Rating         *float64  `json:"rating"`
	Note           *string   `json:"note"`
	AddressDefault *string   `json:"address_default"`
	Status         *string   `json:"status"`
	Pros           *[]string `json:"pros"`
	Cons           *[]string `json:"cons"`
}

type ListMerchantTagsReq struct {
	MerchantID int64  `form:"merchant_id"`
	TagType    string `form:"tag_type"`
}

type CreateMerchantTagReq struct {
	MerchantID int64  `json:"merchant_id"`
	TagType    string `json:"tag_type"`
	Tag        string `json:"tag"`
	SortOrder  *int   `json:"sort_order"`
}

type UpdateMerchantTagReq struct {
	TagType   *string `json:"tag_type"`
	Tag       *string `json:"tag"`
	SortOrder *int    `json:"sort_order"`
}

type CreateBranchReq struct {
	MerchantID    int64          `json:"merchant_id" binding:"required"`
	Name          string         `json:"name" binding:"required"`
	Province      string         `json:"province"`
	City          string         `json:"city"`
	District      string         `json:"district"`
	Address       string         `json:"address"`
	Lat           *float64       `json:"lat"`
	Lng           *float64       `json:"lng"`
	Phone         string         `json:"phone"`
	BusinessHours map[string]any `json:"business_hours"`
	Note          string         `json:"note"`
	SortOrder     int            `json:"sort_order"`
}

type UpdateBranchReq struct {
	Name          *string         `json:"name"`
	Province      *string         `json:"province"`
	City          *string         `json:"city"`
	District      *string         `json:"district"`
	Address       *string         `json:"address"`
	Lat           *float64        `json:"lat"`
	Lng           *float64        `json:"lng"`
	Phone         *string         `json:"phone"`
	BusinessHours *map[string]any `json:"business_hours"`
	Note          *string         `json:"note"`
	SortOrder     *int            `json:"sort_order"`
}

type OfferRuleReq struct {
	Weekday   []int16  `json:"weekday"`
	DayPart   []string `json:"day_part"`
	DayScope  string   `json:"day_scope"`
	StartTime *string  `json:"start_time"`
	EndTime   *string  `json:"end_time"`
	ValidFrom *string  `json:"valid_from"`
	ValidTo   *string  `json:"valid_to"`
	Note      string   `json:"note"`
}

type CreateOfferReq struct {
	MerchantID    int64          `json:"merchant_id" binding:"required"`
	BranchID      *int64         `json:"branch_id"`
	Title         string         `json:"title" binding:"required"`
	Channel       string         `json:"channel"`
	Platform      string         `json:"platform"`
	Price         float64        `json:"price"`
	OriginalPrice float64        `json:"original_price"`
	PurchaseURL   string         `json:"purchase_url"`
	ValidFrom     *string        `json:"valid_from"`
	ValidTo       *string        `json:"valid_to"`
	Stock         *int           `json:"stock"`
	Status        string         `json:"status"`
	Note          string         `json:"note"`
	Rules         []OfferRuleReq `json:"rules"`
}

type UpdateOfferReq struct {
	BranchID      *int64          `json:"branch_id"`
	Title         *string         `json:"title"`
	Channel       *string         `json:"channel"`
	Platform      *string         `json:"platform"`
	Price         *float64        `json:"price"`
	OriginalPrice *float64        `json:"original_price"`
	PurchaseURL   *string         `json:"purchase_url"`
	ValidFrom     *string         `json:"valid_from"`
	ValidTo       *string         `json:"valid_to"`
	Stock         *int            `json:"stock"`
	Status        *string         `json:"status"`
	Note          *string         `json:"note"`
	Rules         *[]OfferRuleReq `json:"rules"`
}

type ListOffersReq struct {
	Page           int      `form:"page"`
	PageSize       int      `form:"page_size"`
	Keyword        string   `form:"keyword"`
	MerchantID     int64    `form:"merchant_id"`
	BranchID       int64    `form:"branch_id"`
	Channel        string   `form:"channel"`
	Platform       string   `form:"platform"`
	MinPrice       *float64 `form:"min_price"`
	MaxPrice       *float64 `form:"max_price"`
	Province       string   `form:"province"`
	City           string   `form:"city"`
	District       string   `form:"district"`
	AvailableOn    string   `form:"available_on"`
	DayPart        string   `form:"day_part"`
	Weekday        int      `form:"weekday"`
	IncludeDeleted bool     `form:"include_deleted"`
}

func (r *ListOffersReq) Normalize() {
	if r.Page < 1 {
		r.Page = 1
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		r.PageSize = 20
	}
}
func (r *ListOffersReq) Offset() int { return (r.Page - 1) * r.PageSize }

type RecommendationReq struct {
	Date     string `form:"date"`
	DayPart  string `form:"day_part"`
	Province string `form:"province"`
	City     string `form:"city"`
	District string `form:"district"`
	Limit    int    `form:"limit"`
}

type LowPriceCalendarReq struct {
	From     string `form:"from"`
	To       string `form:"to"`
	Channel  string `form:"channel"`
	Platform string `form:"platform"`
	Province string `form:"province"`
	City     string `form:"city"`
	District string `form:"district"`
}

type ListStoredValuesReq struct {
	MerchantID     int64  `form:"merchant_id"`
	Status         string `form:"status"`
	IncludeDeleted bool   `form:"include_deleted"`
}

type CreateStoredValueReq struct {
	MerchantID int64    `json:"merchant_id" binding:"required"`
	BranchID   *int64   `json:"branch_id"`
	CardName   string   `json:"card_name" binding:"required"`
	Balance    *float64 `json:"balance"`
	Principal  *float64 `json:"principal"`
	Bonus      *float64 `json:"bonus"`
	Currency   string   `json:"currency"`
	ExpireAt   *string  `json:"expire_at"`
	Status     string   `json:"status"`
	Note       string   `json:"note"`
}

type UpdateStoredValueReq struct {
	BranchID  *int64   `json:"branch_id"`
	CardName  *string  `json:"card_name"`
	Balance   *float64 `json:"balance"`
	Principal *float64 `json:"principal"`
	Bonus     *float64 `json:"bonus"`
	Currency  *string  `json:"currency"`
	ExpireAt  *string  `json:"expire_at"`
	Status    *string  `json:"status"`
	Note      *string  `json:"note"`
}

type CreateStoredValueTxnReq struct {
	TxnType    string  `json:"txn_type" binding:"required"`
	Amount     float64 `json:"amount"`
	OccurredAt *string `json:"occurred_at"`
	Note       string  `json:"note"`
}
