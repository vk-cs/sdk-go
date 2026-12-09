package options_test

import (
	"testing"

	"github.com/vk-cs/sdk-go/base/client/options"
)

func TestGetOperationOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.GetOperationOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		if (&options.GetOperationOptions{}).GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		if got := (&options.GetOperationOptions{Options: base}).GetOptions(); got != base {
			t.Error("GetOptions() returned unexpected value")
		}
	})
}

func TestListOperationsOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.ListOperationsOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetPageSize() != nil {
			t.Error("GetPageSize() != nil")
		}
		if o.GetPageToken() != nil {
			t.Error("GetPageToken() != nil")
		}
		if o.GetStatus() != nil {
			t.Error("GetStatus() != nil")
		}
		if o.GetResourceType() != nil {
			t.Error("GetResourceType() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.ListOperationsOptions{}
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetPageSize() != nil {
			t.Error("GetPageSize() != nil")
		}
		if o.GetPageToken() != nil {
			t.Error("GetPageToken() != nil")
		}
		if o.GetStatus() != nil {
			t.Error("GetStatus() != nil")
		}
		if o.GetResourceType() != nil {
			t.Error("GetResourceType() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		o := &options.ListOperationsOptions{
			Options:      base,
			PageSize:     ptr(10),
			PageToken:    ptr("next"),
			Status:       ptr("SUCCESS"),
			ResourceType: ptr("vm"),
		}

		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
		if got := o.GetPageSize(); got == nil || *got != 10 {
			t.Errorf("GetPageSize() = %v, want 10", got)
		}
		if got := o.GetPageToken(); got == nil || *got != "next" {
			t.Errorf("GetPageToken() = %v, want next", got)
		}
		if got := o.GetStatus(); got == nil || *got != "SUCCESS" {
			t.Errorf("GetStatus() = %v, want SUCCESS", got)
		}
		if got := o.GetResourceType(); got == nil || *got != "vm" {
			t.Errorf("GetResourceType() = %v, want vm", got)
		}
	})
}
