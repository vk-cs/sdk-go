package options_test

import (
	"testing"

	"github.com/vk-cs/sdk-go/base/client/options"
)

func TestActionOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.ActionOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetIdempotencyKey() != nil {
			t.Error("GetIdempotencyKey() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.ActionOptions{}
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetIdempotencyKey() != nil {
			t.Error("GetIdempotencyKey() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		o := &options.ActionOptions{Options: base, IdempotencyKey: ptr("key")}
		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
		if got := o.GetIdempotencyKey(); got == nil || *got != "key" {
			t.Errorf("GetIdempotencyKey() = %v, want key", got)
		}
	})
}

func TestReadActionOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.ReadActionOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		if (&options.ReadActionOptions{}).GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		if got := (&options.ReadActionOptions{Options: base}).GetOptions(); got != base {
			t.Error("GetOptions() returned unexpected value")
		}
	})
}
