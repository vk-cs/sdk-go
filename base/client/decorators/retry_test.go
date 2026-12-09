package decorators

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/vk-cs/sdk-go/base"
)

const testRetryDelay = 2 * time.Millisecond

// scriptedDoer responds according to a predetermined scenario and remembers requests.
type scriptedDoer struct {
	mu      sync.Mutex
	steps   []func() (*http.Response, error)
	bodies  []string
	headers []string
	calls   int
}

func (d *scriptedDoer) Do(r *http.Request) (*http.Response, error) {
	var body string
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
	}

	d.mu.Lock()
	idx := d.calls
	d.calls++
	d.bodies = append(d.bodies, body)
	d.headers = append(d.headers, r.Header.Get("X-Test"))
	step := d.steps[min(idx, len(d.steps)-1)] // last step repeats
	d.mu.Unlock()

	return step()
}

func (d *scriptedDoer) callCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.calls
}

func respond(status int, body string) func() (*http.Response, error) {
	return func() (*http.Response, error) { return newResponse(status, body), nil }
}

func fail(err error) func() (*http.Response, error) {
	return func() (*http.Response, error) { return nil, err }
}

func TestWithRetry_Success(t *testing.T) {
	t.Parallel()

	doer := &scriptedDoer{steps: []func() (*http.Response, error){respond(http.StatusOK, "ok")}}
	client := WithRetry(3, testRetryDelay)(doer)

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(data) != "ok" {
		t.Errorf("response = %d %q, want 200 ok", resp.StatusCode, data)
	}
	if got := doer.callCount(); got != 1 {
		t.Errorf("calls = %d, want 1", got)
	}
}

func TestWithRetry_RetriesServerErrorsUntilSuccess(t *testing.T) {
	t.Parallel()

	doer := &scriptedDoer{steps: []func() (*http.Response, error){
		respond(http.StatusInternalServerError, "fail-1"),
		respond(http.StatusBadGateway, "fail-2"),
		respond(http.StatusOK, "ok"),
	}}
	client := WithRetry(3, testRetryDelay)(doer)

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(data) != "ok" {
		t.Errorf("response = %d %q, want 200 ok", resp.StatusCode, data)
	}
	if got := doer.callCount(); got != 3 {
		t.Errorf("calls = %d, want 3", got)
	}
}

func TestWithRetry_RetriesTransportErrors(t *testing.T) {
	t.Parallel()

	t.Run("recovers", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("connection reset")
		doer := &scriptedDoer{steps: []func() (*http.Response, error){
			fail(boom),
			fail(boom),
			respond(http.StatusOK, "ok"),
		}}
		client := WithRetry(3, testRetryDelay)(doer)

		req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("Do() error = %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		if got := doer.callCount(); got != 3 {
			t.Errorf("calls = %d, want 3", got)
		}
	})

	t.Run("gives up after all attempts", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("connection reset")
		doer := &scriptedDoer{steps: []func() (*http.Response, error){fail(boom)}}
		client := WithRetry(3, testRetryDelay)(doer)

		req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		resp, err := client.Do(req)
		if resp != nil {
			resp.Body.Close()
			t.Errorf("resp = %v, want nil", resp)
		}
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want %v", err, boom)
		}
		if got := doer.callCount(); got != 3 {
			t.Errorf("calls = %d, want 3 (attempts)", got)
		}
	})
}

func TestWithRetry_DoesNotRetryClientErrors(t *testing.T) {
	t.Parallel()

	for _, status := range []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusNotFound,
		http.StatusConflict,
		http.StatusNotImplemented,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			doer := &scriptedDoer{steps: []func() (*http.Response, error){respond(status, "x")}}
			client := WithRetry(5, testRetryDelay)(doer)

			req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("Do() error = %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != status {
				t.Errorf("status = %d, want %d", resp.StatusCode, status)
			}
			if got := doer.callCount(); got != 1 {
				t.Errorf("calls = %d, want 1 (no retries)", got)
			}
		})
	}
}

func TestWithRetry_AttemptsLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		attempts int
		want     int
	}{
		{attempts: 1, want: 1},
		{attempts: 2, want: 2},
		{attempts: 4, want: 4},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("attempts=%d", tt.attempts), func(t *testing.T) {
			t.Parallel()

			doer := &scriptedDoer{steps: []func() (*http.Response, error){respond(http.StatusServiceUnavailable, "x")}}
			client := WithRetry(tt.attempts, testRetryDelay)(doer)

			req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
			resp, _ := client.Do(req)
			if resp != nil {
				resp.Body.Close()
			}

			if got := doer.callCount(); got != tt.want {
				t.Errorf("attempts=%d: calls = %d, want %d", tt.attempts, got, tt.want)
			}
		})
	}
}

