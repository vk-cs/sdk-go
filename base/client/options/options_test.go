package options_test

import (
	"context"
	"log/slog"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/vk-cs/sdk-go/base/client/options"
)

func ptr[T any](v T) *T { return &v }

type fakeLogger struct{}

func (*fakeLogger) Log(context.Context, slog.Level, string, ...any) {}

func fullOptions() *options.Options {
	return &options.Options{
		Endpoint:  ptr("https://api.test"),
		UserAgent: ptr("my-app/1.0"),
		Doer:      &http.Client{},
		Auth: &options.Authentication{
			Token: ptr("token"),
			Creds: &options.Credentials{
				KeystoneURL: "https://keystone.test",
				Username:    "user",
				Password:    "pass",
				ProjectID:   "pid",
			},
		},
		Timeout: ptr(5 * time.Second),
		Retry:   &options.Retry{Attempts: 3, Delay: time.Second},
		Logging: &options.Logging{Logger: &fakeLogger{}, Level: slog.LevelWarn},
	}
}

func TestOptions_Getters_NilReceiver(t *testing.T) {
	t.Parallel()

	var o *options.Options

	if o.GetDoer() != nil {
		t.Error("GetDoer() != nil")
	}
	if o.GetToken() != nil {
		t.Error("GetToken() != nil")
	}
	if o.GetCreds() != nil {
		t.Error("GetCreds() != nil")
	}
	if o.GetLogger() != nil {
		t.Error("GetLogger() != nil")
	}
	if o.GetEndpoint() != "" || o.GetUserAgent() != "" {
		t.Error("GetEndpoint() or GetUserAgent() is not empty")
	}
	if o.Clone() != nil {
		t.Error("Clone() != nil")
	}
}

func TestOptions_Getters_Empty(t *testing.T) {
	t.Parallel()

	o := &options.Options{}

	if o.GetDoer() != nil {
		t.Error("GetDoer() != nil")
	}
	if o.GetToken() != nil {
		t.Error("GetToken() != nil")
	}
	if o.GetCreds() != nil {
		t.Error("GetCreds() != nil")
	}
	if o.GetLogger() != nil {
		t.Error("GetLogger() != nil")
	}

	// Auth without token and creds
	o.Auth = &options.Authentication{}
	if o.GetToken() != nil {
		t.Error("GetToken() != nil for empty Auth")
	}
	if o.GetCreds() != nil {
		t.Error("GetCreds() != nil for empty Auth")
	}

	// Logging without logger
	o.Logging = &options.Logging{}
	if o.GetLogger() != nil {
		t.Error("GetLogger() != nil for empty Logging")
	}
}

func TestOptions_Getters_Populated(t *testing.T) {
	t.Parallel()

	o := fullOptions()

	if o.GetDoer() != o.Doer {
		t.Error("GetDoer() returned unexpected value")
	}
	if got := o.GetToken(); got != o.Auth.Token || *got != "token" {
		t.Errorf("GetToken() = %v", got)
	}
	if got := o.GetCreds(); got != o.Auth.Creds {
		t.Errorf("GetCreds() = %v", got)
	}
	if got := o.GetLogger(); got != o.Logging.Logger {
		t.Errorf("GetLogger() = %v", got)
	}
	if got := o.GetEndpoint(); got != "https://api.test" {
		t.Errorf("GetEndpoint() = %q", got)
	}
	if got := o.GetUserAgent(); got != "my-app/1.0" {
		t.Errorf("GetUserAgent() = %q", got)
	}
}

