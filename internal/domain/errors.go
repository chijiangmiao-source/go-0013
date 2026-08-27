package domain

import "fmt"

type ErrorClass string

const (
	ClassRetryable   ErrorClass = "RETRYABLE"
	ClassNeedsData   ErrorClass = "NEEDS_DATA"
	ClassConcurrency ErrorClass = "CONCURRENCY"
	ClassFatalInput  ErrorClass = "FATAL_INPUT"
)

const (
	CodeDataIncomplete       = "E_DATA_INCOMPLETE"
	CodeClockRollback        = "E_CLOCK_ROLLBACK"
	CodeProfileNoCoverage    = "E_PROFILE_NO_COVERAGE"
	CodeProfileDepthShort    = "E_PROFILE_DEPTH_SHORT"
	CodeProfileTie           = "E_PROFILE_TIE"
	CodeStateTransition      = "E_STATE_TRANSITION"
	CodeVersionStale         = "E_VERSION_STALE"
	CodeIdempotencyConflict  = "E_IDEMPOTENCY_CONFLICT"
	CodeLineClosed           = "E_LINE_CLOSED"
	CodeSealedImmutable      = "E_SEALED_IMMUTABLE"
	CodeJobAlreadyActive     = "E_JOB_ALREADY_ACTIVE"
	CodeJobAlreadyFinished   = "E_JOB_ALREADY_FINISHED"
	CodeInvalidObservation   = "E_INVALID_OBSERVATION"
	CodeInvalidProfile       = "E_INVALID_PROFILE"
	CodeInvalidCorrection    = "E_INVALID_CORRECTION"
	CodeQueueSaturated       = "E_QUEUE_SATURATED"
	CodeManifestHashMismatch = "E_MANIFEST_HASH_MISMATCH"
)

type AppError struct {
	Code      string         `json:"code"`
	Class     ErrorClass     `json:"class"`
	Retryable bool           `json:"retryable"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewError(code string, class ErrorClass, retryable bool, message string, details map[string]any) *AppError {
	return &AppError{Code: code, Class: class, Retryable: retryable, Message: message, Details: details}
}

func ErrorCode(err error) string {
	if app, ok := err.(*AppError); ok {
		return app.Code
	}
	return ""
}
