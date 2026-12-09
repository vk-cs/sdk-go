package options_test

import (
	"testing"

	"github.com/vk-cs/sdk-go/base/client/options"
)

func TestCreateOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.CreateOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetIdempotencyKey() != nil {
			t.Error("GetIdempotencyKey() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.CreateOptions{}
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
		o := &options.CreateOptions{Options: base, IdempotencyKey: ptr("key")}
		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
		if got := o.GetIdempotencyKey(); got == nil || *got != "key" {
			t.Errorf("GetIdempotencyKey() = %v, want key", got)
		}
	})
}

func TestReadOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.ReadOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		if (&options.ReadOptions{}).GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		if got := (&options.ReadOptions{Options: base}).GetOptions(); got != base {
			t.Error("GetOptions() returned unexpected value")
		}
	})
}

func TestUpdateOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.UpdateOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetIdempotencyKey() != nil {
			t.Error("GetIdempotencyKey() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.UpdateOptions{}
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
		o := &options.UpdateOptions{Options: base, IdempotencyKey: ptr("key")}
		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
		if got := o.GetIdempotencyKey(); got == nil || *got != "key" {
			t.Errorf("GetIdempotencyKey() = %v, want key", got)
		}
	})
}

func TestDeleteOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.DeleteOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
		if o.GetIdempotencyKey() != nil {
			t.Error("GetIdempotencyKey() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.DeleteOptions{}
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
		o := &options.DeleteOptions{Options: base, IdempotencyKey: ptr("key")}
		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
		if got := o.GetIdempotencyKey(); got == nil || *got != "key" {
			t.Errorf("GetIdempotencyKey() = %v, want key", got)
		}
	})
}

func TestListOptions(t *testing.T) {
	t.Parallel()

	t.Run("nil receiver", func(t *testing.T) {
		t.Parallel()

		var o *options.ListOptions
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		o := &options.ListOptions{}
		if o.GetOptions() != nil {
			t.Error("GetOptions() != nil")
		}
	})

	t.Run("populated", func(t *testing.T) {
		t.Parallel()

		base := &options.Options{}
		o := &options.ListOptions{Options: base}
		if o.GetOptions() != base {
			t.Error("GetOptions() returned unexpected value")
		}
	})
}
