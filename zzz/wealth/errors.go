package wealth

import "fmt"

const (
	ErrInvalidParams = "invalid_params"
)

type WealthError struct {
	Code    string
	Message string
}

func (e *WealthError) Error() string { return e.Message }

func newErr(code, message string) *WealthError {
	return &WealthError{Code: code, Message: message}
}

func newErrDetail(code, format string, args ...any) *WealthError {
	if len(args) == 0 {
		return &WealthError{Code: code, Message: format}
	}
	return &WealthError{Code: code, Message: fmt.Sprintf(format, args...)}
}
