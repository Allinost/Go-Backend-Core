package observability

import "fmt"

const (
	ErrInvalidParams = "invalid_params"
)

type ObservabilityError struct {
	Code    string
	Message string
}

func (e *ObservabilityError) Error() string { return e.Message }

func newErr(code, message string) *ObservabilityError {
	return &ObservabilityError{Code: code, Message: message}
}

func newErrDetail(code, format string, args ...any) *ObservabilityError {
	if len(args) == 0 {
		return &ObservabilityError{Code: code, Message: format}
	}
	return &ObservabilityError{Code: code, Message: fmt.Sprintf(format, args...)}
}