func TestOptions_Clone(t *testing.T) {
	t.Parallel()

	t.Run("copies all fields", func(t *testing.T) {
		t.Parallel()

		orig := fullOptions()
		clone := orig.Clone()

		if !reflect.DeepEqual(orig, clone) {
			t.Errorf("clone = %+v, want %+v", clone, orig)
		}
		if clone == orig {
			t.Error("clone must be a new instance")
		}
	})

	t.Run("deep copy of pointers", func(t *testing.T) {
		t.Parallel()

		orig := fullOptions()
		clone := orig.Clone()

		if clone.Endpoint == orig.Endpoint || clone.UserAgent == orig.UserAgent {
			t.Error("Endpoint or UserAgent pointer is shared")
		}
		if clone.Auth == orig.Auth {
			t.Error("Auth pointer is shared")
		}
		if clone.Auth.Token == orig.Auth.Token {
			t.Error("Token pointer is shared")
		}
		if clone.Auth.Creds == orig.Auth.Creds {
			t.Error("Creds pointer is shared")
		}
		if clone.Timeout == orig.Timeout {
			t.Error("Timeout pointer is shared")
		}
		if clone.Retry == orig.Retry {
			t.Error("Retry pointer is shared")
		}
		if clone.Logging == orig.Logging {
			t.Error("Logging pointer is shared")
		}
	})

	t.Run("changes of clone do not affect original", func(t *testing.T) {
		t.Parallel()

		orig := fullOptions()
		clone := orig.Clone()

		*clone.Endpoint = "other"
		*clone.UserAgent = "other"
		*clone.Auth.Token = "other"
		clone.Auth.Creds.Username = "other"
		*clone.Timeout = time.Hour
		clone.Retry.Attempts = 100
		clone.Logging.Level = slog.LevelError

		if !reflect.DeepEqual(orig, fullOptions()) {
			t.Errorf("original was modified: %+v", orig)
		}
	})

	t.Run("doer and logger are shared", func(t *testing.T) {
		t.Parallel()

		orig := fullOptions()
		clone := orig.Clone()

		if clone.Doer != orig.Doer {
			t.Error("Doer must be shared with the clone")
		}
		if clone.Logging.Logger != orig.Logging.Logger {
			t.Error("Logger must be shared with the clone")
		}
	})

	t.Run("empty auth", func(t *testing.T) {
		t.Parallel()

		orig := &options.Options{Auth: &options.Authentication{}}
		clone := orig.Clone()

		if clone.Auth == nil || clone.Auth == orig.Auth {
			t.Fatalf("Auth = %v, want a new empty instance", clone.Auth)
		}
		if clone.Auth.Token != nil || clone.Auth.Creds != nil {
			t.Errorf("Auth = %+v, want empty", clone.Auth)
		}
	})

	t.Run("empty options", func(t *testing.T) {
		t.Parallel()

		clone := (&options.Options{}).Clone()
		if !reflect.DeepEqual(clone, &options.Options{}) {
			t.Errorf("clone = %+v, want empty options", clone)
		}
	})
}

func TestDefaultOptions(t *testing.T) {
	t.Parallel()

	o := options.DefaultOptions()

	if o.Doer != http.DefaultClient {
		t.Errorf("Doer = %v, want http.DefaultClient", o.Doer)
	}
	if o.Auth != nil || o.Timeout != nil || o.Retry != nil || o.Logging != nil {
		t.Errorf("unexpected non-default fields: %+v", o)
	}

	// Each call returns an independent instance
	if o == options.DefaultOptions() {
		t.Error("DefaultOptions() must return a new instance")
	}
}

func TestMergeOptions_Nil(t *testing.T) {
	t.Parallel()

	t.Run("both nil", func(t *testing.T) {
		t.Parallel()

		if got := options.MergeOptions(nil, nil); got != nil {
			t.Errorf("MergeOptions(nil, nil) = %+v, want nil", got)
		}
	})

	t.Run("nil src returns clone of dst", func(t *testing.T) {
		t.Parallel()

		dst := fullOptions()
		got := options.MergeOptions(dst, nil)

		if got == dst {
			t.Error("result must be a copy")
		}
		if !reflect.DeepEqual(got, dst) {
			t.Errorf("got = %+v, want %+v", got, dst)
		}
	})

	t.Run("nil dst returns clone of src", func(t *testing.T) {
		t.Parallel()

		src := fullOptions()
		got := options.MergeOptions(nil, src)

		if got == src {
			t.Error("result must be a copy")
		}
		if !reflect.DeepEqual(got, src) {
			t.Errorf("got = %+v, want %+v", got, src)
		}
	})

	t.Run("empty src keeps dst", func(t *testing.T) {
		t.Parallel()

		dst := fullOptions()
		got := options.MergeOptions(dst, &options.Options{})

		if !reflect.DeepEqual(got, dst) {
			t.Errorf("got = %+v, want %+v", got, dst)
		}
	})
}

