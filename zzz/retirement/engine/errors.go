package engine

import "fmt"

const (
	CodeInvalidInput       = "retirement.invalid_input"
	CodeInvalidDate        = "retirement.invalid_date"
	CodeStageOverlap       = "retirement.stage_overlap"
	CodeInvalidRate        = "retirement.invalid_rate"
	CodeInvalidAmount      = "retirement.invalid_amount"
	CodeInvalidCorrelation = "retirement.invalid_correlation"
	CodeMissingData        = "retirement.missing_data"
	CodeSimulationFailed   = "retirement.simulation_failed"
)

type Error struct {
	Code    string
	Message string
	Detail  string
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s: %s", e.Code, e.Message, e.Detail)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func newErr(code, msg, detail string) *Error {
	return &Error{Code: code, Message: msg, Detail: detail}
}
