package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vk-cs/sdk-go/base"
	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

func newResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

type seenRequest struct {
	Method      string
	URL         string
	Path        string
	Header      http.Header
	Deadline    time.Time
	HasDeadline bool
}

// fakeDoer remembers requests (at the time of invocation) and responds via handler; default: 200 "{}".
type fakeDoer struct {
	mu      sync.Mutex
	seen    []seenRequest
	handler func(r *http.Request, n int) (*http.Response, error)
}

func (d *fakeDoer) Do(r *http.Request) (*http.Response, error) {
	deadline, has := r.Context().Deadline()

	d.mu.Lock()
	d.seen = append(d.seen, seenRequest{
		Method:      r.Method,
		URL:         r.URL.String(),
		Path:        r.URL.Path,
		Header:      r.Header.Clone(),
		Deadline:    deadline,
		HasDeadline: has,
	})
	n := len(d.seen)
	d.mu.Unlock()

	if d.handler == nil {
		return newResp(http.StatusOK, "{}"), nil
	}

	return d.handler(r, n)
}

func (d *fakeDoer) requests() []seenRequest {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]seenRequest(nil), d.seen...)
}

func (d *fakeDoer) last(t *testing.T) seenRequest {
	t.Helper()

	reqs := d.requests()
	if len(reqs) == 0 {
		t.Fatal("doer received no requests")
	}

	return reqs[len(reqs)-1]
}

var _ base.HTTPClient = (*fakeDoer)(nil)

func newClientWithDoer(d base.HTTPClient, opts *options.Options) *Client {
	merged := options.MergeOptions(&options.Options{Endpoint: ptr("http://api.test"), UserAgent: ptr(testUserAgent), Doer: d}, opts)

	return NewClient(merged)
}

// doGet sends GET /vms through the client and closes the response body.
func doGet(t *testing.T, c *Client) {
	t.Helper()

	req, err := c.MakeRequest(context.Background(), http.MethodGet, "/vms", nil, nil)
	if err != nil {
		t.Fatalf("MakeRequest() error = %v", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	resp.Body.Close()
}

var clientCredsSeq atomic.Int64

// uniqueCreds returns credentials that are not in the global keystone cache.
func uniqueCreds() *options.Credentials {
	n := clientCredsSeq.Add(1)

	return &options.Credentials{
		KeystoneURL: "https://keystone.test",
		Username:    fmt.Sprintf("client-user-%d", n),
		Password:    fmt.Sprintf("client-pass-%d", n),
		ProjectID:   fmt.Sprintf("client-pid-%d", n),
	}
}

// keystoneHandler responds as keystone to /v3/auth/tokens and as API to everything else.
func keystoneHandler(token string) func(r *http.Request, n int) (*http.Response, error) {
	return func(r *http.Request, _ int) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/v3/auth/tokens") {
			resp := newResp(http.StatusCreated, `{"token":{}}`)
			resp.Header.Set("X-Subject-Token", token)

			return resp, nil
		}

		return newResp(http.StatusOK, "{}"), nil
	}
}

type logEntry struct {
	level slog.Level
	msg   string
	args  []any
}

func (e logEntry) arg(key string) any {
	for i := 0; i+1 < len(e.args); i += 2 {
		if e.args[i] == key {
			return e.args[i+1]
		}
	}

	return nil
}

type recLogger struct {
	mu      sync.Mutex
	entries []logEntry
}

func (l *recLogger) Log(_ context.Context, level slog.Level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.entries = append(l.entries, logEntry{level: level, msg: msg, args: args})
}

func (l *recLogger) all() []logEntry {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]logEntry(nil), l.entries...)
}

var _ base.Logger = (*recLogger)(nil)

