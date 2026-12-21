package errors

import (
	"net/http"

	"github.com/Allinost/go-backend-core/pkg/apierror"
)

const (
	CodeSuccess    = apierror.CodeSuccess
	CodeUnknown    = apierror.CodeUnknown
	CodeSystemErr  = apierror.CodeSystemErr
	CodeParamErr   = apierror.CodeParamErr
	CodeNotFound   = apierror.CodeNotFound
	CodeUnauth     = apierror.CodeUnauth
	CodeForbidden  = apierror.CodeForbidden
	CodeRateLimit  = apierror.CodeRateLimit
	CodeConflict   = apierror.CodeConflict
	CodeTimeout    = apierror.CodeTimeout
	CodeBadGateway = apierror.CodeBadGateway
)

// 错误码 → HTTP 状态码映射
var codeHTTPStatus = map[int]int{
	CodeSuccess:    http.StatusOK,
	CodeUnknown:    http.StatusInternalServerError,
	CodeSystemErr:  http.StatusInternalServerError,
	CodeParamErr:   http.StatusBadRequest,
	CodeNotFound:   http.StatusNotFound,
	CodeUnauth:     http.StatusUnauthorized,
	CodeForbidden:  http.StatusForbidden,
	CodeRateLimit:  http.StatusTooManyRequests,
	CodeConflict:   http.StatusConflict,
	CodeTimeout:    http.StatusGatewayTimeout,
	CodeBadGateway: http.StatusBadGateway,
}

// CodeMsg 获取错误码对应的默认提示文案（委托到公开 API）
func CodeMsg(code int) string {
	return apierror.CodeMsg(code)
}

// CodeHTTPStatus 获取错误码对应的 HTTP 状态码
func CodeHTTPStatus(code int) int {
	if status, ok := codeHTTPStatus[code]; ok {
		return status
	}
	return moduleCodeHTTPStatus(code)
}

// moduleCodeHTTPStatus 模块业务码段到 HTTP 状态码的映射（未登记业务码默认 500）。
func moduleCodeHTTPStatus(code int) int {
	switch {
	// goodser：20001-29999
	case code >= 20001 && code <= 20007:
		return http.StatusNotFound
	case code == 20103 || code == 20104 || code == 20105,
		code == 20200 || code == 20201 || code == 20202 || code == 20204 || code == 20205 || code == 20206,
		code == 20212 || code == 20224 || code == 20227:
		return http.StatusConflict
	case code >= 20100 && code <= 20227:
		return http.StatusBadRequest
	case code == 20301 || code == 20310 || code == 20316 || code == 20320 || code == 20324:
		return http.StatusNotFound
	case code >= 20300 && code <= 20324:
		return http.StatusBadRequest

	// shopchecker：30001-39999
	case code >= 30001 && code <= 30003:
		return http.StatusNotFound
	case code >= 30100 && code <= 30103:
		return http.StatusBadRequest
	case code == 30200:
		return http.StatusBadGateway

	// login3rd：1001-1099（不与系统码 1000-1008 冲突）
	case code == 1009 || code == 1010 || code == 1011:
		return http.StatusNotFound
	case code == 1001 || code == 1002:
		return http.StatusNotFound
	case code == 1003:
		return http.StatusForbidden
	case code == 1004:
		return http.StatusUnauthorized
	case code == 1005 || code == 1015:
		return http.StatusBadRequest
	case code == 1006 || code == 1007 || code == 1008 || code == 1012:
		return http.StatusBadGateway
	case code == 1013 || code == 1014:
		return http.StatusInternalServerError

	// developmentManager V3 PM：46601-46699
	case code == 46601 || code == 46602 || code == 46603,
		code >= 46630 && code <= 46638:
		return http.StatusNotFound
	case code == 46613 || code == 46614 || code == 46615 || code == 46623,
		code == 46650 || code == 46651 || code == 46652:
		return http.StatusConflict
	case (code >= 46610 && code <= 46622) || (code >= 46660 && code <= 46668):
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}
