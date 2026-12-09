package models_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/vk-cs/sdk-go/base/client/models"
)

func TestCode_Values(t *testing.T) {
	t.Parallel()

	// Values must match the codes returned by API Gateway
	tests := map[models.Code]string{
		models.CodeInternal:           "INTERNAL",
		models.CodeFailedPrecondition: "FAILED_PRECONDITION",
		models.CodeUnavailable:        "UNAVAILABLE",
		models.CodeDeadlineExceeded:   "DEADLINE_EXCEEDED",
		models.CodeResourceExhausted:  "RESOURCE_EXHAUSTED",
		models.CodeInvalidArgument:    "INVALID_ARGUMENT",
		models.CodeUnauthenticated:    "UNAUTHENTICATED",
		models.CodePermissionDenied:   "PERMISSION_DENIED",
		models.CodeNotFound:           "NOT_FOUND",
		models.CodeConflict:           "CONFLICT",
		models.CodeNotImplemented:     "NOT_IMPLEMENTED",
		models.CodeMethodNotAllowed:   "METHOD_NOT_ALLOWED",
		models.CodeUnsupportedMedia:   "UNSUPPORTED_MEDIA_TYPE",
	}

	for code, want := range tests {
		if string(code) != want {
			t.Errorf("code %q, want %q", code, want)
		}
	}
}

func TestCloudAPIError_Error(t *testing.T) {
	t.Parallel()

	err := &models.CloudAPIError{
		Code:    models.CodeNotFound,
		Message: "vm not found",
		Status:  404,
		TraceID: "trace-1",
	}

	want := "status: 404, code: NOT_FOUND, message: vm not found, trace_id: trace-1"
	if got := err.Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestCloudAPIError_Error_Zero(t *testing.T) {
	t.Parallel()

	want := "status: 0, code: , message: , trace_id: "
	if got := (&models.CloudAPIError{}).Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestCloudAPIError_ImplementsError(t *testing.T) {
	t.Parallel()

	var err error = &models.CloudAPIError{Code: models.CodeInternal, Status: 500}
	wrapped := errors.Join(errors.New("outer"), err)

	target, ok := errors.AsType[*models.CloudAPIError](wrapped)
	if !ok {
		t.Fatal("errors.AsType failed to find *CloudAPIError")
	}
	if target.Code != models.CodeInternal {
		t.Errorf("Code = %q, want %q", target.Code, models.CodeInternal)
	}
}

func TestCloudAPIError_UnmarshalGatewayPayload(t *testing.T) {
	t.Parallel()

	// API Gateway response format (pkg/apierror)
	const payload = `{
		"code": "INVALID_ARGUMENT",
		"message": "Request validation failed: name (REQUIRED)",
		"status": 400,
		"reason": "validation",
		"target": "vm",
		"trace_id": "0af7651916cd43dd8448eb211c80319c",
		"retryable": false,
		"details": [
			{"field": "name", "issue": "REQUIRED", "message": "ignored by the SDK"},
			{"field": "size", "issue": "INVALID_VALUE"}
		]
	}`

	var got models.CloudAPIError
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	want := models.CloudAPIError{
		Code:      models.CodeInvalidArgument,
		Message:   "Request validation failed: name (REQUIRED)",
		Status:    400,
		Reason:    "validation",
		Target:    "vm",
		TraceID:   "0af7651916cd43dd8448eb211c80319c",
		Retryable: false,
		Details: []models.FieldIssue{
			{Field: "name", Issue: "REQUIRED"},
			{Field: "size", Issue: "INVALID_VALUE"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %+v, want %+v", got, want)
	}
}

func TestCloudAPIError_Marshal(t *testing.T) {
	t.Parallel()

	t.Run("omits optional fields", func(t *testing.T) {
		t.Parallel()

		raw, err := json.Marshal(models.CloudAPIError{Code: models.CodeInternal, Status: 500})
		if err != nil {
			t.Fatal(err)
		}

		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}

		for _, key := range []string{"reason", "target", "details"} {
			if _, ok := m[key]; ok {
				t.Errorf("key %q must be omitted, got %s", key, raw)
			}
		}
		for _, key := range []string{"code", "message", "status", "trace_id", "retryable"} {
			if _, ok := m[key]; !ok {
				t.Errorf("key %q must be present, got %s", key, raw)
			}
		}
	})

	t.Run("round trip", func(t *testing.T) {
		t.Parallel()

		orig := models.CloudAPIError{
			Code:      models.CodeUnavailable,
			Message:   "try later",
			Status:    502,
			Reason:    "upstream",
			Target:    "vm",
			TraceID:   "trace",
			Retryable: true,
			Details:   []models.FieldIssue{{Field: "f", Issue: "i"}},
		}

		raw, err := json.Marshal(orig)
		if err != nil {
			t.Fatal(err)
		}

		var got models.CloudAPIError
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, orig) {
			t.Errorf("got = %+v, want %+v (json: %s)", got, orig, raw)
		}
	})
}

func TestParseCloudAPIError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want *models.CloudAPIError
	}{
		{
			name: "valid envelope",
			body: `{"error":{"code":"NOT_FOUND","message":"nope","status":404,"trace_id":"t1","retryable":false}}`,
			want: &models.CloudAPIError{Code: models.CodeNotFound, Message: "nope", Status: 404, TraceID: "t1"},
		},
		{
			name: "retryable error with details",
			body: `{"error":{"code":"UNAVAILABLE","status":502,"retryable":true,"details":[{"field":"a","issue":"b"}]}}`,
			want: &models.CloudAPIError{
				Code:      models.CodeUnavailable,
				Status:    502,
				Retryable: true,
				Details:   []models.FieldIssue{{Field: "a", Issue: "b"}},
			},
		},
		{name: "no error key", body: `{"foo":"bar"}`, want: nil},
		{name: "null error", body: `{"error":null}`, want: nil},
		{name: "empty object", body: `{}`, want: nil},
		{name: "empty body", body: ``, want: nil},
		{name: "invalid json", body: `<html>Bad Gateway</html>`, want: nil},
		{name: "truncated json", body: `{"error":{"code":"INTERNAL"`, want: nil},
		{name: "error has wrong type", body: `{"error":"just a string"}`, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := models.ParseCloudAPIError(strings.NewReader(tt.body))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseCloudAPIError() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestIsRetryable(t *testing.T) {
	t.Parallel()

	var typedNil *models.CloudAPIError

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "api error retryable", err: &models.CloudAPIError{Retryable: true}, want: true},
		{name: "api error not retryable", err: &models.CloudAPIError{Retryable: false}, want: false},
		{
			name: "wrapped retryable api error",
			err:  errors.Join(errors.New("ctx"), &models.CloudAPIError{Retryable: true}),
			want: true,
		},
		{
			name: "wrapped non-retryable api error",
			err:  errors.Join(errors.New("ctx"), &models.CloudAPIError{Retryable: false}),
			want: false,
		},
		{name: "non api error is retryable", err: errors.New("network down"), want: true},
		{name: "nil error is retryable", err: nil, want: true},
		{name: "typed nil api error is retryable", err: typedNil, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := models.IsRetryable(tt.err); got != tt.want {
				t.Errorf("IsRetryable() = %v, want %v", got, tt.want)
			}
		})
	}
}