func TestNewClient(t *testing.T) {
	t.Parallel()

	t.Run("trims trailing slashes from endpoint", func(t *testing.T) {
		t.Parallel()

		for endpoint, want := range map[string]string{
			"http://api.test":               "http://api.test",
			"http://api.test/":              "http://api.test",
			"http://api.test///":            "http://api.test",
			"http://api.test/cloud-api/v2/": "http://api.test/cloud-api/v2",
		} {
			if got := NewClient(&options.Options{Endpoint: ptr(endpoint)}).endpoint; got != want {
				t.Errorf("endpoint(%q) = %q, want %q", endpoint, got, want)
			}
		}
	})

	t.Run("defaults to public endpoint", func(t *testing.T) {
		t.Parallel()

		for _, opts := range []*options.Options{nil, {}, {Endpoint: ptr("")}} {
			if got, want := NewClient(opts).endpoint, options.DefaultEndpoint; got != want {
				t.Errorf("endpoint(%+v) = %q, want %q", opts, got, want)
			}
		}
	})

	t.Run("takes user agent from options", func(t *testing.T) {
		t.Parallel()

		if c := NewClient(&options.Options{UserAgent: ptr(testUserAgent)}); c.useragent != testUserAgent {
			t.Errorf("useragent = %q, want %q", c.useragent, testUserAgent)
		}
		if c := NewClient(nil); c.useragent != "" {
			t.Errorf("useragent = %q, want empty", c.useragent)
		}
	})

	t.Run("nil options give defaults", func(t *testing.T) {
		t.Parallel()

		opts := NewClient(nil).GetOptions()

		if opts == nil {
			t.Fatal("GetOptions() = nil")
		}
		if opts.GetDoer() != base.HTTPClient(http.DefaultClient) {
			t.Errorf("Doer = %v, want http.DefaultClient", opts.GetDoer())
		}
		if opts.Auth != nil || opts.Timeout != nil || opts.Retry != nil || opts.Logging != nil {
			t.Errorf("unexpected non-default options: %+v", opts)
		}
	})

	t.Run("merges options over defaults", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		opts := NewClient(&options.Options{
			Doer:    d,
			Timeout: ptr(time.Second),
			Auth:    &options.Authentication{Token: ptr("tok")},
		}).GetOptions()

		if opts.GetDoer() != base.HTTPClient(d) {
			t.Error("Doer was not taken from the options")
		}
		if opts.Timeout == nil || *opts.Timeout != time.Second {
			t.Errorf("Timeout = %v, want 1s", opts.Timeout)
		}
		if got := opts.GetToken(); got == nil || *got != "tok" {
			t.Errorf("Token = %v, want tok", got)
		}
	})

	t.Run("does not alias the caller's options", func(t *testing.T) {
		t.Parallel()

		opts := &options.Options{Doer: &fakeDoer{}, Timeout: ptr(time.Second)}
		c := NewClient(opts)

		*opts.Timeout = time.Hour

		if got := c.GetOptions().Timeout; got == nil || *got != time.Second {
			t.Errorf("client Timeout = %v, want 1s (must not follow caller's changes)", got)
		}
	})
}

func TestCloneClient(t *testing.T) {
	t.Parallel()

	d := &fakeDoer{}
	orig := newClientWithDoer(d, &options.Options{
		Auth:    &options.Authentication{Token: ptr("tok")},
		Timeout: ptr(time.Second),
	})

	clone := CloneClient(orig)

	if clone == orig {
		t.Fatal("CloneClient returned the same pointer")
	}
	if clone.endpoint != orig.endpoint || clone.useragent != orig.useragent {
		t.Errorf("clone = {%q %q}, want {%q %q}", clone.endpoint, clone.useragent, orig.endpoint, orig.useragent)
	}
	if clone.GetOptions() == orig.GetOptions() {
		t.Fatal("clone shares the options pointer with the original")
	}

	*clone.GetOptions().Timeout = time.Hour
	*clone.GetOptions().Auth.Token = "changed"

	if got := *orig.GetOptions().Timeout; got != time.Second {
		t.Errorf("original Timeout = %v, want 1s", got)
	}
	if got := *orig.GetOptions().GetToken(); got != "tok" {
		t.Errorf("original token = %q, want tok", got)
	}

	// Clone uses the same (already compiled) decorator stack
	doGet(t, clone)
	if got := d.last(t).Header.Get("X-Auth-Token"); got != "tok" {
		t.Errorf("X-Auth-Token from clone = %q, want tok", got)
	}
	if !d.last(t).HasDeadline {
		t.Error("clone lost the timeout decorator")
	}
}

