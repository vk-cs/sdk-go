package decorators

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vk-cs/sdk-go/base"
)

func TestWithAuthToken(t *testing.T) {
	t.Parallel()

	t.Run("sets header and does not mutate the original request", func(t *testing.T) {
		t.Parallel()

		orig, err := http.NewRequest(http.MethodGet, "http://api.test/vms", nil)
		if err != nil {
			t.Fatal(err)
		}
		orig.Header.Set(authTokenHeader, "old-token")

		var got *http.Request
		next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			got = r

			return newResponse(http.StatusOK, ""), nil
		})

		resp, err := WithAuthToken("my-token")(next).Do(orig)
		if err != nil {
			t.Fatalf("Do() error = %v", err)
		}
		defer resp.Body.Close()

		if got == nil {
			t.Fatal("next was not called")
		}
		if v := got.Header.Get("X-Auth-Token"); v != "my-token" {
			t.Errorf("X-Auth-Token = %q, want my-token", v)
		}
		if v := orig.Header.Get("X-Auth-Token"); v != "old-token" {
			t.Errorf("original request header = %q, want old-token (must not be mutated)", v)
		}
	})

	t.Run("passes through response and error", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("boom")
		next := base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, wantErr
		})

		req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		resp, err := WithAuthToken("t")(next).Do(req)

		if resp != nil {
			t.Errorf("resp = %v, want nil", resp)
		}
		if !errors.Is(err, wantErr) {
			t.Errorf("err = %v, want %v", err, wantErr)
		}
	})
}

var credsCounter atomic.Int64

// uniqueCreds returns credentials that are not in the global keystone cache
// (cache is shared across the process, so with -count=N names should not repeat).
func uniqueCreds(t *testing.T) (username, password, projectID string) {
	t.Helper()

	n := credsCounter.Add(1)

	return fmt.Sprintf("user-%d", n), fmt.Sprintf("pass-%d", n), fmt.Sprintf("pid-%d", n)
}

// keystoneMock - mock of inner client: responds as keystone to /v3/auth/tokens and as API to everything else.
type keystoneMock struct {
	keystoneCalls atomic.Int32
	apiCalls      atomic.Int32

	keystoneStatus int
	keystoneToken  string
	keystoneErr    error

	lastKeystoneReq  *http.Request
	lastKeystoneBody []byte
	lastAPIReq       *http.Request
}

func (m *keystoneMock) Do(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "/v3/auth/tokens") {
		m.keystoneCalls.Add(1)
		m.lastKeystoneReq = r
		if r.Body != nil {
			m.lastKeystoneBody, _ = io.ReadAll(r.Body)
		}
		if m.keystoneErr != nil {
			return nil, m.keystoneErr
		}

		resp := newResponse(m.keystoneStatus, `{"token":{}}`)
		if m.keystoneToken != "" {
			resp.Header.Set("X-Subject-Token", m.keystoneToken)
		}

		return resp, nil
	}

	m.apiCalls.Add(1)
	m.lastAPIReq = r

	return newResponse(http.StatusOK, "ok"), nil
}

func newAPIRequest(t *testing.T) *http.Request {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, "http://api.test/vms", nil)
	if err != nil {
		t.Fatal(err)
	}

	return req
}

func doAndClose(t *testing.T, client base.HTTPClient, req *http.Request) error {
	t.Helper()

	resp, err := client.Do(req)
	if resp != nil {
		resp.Body.Close()
	}

	return err
}

func TestWithCredentials_FetchesTokenAndCaches(t *testing.T) {
	t.Parallel()

	username, password, projectID := uniqueCreds(t)
	mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "keystone-token"}
	client := WithCredentials("https://keystone.test", username, password, projectID, "")(mock)

	// First request: token is fetched from keystone
	req := newAPIRequest(t)
	if err := doAndClose(t, client, req); err != nil {
		t.Fatalf("first Do() error = %v", err)
	}

	if got := mock.keystoneCalls.Load(); got != 1 {
		t.Fatalf("keystone calls = %d, want 1", got)
	}
	if got := mock.apiCalls.Load(); got != 1 {
		t.Fatalf("api calls = %d, want 1", got)
	}
	if v := mock.lastAPIReq.Header.Get("X-Auth-Token"); v != "keystone-token" {
		t.Errorf("X-Auth-Token = %q, want keystone-token", v)
	}
	if v := req.Header.Get("X-Auth-Token"); v != "" {
		t.Errorf("original request must not be mutated, got X-Auth-Token = %q", v)
	}

	// Second request: token from cache, keystone is not called
	if err := doAndClose(t, client, newAPIRequest(t)); err != nil {
		t.Fatalf("second Do() error = %v", err)
	}

	if got := mock.keystoneCalls.Load(); got != 1 {
		t.Errorf("keystone calls after second request = %d, want 1 (cached)", got)
	}
	if got := mock.apiCalls.Load(); got != 2 {
		t.Errorf("api calls = %d, want 2", got)
	}
	if v := mock.lastAPIReq.Header.Get("X-Auth-Token"); v != "keystone-token" {
		t.Errorf("X-Auth-Token on cached request = %q, want keystone-token", v)
	}
}

