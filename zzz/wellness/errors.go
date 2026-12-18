package wellness

import "fmt"

const (
	ErrInvalidParams    = "wellness.invalid_params"
	ErrInvalidAmount    = "wellness.invalid_amount"
	ErrInvalidDate      = "wellness.invalid_date"
	ErrInvalidRate      = "wellness.invalid_rate"
	ErrProfileNotFound  = "wellness.profile_not_found"
	ErrProfileForbidden = "wellness.profile_forbidden"
	ErrBudgetNotFound   = "wellness.budget_not_found"
	ErrScenarioNotFound = "wellness.scenario_not_found"
	ErrSubjectNotFound  = "wellness.subject_not_found"
	ErrSubjectForbidden = "wellness.subject_forbidden"
)

// WellnessError 业务错误，包含稳定错误码与用户提示。
type WellnessError struct {
	Code    string
	Message string
}

func (e *WellnessError) Error() string { return e.Message }

func newErr(code, message string) *WellnessError {
	return &WellnessError{Code: code, Message: message}
}

func newErrDetail(code, format string, args ...any) *WellnessError {
	if len(args) == 0 {
		return &WellnessError{Code: code, Message: format}
	}
	return &WellnessError{Code: code, Message: fmt.Sprintf(format, args...)}
}
