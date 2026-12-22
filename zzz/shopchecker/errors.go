package shopchecker

import "fmt"

const (
	ErrProductNotFound     = 30001
	ErrPriceRecordNotFound = 30002
	ErrNotifLogNotFound    = 30003

	ErrInvalidURL      = 30100
	ErrInvalidPlatform = 30101
	ErrInvalidInterval = 30102
	ErrInvalidCronExpr = 30103

	ErrFetchFailed          = 30200
	ErrProductFieldsInvalid = 30104
	ErrInvalidTimeRange     = 30105
)

var errMsgs = map[int]string{
	ErrProductFieldsInvalid: "商品字段不合法",
	ErrProductNotFound:      "商品不存在",
	ErrPriceRecordNotFound:  "价格记录不存在",
	ErrNotifLogNotFound:     "通知记录不存在",
	ErrInvalidURL:           "无效的商品 URL",
	ErrInvalidPlatform:      "不支持的平台",
	ErrInvalidInterval:      "无效的检查间隔",
	ErrInvalidCronExpr:      "无效的 Cron 表达式",
	ErrFetchFailed:          "价格抓取失败",
	ErrInvalidTimeRange:     "无效的时间范围参数，start/end 需为 RFC3339 且 start 不晚于 end",
}

type ShopCheckerError struct {
	Code    int
	Message string
}

func (e *ShopCheckerError) Error() string {
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func NewShopCheckerError(code int, args ...any) *ShopCheckerError {
	msg := errMsgs[code]
	if len(args) > 0 {
		msg = fmt.Sprintf(msg, args...)
	}
	return &ShopCheckerError{Code: code, Message: msg}
}
