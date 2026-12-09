package models

import (
	"encoding/json"
)

type OperationType string

const (
	OperationTypeCreate OperationType = "CREATE"
	OperationTypeUpdate OperationType = "UPDATE"
	OperationTypeDelete OperationType = "DELETE"
	OperationTypeAction OperationType = "ACTION"
)

type OperationStatus string

const (
	OperationStatusUnknown    OperationStatus = ""
	OperationStatusPending    OperationStatus = "PENDING"
	OperationStatusInProgress OperationStatus = "IN_PROGRESS"
	OperationStatusSuccess    OperationStatus = "SUCCESS"
	OperationStatusFailed     OperationStatus = "FAILED"
	OperationStatusCancelling OperationStatus = "CANCELLING"
	OperationStatusCancelled  OperationStatus = "CANCELLED"
	// OperationStatusPartiallyFailed - action over a collection completed partially:
	// Result - what was done, Error.Details - what was not done
	OperationStatusPartiallyFailed OperationStatus = "PARTIALLY_FAILED"
)

func (s OperationStatus) Terminal() bool {
	switch s {
	case OperationStatusSuccess, OperationStatusFailed, OperationStatusCancelled, OperationStatusPartiallyFailed:
		return true
	default:
		return false
	}
}

type Operation[RESULT any] struct {
	OperationID  string          `json:"operation_id,omitempty"`
	Type         OperationType   `json:"type,omitempty"`
	Action       string          `json:"action,omitempty"`
	ResourceType string          `json:"resource_type,omitempty"`
	ResourceID   string          `json:"resource_id,omitempty"`
	Status       OperationStatus `json:"status,omitempty"`
	TraceID      string          `json:"trace_id,omitempty"`
	Progress     json.RawMessage `json:"progress,omitempty"`
	Result       *RESULT         `json:"result,omitempty"`
	Error        *CloudAPIError  `json:"error,omitempty"`
}

type OperationsList[RESULT any] struct {
	Items         []Operation[RESULT] `json:"items"`
	NextPageToken string              `json:"next_page_token,omitempty"`
}
