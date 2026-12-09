package client

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"testing"
)

func TestErrOperationFailed(t *testing.T) {
	t.Parallel()

	if got := ErrOperationFailed.Error(); got != "operation failed" {
		t.Errorf("ErrOperationFailed = %q, want %q", got, "operation failed")
	}

	wrapped := fmt.Errorf("wait: %w", ErrOperationFailed)
	if !errors.Is(wrapped, ErrOperationFailed) {
		t.Error("errors.Is must find ErrOperationFailed in a wrapped error")
	}
}

func TestAddIdempotencyKeyToHeaders(t *testing.T) {
	t.Parallel()

	t.Run("explicit key", func(t *testing.T) {
		t.Parallel()

		headers := make(http.Header)
		AddIdempotencyKeyToHeaders(headers, ptr("my-key"))

		if got := headers.Values("Idempotency-Key"); len(got) != 1 || got[0] != "my-key" {
			t.Errorf("Idempotency-Key = %v, want [my-key]", got)
		}
	})

	t.Run("empty explicit key is used as is", func(t *testing.T) {
		t.Parallel()

		headers := make(http.Header)
		AddIdempotencyKeyToHeaders(headers, ptr(""))

		got := headers.Values("Idempotency-Key")
		if len(got) != 1 || got[0] != "" {
			t.Errorf("Idempotency-Key = %q, want [\"\"]", got)
		}
	})

	t.Run("random key when nil", func(t *testing.T) {
		t.Parallel()

		format := regexp.MustCompile(`^[0-9a-f]{32}$`)

		first, second := make(http.Header), make(http.Header)
		AddIdempotencyKeyToHeaders(first, nil)
		AddIdempotencyKeyToHeaders(second, nil)

		for _, h := range []http.Header{first, second} {
			values := h.Values("Idempotency-Key")
			if len(values) != 1 || !format.MatchString(values[0]) {
				t.Errorf("Idempotency-Key = %v, want one 32-char hex value", values)
			}
		}
		if first.Get("Idempotency-Key") == second.Get("Idempotency-Key") {
			t.Error("random keys must differ between calls")
		}
	})

	t.Run("adds to existing header", func(t *testing.T) {
		t.Parallel()

		headers := http.Header{"X-Other": {"v"}}
		AddIdempotencyKeyToHeaders(headers, ptr("k"))

		if headers.Get("X-Other") != "v" || headers.Get("Idempotency-Key") != "k" {
			t.Errorf("headers = %v", headers)
		}
	})
}

func TestAddPaginationToURLValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		pageSize  *int
		pageToken *string
		want      string
	}{
		{name: "nothing", want: ""},
		{name: "page size only", pageSize: ptr(50), want: "page_size=50"},
		{name: "page token only", pageToken: ptr("abc"), want: "page_token=abc"},
		{name: "both", pageSize: ptr(10), pageToken: ptr("abc"), want: "page_size=10&page_token=abc"},
		{name: "zero page size is sent", pageSize: ptr(0), want: "page_size=0"},
		{name: "empty token is sent", pageToken: ptr(""), want: "page_token="},
		{name: "token is url-encoded", pageToken: ptr("a b&c=d"), want: "page_token=a+b%26c%3Dd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := make(url.Values)
			AddPaginationToURLValues(params, tt.pageSize, tt.pageToken)

			if got := params.Encode(); got != tt.want {
				t.Errorf("Encode() = %q, want %q", got, tt.want)
			}
		})
	}

	t.Run("overwrites existing values", func(t *testing.T) {
		t.Parallel()

		params := url.Values{"page_size": {"1"}}
		AddPaginationToURLValues(params, ptr(2), nil)

		if got := params["page_size"]; len(got) != 1 || got[0] != "2" {
			t.Errorf("page_size = %v, want [2]", got)
		}
	})
}

func TestAddOperationsFilterToURLValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		status       *string
		resourceType *string
		want         string
	}{
		{name: "nothing", want: ""},
		{name: "status only", status: ptr("SUCCESS"), want: "status=SUCCESS"},
		{name: "resource type only", resourceType: ptr("vm"), want: "resource_type=vm"},
		{name: "both", status: ptr("FAILED"), resourceType: ptr("vm"), want: "resource_type=vm&status=FAILED"},
		{name: "empty values are sent", status: ptr(""), resourceType: ptr(""), want: "resource_type=&status="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			params := make(url.Values)
			AddOperationsFilterToURLValues(params, tt.status, tt.resourceType)

			if got := params.Encode(); got != tt.want {
				t.Errorf("Encode() = %q, want %q", got, tt.want)
			}
		})
	}
}