func TestCloneClientWithOptions(t *testing.T) {
	t.Parallel()

	t.Run("new options affect only the clone", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		orig := newClientWithDoer(d, nil)

		clone := CloneClientWithOptions(orig, options.MergeOptions(orig.GetOptions(), tokenOptions("clone-token")))

		doGet(t, clone)
		if got := d.last(t).Header.Get("X-Auth-Token"); got != "clone-token" {
			t.Errorf("clone X-Auth-Token = %q, want clone-token", got)
		}
		if got := clone.GetOptions().GetToken(); got == nil || *got != "clone-token" {
			t.Errorf("clone options token = %v, want clone-token", got)
		}

		doGet(t, orig)
		if got := d.last(t).Header.Get("X-Auth-Token"); got != "" {
			t.Errorf("original X-Auth-Token = %q, want empty", got)
		}
		if orig.GetOptions().Auth != nil {
			t.Error("original options were modified")
		}
	})

	t.Run("options are replaced, not merged", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		orig := newClientWithDoer(d, &options.Options{
			Auth:    &options.Authentication{Token: ptr("tok")},
			Timeout: ptr(time.Second),
		})

		// Without MergeOptions, some original settings are lost
		clone := CloneClientWithOptions(orig, &options.Options{Doer: d})

		doGet(t, clone)
		got := d.last(t)
		if v := got.Header.Get("X-Auth-Token"); v != "" {
			t.Errorf("X-Auth-Token = %q, want empty", v)
		}
		if got.HasDeadline {
			t.Error("timeout must not be inherited when options are replaced")
		}
	})

	t.Run("keeps endpoint and user agent", func(t *testing.T) {
		t.Parallel()

		orig := newClientWithDoer(&fakeDoer{}, nil)
		clone := CloneClientWithOptions(orig, orig.GetOptions())

		if clone.endpoint != orig.endpoint || clone.useragent != orig.useragent {
			t.Errorf("clone = {%q %q}, want {%q %q}", clone.endpoint, clone.useragent, orig.endpoint, orig.useragent)
		}
	})
}

