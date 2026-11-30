package asset

import "fmt"

const (
	ErrParam            = 44001
	ErrCategoryNotFound = 44002
	ErrAccountNotFound  = 44003
	ErrItemNotFound     = 44004
	ErrLedgerNotFound   = 44005
	ErrInvalidType      = 44006
	ErrInvalidAmount    = 44007
	ErrInvalidDate      = 44008
)

var errMessages = map[int]string{
	ErrParam:            "参数错误",
	ErrCategoryNotFound: "资产分类不存在",
	ErrAccountNotFound:  "资产账户不存在",
	ErrItemNotFound:     "资产条目不存在",
	ErrLedgerNotFound:   "资产流水不存在",
	ErrInvalidType:      "类型非法",
	ErrInvalidAmount:    "金额非法",
	ErrInvalidDate:      "日期格式应为 YYYY-MM-DD",
}

type AssetError struct {
	Code   int
	Detail string
}

func (e *AssetError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("[%d] %s: %s", e.Code, errMessages[e.Code], e.Detail)
	}
	return fmt.Sprintf("[%d] %s", e.Code, errMessages[e.Code])
}
func (e *AssetError) Message() string { return errMessages[e.Code] }

func newErr(code int) *AssetError { return &AssetError{Code: code} }
func newErrDetail(code int, detail string) *AssetError {
	return &AssetError{Code: code, Detail: detail}
}