func TestWithCredentials_KeystoneRequest(t *testing.T) {
	t.Parallel()

	// Special characters verify correct escaping in the request body
	username := fmt.Sprintf(`us"er-%d`, credsCounter.Add(1))
	password := `pa\ss"word`
	projectID := "project-1"

	mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "tok"}
	// Trailing slash should be trimmed
	client := WithCredentials("https://keystone.test/", username, password, projectID, "")(mock)

	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "marker")
	req := newAPIRequest(t).WithContext(ctx)

	if err := doAndClose(t, client, req); err != nil {
		t.Fatalf("Do() error = %v", err)
	}

	kr := mock.lastKeystoneReq
	if kr == nil {
		t.Fatal("keystone was not called")
	}
	if kr.Method != http.MethodPost {
		t.Errorf("method = %s, want POST", kr.Method)
	}
	if got, want := kr.URL.String(), "https://keystone.test/v3/auth/tokens"; got != want {
		t.Errorf("url = %s, want %s", got, want)
	}
	if v := kr.Header.Get("Accept"); v != "application/json; charset=utf-8" {
		t.Errorf("Accept = %q", v)
	}
	if v := kr.Header.Get("Content-Type"); v != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", v)
	}
	if v := kr.Context().Value(key{}); v != "marker" {
		t.Errorf("keystone request context value = %v, want marker (context must be propagated)", v)
	}
	if v := kr.Header.Get("X-Auth-Token"); v != "" {
		t.Errorf("keystone request must not carry X-Auth-Token, got %q", v)
	}

	var body struct {
		Auth struct {
			Identity struct {
				Methods  []string `json:"methods"`
				Password struct {
					User struct {
						Name     string `json:"name"`
						Password string `json:"password"`
						Domain   struct {
							ID string `json:"id"`
						} `json:"domain"`
					} `json:"user"`
				} `json:"password"`
			} `json:"identity"`
			Scope struct {
				Project struct {
					ID string `json:"id"`
				} `json:"project"`
			} `json:"scope"`
		} `json:"auth"`
	}
	if err := json.Unmarshal(mock.lastKeystoneBody, &body); err != nil {
		t.Fatalf("keystone body is not valid JSON: %v\n%s", err, mock.lastKeystoneBody)
	}

	identity := body.Auth.Identity
	if len(identity.Methods) != 1 || identity.Methods[0] != "password" {
		t.Errorf("methods = %v, want [password]", identity.Methods)
	}
	if identity.Password.User.Name != username {
		t.Errorf("user.name = %q, want %q", identity.Password.User.Name, username)
	}
	if identity.Password.User.Password != password {
		t.Errorf("user.password = %q, want %q", identity.Password.User.Password, password)
	}
	if identity.Password.User.Domain.ID != "users" {
		t.Errorf("user.domain.id = %q, want users", identity.Password.User.Domain.ID)
	}
	if body.Auth.Scope.Project.ID != projectID {
		t.Errorf("scope.project.id = %q, want %q", body.Auth.Scope.Project.ID, projectID)
	}
}

func TestWithCredentials_CacheIsSharedBetweenDecorators(t *testing.T) {
	t.Parallel()

	username, password, projectID := uniqueCreds(t)
	mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "shared-token"}

	first := WithCredentials("https://keystone.test", username, password, projectID, "")(mock)
	if err := doAndClose(t, first, newAPIRequest(t)); err != nil {
		t.Fatalf("first Do() error = %v", err)
	}

	// Same credentials in a new decorator -> keystone is not called; slash in URL doesn't affect cache key
	second := WithCredentials("https://keystone.test/", username, password, projectID, "")(mock)
	if err := doAndClose(t, second, newAPIRequest(t)); err != nil {
		t.Fatalf("second Do() error = %v", err)
	}
	if got := mock.keystoneCalls.Load(); got != 1 {
		t.Errorf("keystone calls = %d, want 1", got)
	}

	// Any difference in credentials -> separate token
	tests := []struct {
		name                                       string
		keystoneURL, username, password, projectID string
	}{
		{"other keystone url", "https://other-keystone.test", username, password, projectID},
		{"other username", "https://keystone.test", username + "x", password, projectID},
		{"other password", "https://keystone.test", username, password + "x", projectID},
		{"other project", "https://keystone.test", username, password, projectID + "x"},
	}
	for i, tt := range tests {
		other := WithCredentials(tt.keystoneURL, tt.username, tt.password, tt.projectID, "")(mock)
		if err := doAndClose(t, other, newAPIRequest(t)); err != nil {
			t.Fatalf("%s: Do() error = %v", tt.name, err)
		}
		if got, want := mock.keystoneCalls.Load(), int32(2+i); got != want {
			t.Errorf("%s: keystone calls = %d, want %d (must not reuse the cached token)", tt.name, got, want)
		}
	}
}