func TestClient_ApplyOptions(t *testing.T) {
	t.Parallel()

	t.Run("no decorators by default", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		doGet(t, newClientWithDoer(d, nil))

		got := d.last(t)
		if v := got.Header.Get("X-Auth-Token"); v != "" {
			t.Errorf("X-Auth-Token = %q, want empty", v)
		}
		if got.HasDeadline {
			t.Error("request has a deadline without Timeout option")
		}
		if n := len(d.requests()); n != 1 {
			t.Errorf("requests = %d, want 1", n)
		}
	})

	t.Run("token", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		doGet(t, newClientWithDoer(d, tokenOptions("my-token")))

		if got := d.last(t).Header.Get("X-Auth-Token"); got != "my-token" {
			t.Errorf("X-Auth-Token = %q, want my-token", got)
		}
	})

	t.Run("credentials without keystone url use the endpoint host", func(t *testing.T) {
		t.Parallel()

		for endpoint, want := range map[string]string{
			"":                                      "https://msk.cloud.vk.ru/infra/identity/v3/auth/tokens",
			"http://api.test/cloud-api/v1":          "http://api.test/infra/identity/v3/auth/tokens",
			"https://gw.example:8443/vk/cloud-api/": "https://gw.example:8443/infra/identity/v3/auth/tokens",
		} {
			creds := uniqueCreds()
			creds.KeystoneURL = ""
			d := &fakeDoer{handler: keystoneHandler("ks-token")}

			doGet(t, NewClient(&options.Options{Endpoint: ptr(endpoint), Doer: d, Auth: &options.Authentication{Creds: creds}}))

			if reqs := d.requests(); len(reqs) != 2 || reqs[0].URL != want {
				t.Errorf("endpoint %q: requests %+v, want keystone at %s", endpoint, reqs, want)
			}
		}
	})

	t.Run("explicit keystone url wins", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{handler: keystoneHandler("ks-token")}
		doGet(t, newClientWithDoer(d, &options.Options{Auth: &options.Authentication{Creds: uniqueCreds()}}))

		if got, want := d.requests()[0].URL, "https://keystone.test/v3/auth/tokens"; got != want {
			t.Errorf("keystone url = %s, want %s", got, want)
		}
	})

	t.Run("credentials", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{handler: keystoneHandler("ks-token")}
		c := newClientWithDoer(d, &options.Options{Auth: &options.Authentication{Creds: uniqueCreds()}})

		doGet(t, c)

		reqs := d.requests()
		if len(reqs) != 2 {
			t.Fatalf("requests = %d, want 2 (keystone + api)", len(reqs))
		}
		if reqs[0].Method != http.MethodPost || !strings.HasSuffix(reqs[0].Path, "/v3/auth/tokens") {
			t.Errorf("first request = %s %s, want POST .../v3/auth/tokens", reqs[0].Method, reqs[0].Path)
		}
		if got := reqs[1].Header.Get("X-Auth-Token"); got != "ks-token" {
			t.Errorf("X-Auth-Token = %q, want ks-token", got)
		}

		// Token is cached
		doGet(t, c)
		if n := len(d.requests()); n != 3 {
			t.Errorf("requests after second call = %d, want 3 (token is cached)", n)
		}
	})

	t.Run("credentials win over token", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{handler: keystoneHandler("ks-token")}
		c := newClientWithDoer(d, &options.Options{Auth: &options.Authentication{
			Token: ptr("static-token"),
			Creds: uniqueCreds(),
		}})

		doGet(t, c)

		if got := d.last(t).Header.Get("X-Auth-Token"); got != "ks-token" {
			t.Errorf("X-Auth-Token = %q, want ks-token", got)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		c := newClientWithDoer(d, &options.Options{Timeout: ptr(time.Minute)})

		before := time.Now()
		doGet(t, c)

		got := d.last(t)
		if !got.HasDeadline {
			t.Fatal("request has no deadline")
		}
		if !got.Deadline.After(before) || got.Deadline.After(time.Now().Add(time.Minute)) {
			t.Errorf("deadline = %v, want within (%v, now+1m]", got.Deadline, before)
		}
	})

	t.Run("non-positive timeout disables the deadline", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		doGet(t, newClientWithDoer(d, &options.Options{Timeout: ptr(time.Duration(0))}))

		if d.last(t).HasDeadline {
			t.Error("request has a deadline, want none")
		}
	})

	t.Run("retry", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{handler: func(_ *http.Request, n int) (*http.Response, error) {
			if n == 1 {
				return newResp(http.StatusInternalServerError, "{}"), nil
			}

			return newResp(http.StatusOK, "{}"), nil
		}}
		c := newClientWithDoer(d, &options.Options{Retry: &options.Retry{Attempts: 3, Delay: time.Millisecond}})

		req, _ := c.MakeRequest(context.Background(), http.MethodGet, "/vms", nil, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("Do() error = %v", err)
		}
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d, want 200", resp.StatusCode)
		}
		if n := len(d.requests()); n != 2 {
			t.Errorf("requests = %d, want 2", n)
		}
	})

	t.Run("logging", func(t *testing.T) {
		t.Parallel()

		lg := &recLogger{}
		d := &fakeDoer{}
		doGet(t, newClientWithDoer(d, &options.Options{Logging: &options.Logging{Logger: lg, Level: slog.LevelDebug}}))

		entries := lg.all()
		if len(entries) != 1 {
			t.Fatalf("log entries = %d, want 1", len(entries))
		}
		if e := entries[0]; e.level != slog.LevelDebug || e.msg != "request:" || e.arg("path") != "/vms" || e.arg("code") != http.StatusOK {
			t.Errorf("entry = %+v", e)
		}
	})

	t.Run("logging without logger is ignored", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		doGet(t, newClientWithDoer(d, &options.Options{Logging: &options.Logging{}}))

		if n := len(d.requests()); n != 1 {
			t.Errorf("requests = %d, want 1", n)
		}
	})

	t.Run("logging also sees keystone requests", func(t *testing.T) {
		t.Parallel()

		lg := &recLogger{}
		d := &fakeDoer{handler: keystoneHandler("ks-token")}
		c := newClientWithDoer(d, &options.Options{
			Auth:    &options.Authentication{Creds: uniqueCreds()},
			Logging: &options.Logging{Logger: lg},
		})

		doGet(t, c)

		entries := lg.all()
		if len(entries) != 2 {
			t.Fatalf("log entries = %d, want 2", len(entries))
		}
		if p := entries[0].arg("path"); p != "/v3/auth/tokens" {
			t.Errorf("first logged path = %v, want /v3/auth/tokens", p)
		}
		if p := entries[1].arg("path"); p != "/vms" {
			t.Errorf("second logged path = %v, want /vms", p)
		}
	})
}

