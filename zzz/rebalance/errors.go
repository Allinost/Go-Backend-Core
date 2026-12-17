package rebalance

import "fmt"

const (
	ErrInvalidParams    = "invalid_params"
	ErrInvalidAmount    = "invalid_amount"
	ErrInvalidCurrency  = "invalid_currency"
	ErrInvalidStatus    = "invalid_status"
	ErrInvalidTarget    = "invalid_target"
	ErrTargetSum        = "target_sum"
	ErrDuplicateTarget  = "duplicate_target"
	ErrProfileNotFound  = "profile_not_found"
	ErrProfileForbidden = "profile_forbidden"
	ErrSubjectNotFound  = "subject_not_found"
	ErrDraftNotFound    = "draft_not_found"
	ErrInvalidDate      = "invalid_date"
)

type RebalanceError struct {
	Code    string
	Message string
}

func (e *RebalanceError) Error() string { return e.Message }

func newErr(code, message string) *RebalanceError {
	return &RebalanceError{Code: code, Message: message}
}

func newErrDetail(code, format string, args ...any) *RebalanceError {
	if len(args) == 0 {
		return &RebalanceError{Code: code, Message: format}
	}
	return &RebalanceError{Code: code, Message: fmt.Sprintf(format, args...)}
}