func TestWithCredentials_KeystoneFailures(t *testing.T) {
	t.Parallel()

	transportErr := errors.New("connection refused")

	tests := []struct {
		name       string
		mock       *keystoneMock
		wantErrSub string
		wantIs     error
	}{
		{
			name:       "unexpected status",
			mock:       &keystoneMock{keystoneStatus: http.StatusUnauthorized, keystoneToken: "tok"},
			wantErrSub: "keystone auth forbidden: invalid status code: 401",
			wantIs:     ErrKeystoneAuthForbidden,
		},
		{
			name:       "status 403 forbidden",
			mock:       &keystoneMock{keystoneStatus: http.StatusForbidden, keystoneToken: "tok"},
			wantErrSub: "keystone auth forbidden: invalid status code: 403",
			wantIs:     ErrKeystoneAuthForbidden,
		},
		{
			name:       "empty token",
			mock:       &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: ""},
			wantErrSub: "keystone: empty token",
		},
		{
			name:       "transport error",
			mock:       &keystoneMock{keystoneErr: transportErr},
			wantErrSub: "keystone: do request",
			wantIs:     transportErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			username, password, projectID := uniqueCreds(t)
			client := WithCredentials("https://keystone.test", username, password, projectID, "")(tt.mock)

			err := doAndClose(t, client, newAPIRequest(t))
			if err == nil {
				t.Fatal("Do() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErrSub) {
				t.Errorf("error = %q, want substring %q", err, tt.wantErrSub)
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Errorf("error = %v, want errors.Is %v", err, tt.wantIs)
			}
			if got := tt.mock.apiCalls.Load(); got != 0 {
				t.Errorf("api calls = %d, want 0 (request must not be sent without token)", got)
			}

			// Unsuccessful response is not cached: next request tries keystone again
			_ = doAndClose(t, client, newAPIRequest(t))
			if got := tt.mock.keystoneCalls.Load(); got != 2 {
				t.Errorf("keystone calls = %d, want 2 (failure must not be cached)", got)
			}
		})
	}
}

func TestWithCredentials_KeystoneNonAuthStatus(t *testing.T) {
	t.Parallel()

	// Statuses other than 201/401/403: ErrKeystoneAuthFailed (not Forbidden) with ErrHTTPStatusCode inside,
	// response is not returned (nil), token is not cached, API request is not sent
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			username, password, projectID := uniqueCreds(t)
			mock := &keystoneMock{keystoneStatus: status, keystoneToken: "tok"}
			client := WithCredentials("https://keystone.test", username, password, projectID, "")(mock)

			for i := 1; i <= 2; i++ {
				resp, err := client.Do(newAPIRequest(t))
				if resp != nil {
					resp.Body.Close()
				}

				if !errors.Is(err, ErrKeystoneAuthFailed) {
					t.Fatalf("Do() #%d error = %v, want errors.Is ErrKeystoneAuthFailed", i, err)
				}
				if errors.Is(err, ErrKeystoneAuthForbidden) {
					t.Errorf("Do() #%d error = %v, must not be ErrKeystoneAuthForbidden", i, err)
				}
				if want := fmt.Sprintf("keystone auth failed: invalid status code: %d", status); err.Error() != want {
					t.Errorf("Do() #%d error = %q, want %q", i, err, want)
				}
				if statusErr, ok := errors.AsType[HTTPStatusCodeError](err); !ok || statusErr.StatusCode != status {
					t.Errorf("Do() #%d error = %v, want ErrHTTPStatusCode{%d} in the chain", i, err, status)
				}
				if resp != nil {
					t.Errorf("Do() #%d resp = %v, want nil", i, resp)
				}

				if got := mock.keystoneCalls.Load(); got != int32(i) {
					t.Errorf("keystone calls after request #%d = %d, want %d (failure must not be cached)", i, got, i)
				}
			}
			if got := mock.apiCalls.Load(); got != 0 {
				t.Errorf("api calls = %d, want 0 (request must not be sent without token)", got)
			}
		})
	}
}

