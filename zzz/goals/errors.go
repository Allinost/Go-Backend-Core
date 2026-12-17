package goals

import "fmt"

const (
	ErrInvalidParams      = "invalid_params"
	ErrInvalidAmount      = "invalid_amount"
	ErrInvalidDate        = "invalid_date"
	ErrInvalidCurrency    = "invalid_currency"
	ErrInvalidReturn      = "invalid_return"
	ErrInvalidStatus      = "invalid_status"
	ErrInvalidAccountKind = "invalid_account_kind"
	ErrInvalidShare       = "invalid_share"
	ErrGoalNotFound       = "goal_not_found"
	ErrGoalForbidden      = "goal_forbidden"
	ErrSubjectNotFound    = "subject_not_found"
	ErrAccountNotFound    = "account_not_found"
	ErrDuplicateShare     = "duplicate_share"
	ErrShareExceeded      = "share_exceeded"
)

// GoalError 业务错误，包含稳定错误码与用户提示。
type GoalError struct {
	Code    string
	Message string
}

func (e *GoalError) Error() string { return e.Message }

func newErr(code, message string) *GoalError {
	return &GoalError{Code: code, Message: message}
}

func newErrDetail(code, format string, args ...any) *GoalError {
	if len(args) == 0 {
		return &GoalError{Code: code, Message: format}
	}
	return &GoalError{Code: code, Message: fmt.Sprintf(format, args...)}
}
