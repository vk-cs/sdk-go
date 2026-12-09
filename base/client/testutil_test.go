package client

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/vk-cs/sdk-go/base/client/options"
)

const testUserAgent = "test-sdk/1.0"

// vm - test resource.
type vm struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

func ptr[T any](v T) *T { return &v }

// opJSON builds JSON for operation-1; extra - additional fields starting with a comma.
func opJSON(status, extra string) string {
	return fmt.Sprintf(
		`{"operation_id":"op-1","type":"CREATE","resource_type":"vm","resource_id":"vm-1","status":%q,"trace_id":"trace-1"%s}`,
		status, extra,
	)
}

const vmResultExtra = `,"result":{"id":"vm-1","name":"my-vm"}`

// errJSON builds an API Gateway error envelope.
func errJSON(code string, status int, retryable bool) string {
	return fmt.Sprintf(
		`{"error":{"code":%q,"message":"test message","status":%d,"trace_id":"trace-err","retryable":%t}}`,
		code, status, retryable,
	)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

type recordedRequest struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

// testServer - httptest server that remembers all requests.
type testServer struct {
	*httptest.Server

	mu   sync.Mutex
	reqs []recordedRequest
}

// newTestServer starts a server; handler gets the request ordinal number n (starting from 1).
func newTestServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, n int)) *testServer {
	t.Helper()

	s := &testServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		s.mu.Lock()
		s.reqs = append(s.reqs, recordedRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.Query(),
			Header: r.Header.Clone(),
			Body:   string(body),
		})
		n := len(s.reqs)
		s.mu.Unlock()

		handler(w, r, n)
	}))
	t.Cleanup(s.Close)

	return s
}

func (s *testServer) requests() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]recordedRequest(nil), s.reqs...)
}

func (s *testServer) last(t *testing.T) recordedRequest {
	t.Helper()

	reqs := s.requests()
	if len(reqs) == 0 {
		t.Fatal("server received no requests")
	}

	return reqs[len(reqs)-1]
}

// count returns the number of requests with the given method and path.
func (s *testServer) count(method, path string) int {
	n := 0
	for _, r := range s.requests() {
		if r.Method == method && r.Path == path {
			n++
		}
	}

	return n
}

func newTestClient(srv *testServer, opts *options.Options) *Client {
	return NewClient(options.MergeOptions(&options.Options{Endpoint: ptr(srv.URL), UserAgent: ptr(testUserAgent)}, opts))
}

func tokenOptions(token string) *options.Options {
	return &options.Options{Auth: &options.Authentication{Token: ptr(token)}}
}