func TestWithRetry_ResendsBodyAndHeaders(t *testing.T) {
	t.Parallel()

	doer := &scriptedDoer{steps: []func() (*http.Response, error){
		respond(http.StatusServiceUnavailable, ""),
		respond(http.StatusServiceUnavailable, ""),
		respond(http.StatusCreated, "created"),
	}}
	client := WithRetry(3, testRetryDelay)(doer)

	req, err := http.NewRequest(http.MethodPost, "http://api.test/vms", strings.NewReader(`{"name":"vm"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Test", "value")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want 201", resp.StatusCode)
	}
	if len(doer.bodies) != 3 {
		t.Fatalf("calls = %d, want 3", len(doer.bodies))
	}
	for i := range doer.bodies {
		if doer.bodies[i] != `{"name":"vm"}` {
			t.Errorf("attempt %d: body = %q, want the original body", i+1, doer.bodies[i])
		}
		if doer.headers[i] != "value" {
			t.Errorf("attempt %d: X-Test = %q, want value", i+1, doer.headers[i])
		}
	}
}

func TestWithRetry_StopsOnCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	doer := &scriptedDoer{steps: []func() (*http.Response, error){
		func() (*http.Response, error) {
			cancel()

			return newResponse(http.StatusServiceUnavailable, ""), nil
		},
	}}
	client := WithRetry(10, testRetryDelay)(doer)

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://api.test/", nil)
	resp, err := client.Do(req)
	if resp != nil {
		resp.Body.Close()
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if got := doer.callCount(); got != 1 {
		t.Errorf("calls = %d, want 1 (must stop after context cancel)", got)
	}
}

func TestWithRetry_ExhaustedServerErrors(t *testing.T) {
	t.Parallel()

	doer := &scriptedDoer{steps: []func() (*http.Response, error){respond(http.StatusServiceUnavailable, "unavailable")}}
	client := WithRetry(2, testRetryDelay)(doer)

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v, want the last response without error", err)
	}
	defer resp.Body.Close()

	if got := doer.callCount(); got != 2 {
		t.Errorf("calls = %d, want 2", got)
	}

	// After exhausting attempts, the caller gets the last response and can parse the error body
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable || string(data) != "unavailable" {
		t.Errorf("response = %d %q, want 503 unavailable", resp.StatusCode, data)
	}
}

var _ base.HTTPClient = (*scriptedDoer)(nil)

func TestWithRetry_DoesNotRetryKeystoneAuthErrors(t *testing.T) {
	t.Parallel()

	authErr := fmt.Errorf("%w: status code: %d", ErrKeystoneAuthForbidden, http.StatusUnauthorized)
	doer := &scriptedDoer{steps: []func() (*http.Response, error){fail(authErr)}}
	client := WithRetry(5, testRetryDelay)(doer)

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	resp, err := client.Do(req)
	if resp != nil {
		resp.Body.Close()
		t.Errorf("resp = %v, want nil", resp)
	}
	if !errors.Is(err, ErrKeystoneAuthForbidden) {
		t.Errorf("err = %v, want errors.Is ErrKeystoneAuth", err)
	}
	if got := doer.callCount(); got != 1 {
		t.Errorf("calls = %d, want 1 (auth errors must not be retried)", got)
	}
}

func TestWithRetry_UnreadableBody(t *testing.T) {
	t.Parallel()

	boom := errors.New("read failed")
	doer := &scriptedDoer{steps: []func() (*http.Response, error){respond(http.StatusOK, "ok")}}
	client := WithRetry(3, testRetryDelay)(doer)

	// Body cannot be read -> request cannot be prepared for retries
	req, err := http.NewRequest(http.MethodPost, "http://api.test/", iotest.ErrReader(boom))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if resp != nil {
		resp.Body.Close()
		t.Errorf("resp = %v, want nil", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "create retry request") {
		t.Errorf("err = %v, want it to contain %q", err, "create retry request")
	}
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want errors.Is %v", err, boom)
	}
	if got := doer.callCount(); got != 0 {
		t.Errorf("calls = %d, want 0", got)
	}
}

func TestWithRetry_KeystoneAuthFailed(t *testing.T) {
	t.Parallel()

	// WithRetry outside WithCredentials: token retrieval errors reach CheckRetry as err (resp == nil)
	tests := []struct {
		name       string
		status     int
		wantCalls  int32
		wantIs     error
		wantNotIs  error
		wantStatus int
	}{
		{"500 is retried", http.StatusInternalServerError, 3, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusInternalServerError},
		{"503 is retried", http.StatusServiceUnavailable, 3, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusServiceUnavailable},
		{"429 is retried", http.StatusTooManyRequests, 3, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusTooManyRequests},
		{"400 is not retried", http.StatusBadRequest, 1, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusBadRequest},
		{"404 is not retried", http.StatusNotFound, 1, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusNotFound},
		{"200 instead of 201 is not retried", http.StatusOK, 1, ErrKeystoneAuthFailed, ErrKeystoneAuthForbidden, http.StatusOK},
		{"401 is not retried", http.StatusUnauthorized, 1, ErrKeystoneAuthForbidden, ErrKeystoneAuthFailed, http.StatusUnauthorized},
		{"403 is not retried", http.StatusForbidden, 1, ErrKeystoneAuthForbidden, ErrKeystoneAuthFailed, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			username, password, projectID := uniqueCreds(t)
			mock := &keystoneMock{keystoneStatus: tt.status, keystoneToken: "tok"}
			client := WithRetry(3, testRetryDelay)(WithCredentials("https://keystone.test", username, password, projectID, "")(mock))

			resp, err := client.Do(newAPIRequest(t))
			if resp != nil {
				resp.Body.Close()
				t.Errorf("resp = %v, want nil", resp)
			}
			if !errors.Is(err, tt.wantIs) {
				t.Errorf("err = %v, want errors.Is %v", err, tt.wantIs)
			}
			if errors.Is(err, tt.wantNotIs) {
				t.Errorf("err = %v, must not be %v", err, tt.wantNotIs)
			}
			if tt.wantStatus != 0 {
				if statusErr, ok := errors.AsType[HTTPStatusCodeError](err); !ok || statusErr.StatusCode != tt.wantStatus {
					t.Errorf("err = %v, want ErrHTTPStatusCode{%d} in the chain", err, tt.wantStatus)
				}
			}
			if got := mock.keystoneCalls.Load(); got != tt.wantCalls {
				t.Errorf("keystone calls = %d, want %d", got, tt.wantCalls)
			}
			if got := mock.apiCalls.Load(); got != 0 {
				t.Errorf("api calls = %d, want 0", got)
			}
		})
	}
}
