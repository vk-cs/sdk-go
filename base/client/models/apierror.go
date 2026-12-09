package models

import (
	"fmt"
)

type Code string

const (
	CodeInternal           Code = "INTERNAL"
	CodeFailedPrecondition Code = "FAILED_PRECONDITION"
	CodeUnavailable        Code = "UNAVAILABLE"
	CodeDeadlineExceeded   Code = "DEADLINE_EXCEEDED"
	CodeResourceExhausted  Code = "RESOURCE_EXHAUSTED"
	CodeInvalidArgument    Code = "INVALID_ARGUMENT"
	CodeUnauthenticated    Code = "UNAUTHENTICATED"
	CodePermissionDenied   Code = "PERMISSION_DENIED"
	CodeNotFound           Code = "NOT_FOUND"
	CodeConflict           Code = "CONFLICT"
	CodeNotImplemented     Code = "NOT_IMPLEMENTED"
	CodeMethodNotAllowed   Code = "METHOD_NOT_ALLOWED"
	CodeUnsupportedMedia   Code = "UNSUPPORTED_MEDIA_TYPE"
)

type FieldIssue struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

type CloudAPIError struct {
	Code      Code         `json:"code"`
	Message   string       `json:"message"`
	Status    int          `json:"status"`
	Reason    string       `json:"reason,omitempty"`
	Target    string       `json:"target,omitempty"`
	TraceID   string       `json:"trace_id"`
	Retryable bool         `json:"retryable"`
	Details   []FieldIssue `json:"details,omitempty"`
}

func (e *CloudAPIError) Error() string {
	return fmt.Sprintf("status: %d, code: %s, message: %s, trace_id: %s", e.Status, e.Code, e.Message, e.TraceID)
}
