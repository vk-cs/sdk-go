package models_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/vk-cs/sdk-go/base/client/models"
)

type vmResult struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestOperationStatus_Terminal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status models.OperationStatus
		want   bool
	}{
		{models.OperationStatusUnknown, false},
		{models.OperationStatusPending, false},
		{models.OperationStatusInProgress, false},
		{models.OperationStatusCancelling, false},
		{models.OperationStatusSuccess, true},
		{models.OperationStatusFailed, true},
		{models.OperationStatusCancelled, true},
		{models.OperationStatusPartiallyFailed, true},
		{models.OperationStatus("SOMETHING_NEW"), false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			t.Parallel()

			if got := tt.status.Terminal(); got != tt.want {
				t.Errorf("%q.Terminal() = %v, want %v", tt.status, got, tt.want)
			}
		})
	}
}

func TestOperation_ConstValues(t *testing.T) {
	t.Parallel()

	// Values must match those returned by API Gateway
	types := map[models.OperationType]string{
		models.OperationTypeCreate: "CREATE",
		models.OperationTypeUpdate: "UPDATE",
		models.OperationTypeDelete: "DELETE",
		models.OperationTypeAction: "ACTION",
	}
	for got, want := range types {
		if string(got) != want {
			t.Errorf("operation type %q, want %q", got, want)
		}
	}

	statuses := map[models.OperationStatus]string{
		models.OperationStatusUnknown:         "",
		models.OperationStatusPending:         "PENDING",
		models.OperationStatusInProgress:      "IN_PROGRESS",
		models.OperationStatusSuccess:         "SUCCESS",
		models.OperationStatusFailed:          "FAILED",
		models.OperationStatusCancelling:      "CANCELLING",
		models.OperationStatusCancelled:       "CANCELLED",
		models.OperationStatusPartiallyFailed: "PARTIALLY_FAILED",
	}
	for got, want := range statuses {
		if string(got) != want {
			t.Errorf("operation status %q, want %q", got, want)
		}
	}
}

func TestOperation_Unmarshal(t *testing.T) {
	t.Parallel()

	t.Run("full operation", func(t *testing.T) {
		t.Parallel()

		const payload = `{
			"operation_id": "op-1",
			"type": "CREATE",
			"resource_type": "vm",
			"resource_id": "vm-1",
			"status": "SUCCESS",
			"trace_id": "trace-1",
			"progress": {"percent": 100},
			"result": {"id": "vm-1", "name": "my-vm"}
		}`

		var got models.Operation[vmResult]
		if err := json.Unmarshal([]byte(payload), &got); err != nil {
			t.Fatalf("Unmarshal() error = %v", err)
		}

		if got.OperationID != "op-1" || got.Type != models.OperationTypeCreate ||
			got.ResourceType != "vm" || got.ResourceID != "vm-1" ||
			got.Status != models.OperationStatusSuccess || got.TraceID != "trace-1" {
			t.Errorf("unexpected operation: %+v", got)
		}
		if string(got.Progress) != `{"percent": 100}` {
			t.Errorf("Progress = %s", got.Progress)
		}
		if got.Result == nil || *got.Result != (vmResult{ID: "vm-1", Name: "my-vm"}) {
			t.Errorf("Result = %+v", got.Result)
		}
		if got.Error != nil {
			t.Errorf("Error = %+v, want nil", got.Error)
		}
	})

	t.Run("failed operation with error", func(t *testing.T) {
		t.Parallel()

		const payload = `{
			"operation_id": "op-2",
			"status": "FAILED",
			"error": {"code": "INTERNAL", "message": "boom", "status": 500, "trace_id": "t", "retryable": true}
		}`

		var got models.Operation[vmResult]
		if err := json.Unmarshal([]byte(payload), &got); err != nil {
			t.Fatalf("Unmarshal() error = %v", err)
		}

		want := &models.CloudAPIError{
			Code: models.CodeInternal, Message: "boom", Status: 500, TraceID: "t", Retryable: true,
		}
		if !reflect.DeepEqual(got.Error, want) {
			t.Errorf("Error = %+v, want %+v", got.Error, want)
		}
		if got.Result != nil {
			t.Errorf("Result = %+v, want nil", got.Result)
		}
	})

	t.Run("minimal operation has unknown status", func(t *testing.T) {
		t.Parallel()

		var got models.Operation[vmResult]
		if err := json.Unmarshal([]byte(`{}`), &got); err != nil {
			t.Fatalf("Unmarshal() error = %v", err)
		}
		if got.Status != models.OperationStatusUnknown {
			t.Errorf("Status = %q, want unknown", got.Status)
		}
	})

	t.Run("result type mismatch", func(t *testing.T) {
		t.Parallel()

		var got models.Operation[vmResult]
		if err := json.Unmarshal([]byte(`{"result": "not an object"}`), &got); err == nil {
			t.Error("Unmarshal() error = nil, want type mismatch error")
		}
	})
}

func TestOperation_Marshal_OmitsEmpty(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(models.Operation[vmResult]{OperationID: "op-1"})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(raw), `{"operation_id":"op-1"}`; got != want {
		t.Errorf("Marshal() = %s, want %s", got, want)
	}
}

func TestOperationsList_Unmarshal(t *testing.T) {
	t.Parallel()

	const payload = `{
		"items": [
			{"operation_id": "op-1", "status": "PENDING"},
			{"operation_id": "op-2", "status": "SUCCESS", "result": {"id": "vm-2", "name": "n"}}
		],
		"next_page_token": "token-2"
	}`

	var got models.OperationsList[vmResult]
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if len(got.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(got.Items))
	}
	if got.Items[0].OperationID != "op-1" || got.Items[0].Status != models.OperationStatusPending {
		t.Errorf("Items[0] = %+v", got.Items[0])
	}
	if got.Items[1].Result == nil || got.Items[1].Result.ID != "vm-2" {
		t.Errorf("Items[1] = %+v", got.Items[1])
	}
	if got.NextPageToken != "token-2" {
		t.Errorf("NextPageToken = %q, want token-2", got.NextPageToken)
	}
}

func TestOperationsList_Marshal_OmitsEmptyToken(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(models.OperationsList[vmResult]{Items: []models.Operation[vmResult]{}})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(raw), `{"items":[]}`; got != want {
		t.Errorf("Marshal() = %s, want %s", got, want)
	}
}
