package decorators

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/vk-cs/sdk-go/base"
)

func TestWithTimeout_SetsDeadline(t *testing.T) {
	t.Parallel()

	var deadline time.Time
	var hasDeadline bool
	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		deadline, hasDeadline = r.Context().Deadline()

		return newResponse(http.StatusOK, ""), nil
	})

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)

	start := time.Now()
	resp, err := WithTimeout(time.Minute)(next).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	if !hasDeadline {
		t.Fatal("request context has no deadline")
	}
	if d := deadline.Sub(start); d <= 0 || d > time.Minute+time.Second {
		t.Errorf("deadline in %v, want about 1m", d)
	}
	if _, ok := req.Context().Deadline(); ok {
		t.Error("original request context must not be modified")
	}
}

func TestWithTimeout_KeepsParentContext(t *testing.T) {
	t.Parallel()

	type key struct{}
	parent, cancelParent := context.WithCancel(context.WithValue(context.Background(), key{}, "marker"))

	var gotCtx context.Context
	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		gotCtx = r.Context()

		return newResponse(http.StatusOK, ""), nil
	})

	req, _ := http.NewRequestWithContext(parent, http.MethodGet, "http://api.test/", nil)
	resp, err := WithTimeout(time.Minute)(next).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	if gotCtx.Value(key{}) != "marker" {
		t.Error("context values of the parent must be preserved")
	}

	// Parent cancellation should reach the child context
	cancelParent()
	if !errors.Is(gotCtx.Err(), context.Canceled) {
		t.Errorf("ctx.Err() = %v, want context.Canceled", gotCtx.Err())
	}
}

func TestWithTimeout_ContextLivesUntilBodyClosed(t *testing.T) {
	t.Parallel()

	inner := newTrackedBody("response body")
	var gotCtx context.Context
	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		gotCtx = r.Context()
		resp := newResponse(http.StatusOK, "")
		resp.Body = inner

		return resp, nil
	})

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := WithTimeout(time.Minute)(next).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	// While body is not closed, context is alive and body reads
	if gotCtx.Err() != nil {
		t.Fatalf("ctx.Err() = %v before Close, want nil", gotCtx.Err())
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(data) != "response body" {
		t.Errorf("body = %q, want %q", data, "response body")
	}
	if gotCtx.Err() != nil {
		t.Errorf("ctx.Err() = %v after read, want nil", gotCtx.Err())
	}

	// Close cancels the context and closes the original body
	if err := resp.Body.Close(); err != nil {
		t.Errorf("Close() error = %v", err)
	}
	if !errors.Is(gotCtx.Err(), context.Canceled) {
		t.Errorf("ctx.Err() = %v after Close, want context.Canceled", gotCtx.Err())
	}
	if got := inner.closeCount(); got != 1 {
		t.Errorf("inner body closed %d times, want 1", got)
	}
}

func TestWithTimeout_ClosePropagatesError(t *testing.T) {
	t.Parallel()

	closeErr := errors.New("close failed")
	next := base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
		resp := newResponse(http.StatusOK, "")
		resp.Body = struct {
			io.Reader
			io.Closer
		}{Reader: resp.Body, Closer: base.CloserFunc(func() error { return closeErr })}

		return resp, nil
	})

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := WithTimeout(time.Minute)(next).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	if err := resp.Body.Close(); !errors.Is(err, closeErr) {
		t.Errorf("Close() = %v, want %v", err, closeErr)
	}
}

func TestWithTimeout_CancelsContextOnError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	var gotCtx context.Context
	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		gotCtx = r.Context()

		return nil, wantErr
	})

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := WithTimeout(time.Minute)(next).Do(req)

	if resp != nil {
		t.Errorf("resp = %v, want nil", resp)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
	if !errors.Is(gotCtx.Err(), context.Canceled) {
		t.Errorf("ctx.Err() = %v, want context.Canceled (no context leak on error)", gotCtx.Err())
	}
}

func TestWithTimeout_Expires(t *testing.T) {
	t.Parallel()

	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(10 * time.Second):
			return newResponse(http.StatusOK, ""), nil
		}
	})

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)

	start := time.Now()
	resp, err := WithTimeout(20 * time.Millisecond)(next).Do(req)

	if resp != nil {
		t.Errorf("resp = %v, want nil", resp)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("request took %v, timeout was not applied", elapsed)
	}
}