func TestMergeOptions_Override(t *testing.T) {
	t.Parallel()

	t.Run("doer", func(t *testing.T) {
		t.Parallel()

		newDoer := &http.Client{Timeout: time.Second}
		got := options.MergeOptions(fullOptions(), &options.Options{Doer: newDoer})

		if got.Doer != newDoer {
			t.Errorf("Doer = %v, want %v", got.Doer, newDoer)
		}
	})

	t.Run("endpoint and user agent", func(t *testing.T) {
		t.Parallel()

		got := options.MergeOptions(fullOptions(), &options.Options{
			Endpoint:  ptr("https://other.test"),
			UserAgent: ptr("other/2.0"),
		})

		if got.GetEndpoint() != "https://other.test" || got.GetUserAgent() != "other/2.0" {
			t.Errorf("Endpoint = %q, UserAgent = %q", got.GetEndpoint(), got.GetUserAgent())
		}
	})

	t.Run("auth is replaced as a whole", func(t *testing.T) {
		t.Parallel()

		src := &options.Options{Auth: &options.Authentication{Token: ptr("new")}}
		got := options.MergeOptions(fullOptions(), src)

		if got.GetToken() == nil || *got.GetToken() != "new" {
			t.Errorf("token = %v, want new", got.GetToken())
		}
		if got.GetCreds() != nil {
			t.Errorf("creds = %+v, want nil (auth must be replaced entirely)", got.GetCreds())
		}
	})

	t.Run("logging", func(t *testing.T) {
		t.Parallel()

		src := &options.Options{Logging: &options.Logging{Logger: &fakeLogger{}, Level: slog.LevelDebug}}
		got := options.MergeOptions(fullOptions(), src)

		if got.Logging.Level != slog.LevelDebug {
			t.Errorf("Level = %v, want %v", got.Logging.Level, slog.LevelDebug)
		}
		if got.Logging.Logger != src.Logging.Logger {
			t.Error("Logger was not replaced")
		}
	})

	t.Run("does not mutate arguments", func(t *testing.T) {
		t.Parallel()

		dst := fullOptions()
		src := &options.Options{
			Auth:    &options.Authentication{Token: ptr("new")},
			Timeout: ptr(time.Hour),
			Retry:   &options.Retry{Attempts: 10, Delay: time.Minute},
			Logging: &options.Logging{Level: slog.LevelDebug},
		}
		srcCopy := src.Clone()

		got := options.MergeOptions(dst, src)

		// Changes to the result must not affect the arguments
		*got.Timeout = time.Nanosecond
		got.Retry.Attempts = 1
		*got.Auth.Token = "changed"

		if !reflect.DeepEqual(dst, fullOptions()) {
			t.Errorf("dst was modified: %+v", dst)
		}
		if !reflect.DeepEqual(src, srcCopy) {
			t.Errorf("src was modified: %+v", src)
		}
	})
}

func TestMergeOptions_Timeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dst  *time.Duration
		src  *time.Duration
		want *time.Duration
	}{
		{name: "src nil keeps dst", dst: ptr(time.Second), src: nil, want: ptr(time.Second)},
		{name: "src positive overrides", dst: ptr(time.Second), src: ptr(time.Minute), want: ptr(time.Minute)},
		{name: "src positive sets when dst nil", dst: nil, src: ptr(time.Minute), want: ptr(time.Minute)},
		{name: "src zero resets", dst: ptr(time.Second), src: ptr(time.Duration(0)), want: nil},
		{name: "src negative resets", dst: ptr(time.Second), src: ptr(-time.Second), want: nil},
		{name: "src zero when dst nil", dst: nil, src: ptr(time.Duration(0)), want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := options.MergeOptions(
				&options.Options{Timeout: tt.dst},
				&options.Options{Timeout: tt.src},
			)

			if !reflect.DeepEqual(got.Timeout, tt.want) {
				t.Errorf("Timeout = %v, want %v", deref(got.Timeout), deref(tt.want))
			}
		})
	}
}

func deref(d *time.Duration) any {
	if d == nil {
		return nil
	}

	return *d
}

func TestMergeOptions_Retry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dst  *options.Retry
		src  *options.Retry
		want *options.Retry
	}{
		{
			name: "src nil keeps dst",
			dst:  &options.Retry{Attempts: 3, Delay: time.Second},
			src:  nil,
			want: &options.Retry{Attempts: 3, Delay: time.Second},
		},
		{
			name: "src overrides dst",
			dst:  &options.Retry{Attempts: 3, Delay: time.Second},
			src:  &options.Retry{Attempts: 5, Delay: time.Minute},
			want: &options.Retry{Attempts: 5, Delay: time.Minute},
		},
		{
			name: "src sets when dst nil",
			dst:  nil,
			src:  &options.Retry{Attempts: 2, Delay: time.Second},
			want: &options.Retry{Attempts: 2, Delay: time.Second},
		},
		{
			name: "zero attempts become one",
			dst:  &options.Retry{Attempts: 3, Delay: time.Second},
			src:  &options.Retry{Attempts: 0, Delay: time.Second},
			want: &options.Retry{Attempts: 1, Delay: time.Second},
		},
		{
			name: "negative attempts become one",
			dst:  nil,
			src:  &options.Retry{Attempts: -5, Delay: time.Second},
			want: &options.Retry{Attempts: 1, Delay: time.Second},
		},
		{
			name: "negative delay becomes zero",
			dst:  &options.Retry{Attempts: 3, Delay: time.Second},
			src:  &options.Retry{Attempts: 3, Delay: -time.Second},
			want: &options.Retry{Attempts: 3, Delay: 0},
		},
		{
			name: "zero value src disables retries",
			dst:  &options.Retry{Attempts: 3, Delay: time.Second},
			src:  &options.Retry{},
			want: &options.Retry{Attempts: 1, Delay: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := options.MergeOptions(
				&options.Options{Retry: tt.dst},
				&options.Options{Retry: tt.src},
			)

			if !reflect.DeepEqual(got.Retry, tt.want) {
				t.Errorf("Retry = %+v, want %+v", got.Retry, tt.want)
			}
		})
	}
}