func TestWithCredentials_NextError(t *testing.T) {
	t.Parallel()

	// Token is obtained, but the API request itself fails: error is passed through, token remains in cache
	username, password, projectID := uniqueCreds(t)
	apiErr := errors.New("api down")
	var keystoneCalls atomic.Int32

	next := base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/v3/auth/tokens") {
			keystoneCalls.Add(1)
			resp := newResponse(http.StatusCreated, "")
			resp.Header.Set("X-Subject-Token", "tok")

			return resp, nil
		}

		return nil, apiErr
	})
	client := WithCredentials("https://keystone.test", username, password, projectID, "")(next)

	for range 2 {
		if err := doAndClose(t, client, newAPIRequest(t)); !errors.Is(err, apiErr) {
			t.Fatalf("Do() error = %v, want %v", err, apiErr)
		}
	}
	if got := keystoneCalls.Load(); got != 1 {
		t.Errorf("keystone calls = %d, want 1", got)
	}
}

func TestWithCredentials_Domain(t *testing.T) {
	t.Parallel()

	keystoneDomainID := func(t *testing.T, domain string) string {
		t.Helper()

		username, password, projectID := uniqueCreds(t)
		mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "tok"}
		client := WithCredentials("https://keystone.test", username, password, projectID, domain)(mock)

		if err := doAndClose(t, client, newAPIRequest(t)); err != nil {
			t.Fatalf("Do() error = %v", err)
		}

		var body struct {
			Auth struct {
				Identity struct {
					Password struct {
						User struct {
							Domain struct {
								ID string `json:"id"`
							} `json:"domain"`
						} `json:"user"`
					} `json:"password"`
				} `json:"identity"`
			} `json:"auth"`
		}
		if err := json.Unmarshal(mock.lastKeystoneBody, &body); err != nil {
			t.Fatalf("keystone body is not valid JSON: %v\n%s", err, mock.lastKeystoneBody)
		}

		return body.Auth.Identity.Password.User.Domain.ID
	}

	t.Run("empty domain defaults to users", func(t *testing.T) {
		t.Parallel()

		if got := keystoneDomainID(t, ""); got != "users" {
			t.Errorf("user.domain.id = %q, want users", got)
		}
	})

	t.Run("custom domain is sent to keystone", func(t *testing.T) {
		t.Parallel()

		if got := keystoneDomainID(t, `my"domain`); got != `my"domain` {
			t.Errorf("user.domain.id = %q, want %q", got, `my"domain`)
		}
	})
}

func TestWithCredentials_DomainIsPartOfCacheKey(t *testing.T) {
	t.Parallel()

	username, password, projectID := uniqueCreds(t)
	mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "domain-token"}

	do := func(domain string) {
		t.Helper()

		client := WithCredentials("https://keystone.test", username, password, projectID, domain)(mock)
		if err := doAndClose(t, client, newAPIRequest(t)); err != nil {
			t.Fatalf("domain %q: Do() error = %v", domain, err)
		}
	}

	do("")
	if got := mock.keystoneCalls.Load(); got != 1 {
		t.Fatalf("keystone calls = %d, want 1", got)
	}

	// Empty domain normalizes to "users" -> same cache key
	do("users")
	if got := mock.keystoneCalls.Load(); got != 1 {
		t.Errorf("keystone calls with explicit default domain = %d, want 1 (cached)", got)
	}

	// Other domain -> separate token
	do("other-domain")
	if got := mock.keystoneCalls.Load(); got != 2 {
		t.Errorf("keystone calls with other domain = %d, want 2 (must not reuse the cached token)", got)
	}

	// Repeat with the same other domain uses the token from cache
	do("other-domain")
	if got := mock.keystoneCalls.Load(); got != 2 {
		t.Errorf("keystone calls on repeated other domain = %d, want 2 (cached)", got)
	}
}

func TestWithCredentials_InvalidKeystoneURL(t *testing.T) {
	t.Parallel()

	username, password, projectID := uniqueCreds(t)
	mock := &keystoneMock{keystoneStatus: http.StatusCreated, keystoneToken: "tok"}
	// Unclosed bracket in host: request to keystone cannot be created
	client := WithCredentials("http://[::1", username, password, projectID, "")(mock)

	err := doAndClose(t, client, newAPIRequest(t))
	if err == nil || !strings.Contains(err.Error(), "keystone: create request") {
		t.Fatalf("Do() error = %v, want it to contain %q", err, "keystone: create request")
	}
	if got := mock.keystoneCalls.Load(); got != 0 {
		t.Errorf("keystone calls = %d, want 0", got)
	}
	if got := mock.apiCalls.Load(); got != 0 {
		t.Errorf("api calls = %d, want 0", got)
	}
}