func TestClient_MakeRequest(t *testing.T) {
	t.Parallel()

	c := NewClient(&options.Options{Endpoint: ptr("http://api.test/"), UserAgent: ptr(testUserAgent)})

	t.Run("get without body", func(t *testing.T) {
		t.Parallel()

		req, err := c.MakeRequest(context.Background(), http.MethodGet, "/vms?x=1", nil, nil)
		if err != nil {
			t.Fatalf("MakeRequest() error = %v", err)
		}

		if req.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", req.Method)
		}
		if got, want := req.URL.String(), "http://api.test/vms?x=1"; got != want {
			t.Errorf("url = %s, want %s", got, want)
		}
		if got := req.Header.Get("Accept"); got != "application/json; charset=utf-8" {
			t.Errorf("Accept = %q", got)
		}
		if got, want := req.Header.Get("User-Agent"), base.UserAgent(testUserAgent, "vms"); got != want {
			t.Errorf("User-Agent = %q, want %q", got, want)
		}
		if got := req.Header.Get("Content-Type"); got != "" {
			t.Errorf("Content-Type = %q, want empty without body", got)
		}
		if req.Body != nil && req.Body != http.NoBody {
			t.Error("request has a body")
		}
	})

	t.Run("json body", func(t *testing.T) {
		t.Parallel()

		req, err := c.MakeRequest(context.Background(), http.MethodPost, "/vms", map[string]any{"name": "vm"}, nil)
		if err != nil {
			t.Fatalf("MakeRequest() error = %v", err)
		}

		data, _ := io.ReadAll(req.Body)
		if string(data) != `{"name":"vm"}` {
			t.Errorf("body = %s", data)
		}
		if req.ContentLength != int64(len(data)) {
			t.Errorf("ContentLength = %d, want %d", req.ContentLength, len(data))
		}
		if got := req.Header.Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("Content-Type = %q", got)
		}
	})

	t.Run("custom headers", func(t *testing.T) {
		t.Parallel()

		headers := http.Header{"X-Multi": {"a", "b"}, "X-Single": {"v"}}
		req, err := c.MakeRequest(context.Background(), http.MethodGet, "/vms", nil, headers)
		if err != nil {
			t.Fatalf("MakeRequest() error = %v", err)
		}

		if got := req.Header.Values("X-Multi"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
			t.Errorf("X-Multi = %v, want [a b]", got)
		}
		if got := req.Header.Get("X-Single"); got != "v" {
			t.Errorf("X-Single = %q, want v", got)
		}
		if got, want := req.Header.Get("User-Agent"), base.UserAgent(testUserAgent, "vms"); got != want {
			t.Errorf("User-Agent = %q, want it to be kept", got)
		}
		if len(headers) != 2 {
			t.Errorf("argument headers were modified: %v", headers)
		}
	})

	t.Run("propagates context", func(t *testing.T) {
		t.Parallel()

		type key struct{}
		ctx := context.WithValue(context.Background(), key{}, "marker")

		req, err := c.MakeRequest(ctx, http.MethodGet, "/vms", nil, nil)
		if err != nil {
			t.Fatalf("MakeRequest() error = %v", err)
		}
		if got := req.Context().Value(key{}); got != "marker" {
			t.Errorf("context value = %v, want marker", got)
		}
	})

	t.Run("marshal error", func(t *testing.T) {
		t.Parallel()

		req, err := c.MakeRequest(context.Background(), http.MethodPost, "/vms", make(chan int), nil)
		if req != nil {
			t.Errorf("req = %v, want nil", req)
		}
		if err == nil || !strings.Contains(err.Error(), "marshal body") {
			t.Errorf("error = %v, want it to contain %q", err, "marshal body")
		}
	})

	t.Run("create request errors", func(t *testing.T) {
		t.Parallel()

		tests := []struct {
			name, method, path, wantErr string
		}{
			// Method is validated in http.NewRequestWithContext
			{"invalid method", "BAD METHOD", "/vms", "create request"},
			// Incorrect escape is rejected at the url.JoinPath stage
			{"invalid url escape", http.MethodGet, "/%zz", "make url"},
		}
		for _, tt := range tests {
			req, err := c.MakeRequest(context.Background(), tt.method, tt.path, nil, nil)
			if req != nil {
				t.Errorf("%s: req = %v, want nil", tt.name, req)
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%s: error = %v, want it to contain %q", tt.name, err, tt.wantErr)
			}
		}
	})
}

