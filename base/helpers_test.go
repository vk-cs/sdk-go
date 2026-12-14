package base_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/vk-cs/sdk-go/base"
)

// Compile-time checks of implemented interfaces
var (
	_ base.HTTPClient = base.HTTPClientFunc(nil)
	_ io.Closer       = base.CloserFunc(nil)
	_ base.Logger     = (*slog.Logger)(nil)
)

func TestHTTPClientFunc_Do(t *testing.T) {
	t.Parallel()

	wantReq, err := http.NewRequest(http.MethodGet, "http://example.test/", nil)
	if err != nil {
		t.Fatal(err)
	}
	wantResp := &http.Response{StatusCode: http.StatusTeapot}
	wantErr := errors.New("boom")

	var gotReq *http.Request
	client := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		gotReq = r

		return wantResp, wantErr
	})

	gotResp, gotErr := client.Do(wantReq)

	if gotReq != wantReq {
		t.Errorf("request was not passed through to the func")
	}
	if gotResp != wantResp {
		t.Errorf("response = %v, want %v", gotResp, wantResp)
	}
	if !errors.Is(gotErr, wantErr) {
		t.Errorf("error = %v, want %v", gotErr, wantErr)
	}
}

func TestCloserFunc_Close(t *testing.T) {
	t.Parallel()

	t.Run("calls func once and returns its error", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("close failed")
		calls := 0
		closer := base.CloserFunc(func() error {
			calls++

			return wantErr
		})

		if err := closer.Close(); !errors.Is(err, wantErr) {
			t.Errorf("Close() = %v, want %v", err, wantErr)
		}
		if calls != 1 {
			t.Errorf("calls = %d, want 1", calls)
		}
	})

	t.Run("nil error", func(t *testing.T) {
		t.Parallel()

		closer := base.CloserFunc(func() error { return nil })
		if err := closer.Close(); err != nil {
			t.Errorf("Close() = %v, want nil", err)
		}
	})
}

func TestMultiCloserFunc(t *testing.T) {
	t.Parallel()

	t.Run("wraps next closer and keeps order", func(t *testing.T) {
		t.Parallel()

		var order []string
		inner := base.CloserFunc(func() error {
			order = append(order, "inner")

			return nil
		})
		wrap := base.MultiCloserFunc(func(next io.Closer) io.Closer {
			return base.CloserFunc(func() error {
				order = append(order, "outer")

				return next.Close()
			})
		})

		if err := wrap(inner).Close(); err != nil {
			t.Fatalf("Close() = %v, want nil", err)
		}
		if got := strings.Join(order, ","); got != "outer,inner" {
			t.Errorf("order = %q, want %q", got, "outer,inner")
		}
	})

	t.Run("propagates error of next closer", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("inner failed")
		inner := base.CloserFunc(func() error { return wantErr })
		wrap := base.MultiCloserFunc(func(next io.Closer) io.Closer {
			return base.CloserFunc(next.Close)
		})

		if err := wrap(inner).Close(); !errors.Is(err, wantErr) {
			t.Errorf("Close() = %v, want %v", err, wantErr)
		}
	})
}

func TestRandomIdempotencyKey(t *testing.T) {
	t.Parallel()

	format := regexp.MustCompile(`^[0-9a-f]{32}$`)

	const n = 1000
	seen := make(map[string]struct{}, n)
	for range n {
		key := base.RandomIdempotencyKey()
		if !format.MatchString(key) {
			t.Fatalf("key %q does not match %s", key, format)
		}
		if _, dup := seen[key]; dup {
			t.Fatalf("duplicate key %q", key)
		}
		seen[key] = struct{}{}
	}
}

func TestUserAgent(t *testing.T) {
	t.Parallel()

	platform := fmt.Sprintf("(%s; %s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	got := base.UserAgent("my-app/1.0", "neutron")
	if !strings.HasPrefix(got, "my-app/1.0 ") || !strings.HasSuffix(got, platform) {
		t.Errorf("UserAgent() = %q, want prefix %q and suffix %q", got, "my-app/1.0 ", platform)
	}

	got = base.UserAgent("", "neutron")
	if strings.HasPrefix(got, " ") || !strings.HasSuffix(got, platform) {
		t.Errorf("UserAgent() = %q, want suffix %q without application", got, platform)
	}
}

func TestImportedModules(t *testing.T) {
	t.Parallel()

	// The composition of test binary dependencies depends on the environment, so we only check the format.
	for _, module := range base.ImportedModules() {
		if strings.HasPrefix(module, "services/") {
			t.Errorf("module %q must not contain the services/ prefix", module)
		}
		if strings.HasPrefix(module, "/") {
			t.Errorf("module %q must not start with a slash", module)
		}
		if !strings.Contains(module, "/") {
			t.Errorf("module %q must have the <name>/<version> format", module)
		}
	}
}
