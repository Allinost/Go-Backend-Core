package food

import "fmt"

// 错误码段：43xxx（美食管理）
const (
	ErrParam               = 43001
	ErrMerchantNotFound    = 43002
	ErrBranchNotFound      = 43003
	ErrOfferNotFound       = 43004
	ErrInvalidChannel      = 43005
	ErrInvalidDayPart      = 43006
	ErrInvalidDayScope     = 43007
	ErrInvalidRuleTime     = 43008
	ErrInvalidPrice        = 43009
	ErrInvalidRating       = 43010
	ErrMerchantRequired    = 43011
	ErrBranchMismatch      = 43012
	ErrStoredValueNotFound = 43013
	ErrUtensilNotFound     = 43014
	ErrUtensilFuncNotFound = 43015
	ErrItemNotFound        = 43016
	ErrCategoryNotFound    = 43017
	ErrHistoryNotFound     = 43018
	ErrMerchantTagNotFound = 43019
)

var foodErrMessages = map[int]string{
	ErrParam:               "参数错误",
	ErrMerchantNotFound:    "店铺不存在",
	ErrBranchNotFound:      "分店不存在",
	ErrOfferNotFound:       "优惠不存在",
	ErrInvalidChannel:      "渠道非法（groupbuy/delivery/dinein）",
	ErrInvalidDayPart:      "餐段非法（breakfast/lunch/dinner/late_night）",
	ErrInvalidDayScope:     "可用日范围非法（any/workday/weekend/holiday）",
	ErrInvalidRuleTime:     "时间格式应为 HH:MM 或 HH:MM:SS",
	ErrInvalidPrice:        "价格不能为负数",
	ErrInvalidRating:       "评分必须在 0-5 之间",
	ErrMerchantRequired:    "店铺不能为空",
	ErrBranchMismatch:      "分店不属于该店铺",
	ErrStoredValueNotFound: "储值卡不存在",
	ErrUtensilNotFound:     "厨具不存在",
	ErrUtensilFuncNotFound: "厨具功能不存在",
	ErrItemNotFound:        "食材/调料不存在",
	ErrCategoryNotFound:    "分类不存在",
	ErrHistoryNotFound:     "美食历史记录不存在",
	ErrMerchantTagNotFound: "店铺标签不存在",
}

// FoodError 美食模块业务错误。
type FoodError struct {
	Code   int
	Detail string
}

func (e *FoodError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("[%d] %s: %s", e.Code, foodErrMessages[e.Code], e.Detail)
	}
	return fmt.Sprintf("[%d] %s", e.Code, foodErrMessages[e.Code])
}

func newFoodError(code int) *FoodError { return &FoodError{Code: code} }

func newFoodErrorDetail(code int, detail string) *FoodError {
	return &FoodError{Code: code, Detail: detail}
}

// Message 返回用户可见文案。
func (e *FoodError) Message() string { return foodErrMessages[e.Code] }