func TestClient_Do(t *testing.T) {
	t.Parallel()

	t.Run("returns the response", func(t *testing.T) {
		t.Parallel()

		want := newResp(http.StatusTeapot, "tea")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return want, nil
		}), nil)

		req, _ := c.MakeRequest(context.Background(), http.MethodGet, "/", nil, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("Do() error = %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusTeapot {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusTeapot)
		}
	})

	t.Run("wraps transport errors", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		}), nil)

		req, _ := c.MakeRequest(context.Background(), http.MethodGet, "/", nil, nil)
		resp, err := c.Do(req)

		if resp != nil {
			t.Errorf("resp = %v, want nil", resp)
		}
		if !errors.Is(err, boom) {
			t.Errorf("error = %v, want errors.Is boom", err)
		}
		if err == nil || !strings.Contains(err.Error(), "do request") {
			t.Errorf("error = %v, want it to contain %q", err, "do request")
		}
	})
}

type parseFunc func(c *Client, resp *http.Response, out any) error

var parsers = []struct {
	name  string
	parse parseFunc
}{
	{"ParseResource", (*Client).ParseResource},
	{"ParseOperation", (*Client).ParseOperation},
	{"ParseOperations", (*Client).ParseOperations},
}

func TestClient_Parse(t *testing.T) {
	t.Parallel()

	c := NewClient(&options.Options{Endpoint: ptr("http://api.test"), UserAgent: ptr(testUserAgent)})

	for _, p := range parsers {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()

			t.Run("success", func(t *testing.T) {
				t.Parallel()

				var out vm
				if err := p.parse(c, newResp(http.StatusOK, `{"id":"vm-1","name":"my-vm"}`), &out); err != nil {
					t.Fatalf("error = %v", err)
				}
				if out.ID != "vm-1" || out.Name != "my-vm" {
					t.Errorf("out = %+v", out)
				}
			})

			t.Run("api error envelope", func(t *testing.T) {
				t.Parallel()

				var out vm
				err := p.parse(c, newResp(http.StatusBadRequest, errJSON("INVALID_ARGUMENT", 400, false)), &out)

				apiErr, ok := errors.AsType[*models.CloudAPIError](err)
				if !ok {
					t.Fatalf("error = %v (%T), want *models.CloudAPIError", err, err)
				}
				if apiErr.Code != models.CodeInvalidArgument || apiErr.Status != 400 ||
					apiErr.TraceID != "trace-err" || apiErr.Message != "test message" || apiErr.Retryable {
					t.Errorf("apiErr = %+v", apiErr)
				}
				if out != (vm{}) {
					t.Errorf("out = %+v, want untouched", out)
				}
			})

			t.Run("retryable api error", func(t *testing.T) {
				t.Parallel()

				err := p.parse(c, newResp(http.StatusServiceUnavailable, errJSON("UNAVAILABLE", 503, true)), &vm{})

				apiErr, ok := errors.AsType[*models.CloudAPIError](err)
				if !ok || !apiErr.Retryable {
					t.Errorf("error = %v, want retryable *models.CloudAPIError", err)
				}
			})

			// Error without envelope from gateway: only HTTP status remains
			for name, body := range map[string]string{
				"non-json error body":    "<html>bad gateway</html>",
				"json without error":     `{"foo":"bar"}`,
				"null error":             `{"error":null}`,
				"empty error body":       "",
				"error body is an array": `[]`,
			} {
				t.Run("status only: "+name, func(t *testing.T) {
					t.Parallel()

					err := p.parse(c, newResp(http.StatusBadGateway, body), &vm{})

					apiErr, ok := errors.AsType[*models.CloudAPIError](err)
					if !ok {
						t.Fatalf("error = %v (%T), want *models.CloudAPIError", err, err)
					}
					if apiErr.Status != http.StatusBadGateway || apiErr.Code != "" || apiErr.Message != "" {
						t.Errorf("apiErr = %+v, want only Status=502", apiErr)
					}
				})
			}

			t.Run("invalid json", func(t *testing.T) {
				t.Parallel()

				err := p.parse(c, newResp(http.StatusOK, "{not json"), &vm{})
				if err == nil || !strings.Contains(err.Error(), "unmarshal response") {
					t.Errorf("error = %v, want it to contain %q", err, "unmarshal response")
				}
				if _, ok := errors.AsType[*models.CloudAPIError](err); ok {
					t.Error("a decode failure must not be reported as CloudAPIError")
				}
			})

			t.Run("empty body", func(t *testing.T) {
				t.Parallel()

				err := p.parse(c, newResp(http.StatusOK, ""), &vm{})
				if !errors.Is(err, io.EOF) {
					t.Errorf("error = %v, want errors.Is io.EOF", err)
				}
			})
		})
	}

	t.Run("ParseResource accepts any 2xx", func(t *testing.T) {
		t.Parallel()

		for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted} {
			var out vm
			if err := c.ParseResource(newResp(status, `{"name":"n"}`), &out); err != nil {
				t.Errorf("status %d: error = %v", status, err)
			}
			if out.Name != "n" {
				t.Errorf("status %d: out = %+v", status, out)
			}
		}
	})

	t.Run("ParseOperation and ParseOperations accept only 200", func(t *testing.T) {
		t.Parallel()

		for _, p := range parsers[1:] {
			for _, status := range []int{http.StatusCreated, http.StatusAccepted, http.StatusNoContent} {
				err := p.parse(c, newResp(status, `{"name":"n"}`), &vm{})

				apiErr, ok := errors.AsType[*models.CloudAPIError](err)
				if !ok || apiErr.Status != status {
					t.Errorf("%s with status %d: error = %v, want CloudAPIError{Status: %d}", p.name, status, err, status)
				}
			}
		}
	})
}

func TestClient_GetOperation(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, opJSON("SUCCESS", vmResultExtra))
		})
		c := newTestClient(srv, nil)

		var op models.Operation[vm]
		if err := c.GetOperation(t.Context(), "op-1", nil, &op); err != nil {
			t.Fatalf("GetOperation() error = %v", err)
		}

		if op.OperationID != "op-1" || op.Status != models.OperationStatusSuccess || op.TraceID != "trace-1" {
			t.Errorf("operation = %+v", op)
		}
		if op.Result == nil || op.Result.Name != "my-vm" {
			t.Errorf("result = %+v, want my-vm", op.Result)
		}

		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/operations/op-1" {
			t.Errorf("request = %s %s, want GET /operations/op-1", req.Method, req.Path)
		}
		if req.Body != "" {
			t.Errorf("body = %q, want empty", req.Body)
		}
		if got := req.Header.Get("Accept"); got != "application/json; charset=utf-8" {
			t.Errorf("Accept = %q", got)
		}
		if got, want := req.Header.Get("User-Agent"), base.UserAgent(testUserAgent, "operations"); got != want {
			t.Errorf("User-Agent = %q, want %q", got, want)
		}
	})

	t.Run("per-call options do not leak into the client", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, opJSON("PENDING", ""))
		})
		c := newTestClient(srv, nil)

		var op models.Operation[vm]
		if err := c.GetOperation(t.Context(), "op-1", &options.GetOperationOptions{Options: tokenOptions("call-token")}, &op); err != nil {
			t.Fatalf("first GetOperation() error = %v", err)
		}
		if err := c.GetOperation(t.Context(), "op-1", nil, &op); err != nil {
			t.Fatalf("second GetOperation() error = %v", err)
		}

		reqs := srv.requests()
		if got := reqs[0].Header.Get("X-Auth-Token"); got != "call-token" {
			t.Errorf("first X-Auth-Token = %q, want call-token", got)
		}
		if got := reqs[1].Header.Get("X-Auth-Token"); got != "" {
			t.Errorf("second X-Auth-Token = %q, want empty", got)
		}
		if c.GetOptions().Auth != nil {
			t.Error("client options were modified by a per-call option")
		}
	})

	t.Run("api error", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusNotFound, errJSON("NOT_FOUND", 404, false))
		})
		c := newTestClient(srv, nil)

		var op models.Operation[vm]
		err := c.GetOperation(t.Context(), "op-1", nil, &op)

		apiErr, ok := errors.AsType[*models.CloudAPIError](err)
		if !ok || apiErr.Code != models.CodeNotFound || apiErr.Status != 404 {
			t.Errorf("error = %v, want NOT_FOUND CloudAPIError", err)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		}), nil)

		var op models.Operation[vm]
		err := c.GetOperation(t.Context(), "op-1", nil, &op)
		if !errors.Is(err, boom) {
			t.Errorf("error = %v, want errors.Is boom", err)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		c := newClientWithDoer(d, nil)

		var op models.Operation[vm]
		err := c.GetOperation(t.Context(), "%zz", nil, &op)
		if err == nil || !strings.Contains(err.Error(), "make request") {
			t.Errorf("error = %v, want it to contain %q", err, "make request")
		}
		if n := len(d.requests()); n != 0 {
			t.Errorf("requests = %d, want 0", n)
		}
	})
}

func TestClient_ListOperations(t *testing.T) {
	t.Parallel()

	const listBody = `{"items":[` +
		`{"operation_id":"op-1","status":"SUCCESS","result":{"id":"vm-1","name":"a"}},` +
		`{"operation_id":"op-2","status":"PENDING"}` +
		`],"next_page_token":"next"}`

	t.Run("without options", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})
		c := newTestClient(srv, nil)

		var list models.OperationsList[vm]
		if err := c.ListOperations(t.Context(), nil, &list); err != nil {
			t.Fatalf("ListOperations() error = %v", err)
		}

		if len(list.Items) != 2 || list.NextPageToken != "next" {
			t.Fatalf("list = %+v", list)
		}
		if list.Items[0].OperationID != "op-1" || list.Items[0].Result == nil || list.Items[0].Result.Name != "a" {
			t.Errorf("item 0 = %+v", list.Items[0])
		}
		if list.Items[1].Status != models.OperationStatusPending {
			t.Errorf("item 1 status = %s, want PENDING", list.Items[1].Status)
		}

		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/operations" {
			t.Errorf("request = %s %s, want GET /operations", req.Method, req.Path)
		}
		if len(req.Query) != 0 {
			t.Errorf("query = %v, want empty", req.Query)
		}
	})

	t.Run("pagination and filters", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})
		c := newTestClient(srv, nil)

		var list models.OperationsList[vm]
		err := c.ListOperations(t.Context(), &options.ListOperationsOptions{
			PageSize:     ptr(10),
			PageToken:    ptr("tok"),
			Status:       ptr("FAILED"),
			ResourceType: ptr("vm"),
		}, &list)
		if err != nil {
			t.Fatalf("ListOperations() error = %v", err)
		}

		want := map[string]string{"page_size": "10", "page_token": "tok", "status": "FAILED", "resource_type": "vm"}
		q := srv.last(t).Query
		if len(q) != len(want) {
			t.Errorf("query = %v, want %v", q, want)
		}
		for k, v := range want {
			if got := q.Get(k); got != v {
				t.Errorf("query[%s] = %q, want %q", k, got, v)
			}
		}
	})

	t.Run("per-call options do not leak into the client", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})
		c := newTestClient(srv, nil)

		var list models.OperationsList[vm]
		if err := c.ListOperations(t.Context(), &options.ListOperationsOptions{Options: tokenOptions("call-token")}, &list); err != nil {
			t.Fatalf("first ListOperations() error = %v", err)
		}
		if err := c.ListOperations(t.Context(), nil, &list); err != nil {
			t.Fatalf("second ListOperations() error = %v", err)
		}

		reqs := srv.requests()
		if got := reqs[0].Header.Get("X-Auth-Token"); got != "call-token" {
			t.Errorf("first X-Auth-Token = %q, want call-token", got)
		}
		if got := reqs[1].Header.Get("X-Auth-Token"); got != "" {
			t.Errorf("second X-Auth-Token = %q, want empty", got)
		}
	})

	t.Run("api error", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusForbidden, errJSON("PERMISSION_DENIED", 403, false))
		})
		c := newTestClient(srv, nil)

		var list models.OperationsList[vm]
		err := c.ListOperations(t.Context(), nil, &list)

		apiErr, ok := errors.AsType[*models.CloudAPIError](err)
		if !ok || apiErr.Code != models.CodePermissionDenied {
			t.Errorf("error = %v, want PERMISSION_DENIED CloudAPIError", err)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		}), nil)

		var list models.OperationsList[vm]
		if err := c.ListOperations(t.Context(), nil, &list); !errors.Is(err, boom) {
			t.Errorf("error = %v, want errors.Is boom", err)
		}
	})

	t.Run("make request error", func(t *testing.T) {
		t.Parallel()

		doer := &fakeDoer{}
		// Incorrect escape in endpoint: request cannot be assembled and doesn't reach doer
		c := NewClient(&options.Options{Endpoint: ptr("http://api.test/%zz"), Doer: doer})

		var list models.OperationsList[vm]
		err := c.ListOperations(t.Context(), nil, &list)
		if err == nil || !strings.Contains(err.Error(), "make request") {
			t.Errorf("error = %v, want it to contain %q", err, "make request")
		}
		if got := len(doer.requests()); got != 0 {
			t.Errorf("doer calls = %d, want 0", got)
		}
	})
}
