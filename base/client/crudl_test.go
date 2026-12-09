package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vk-cs/sdk-go/base"
	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

var idemKeyFormat = regexp.MustCompile(`^[0-9a-f]{32}$`)

// waitCtxTimeout - context timeout in tests where waiting should be interrupted by ctx.
const waitCtxTimeout = 500 * time.Millisecond

const pollRoute = "GET /operations/op-1"

type reply struct {
	status int
	body   string
}

// routeServer responds on routes "METHOD /path"; for each route - a sequence
// of responses (last one repeats). Unknown route -> 404 NOT_FOUND.
func routeServer(t *testing.T, routes map[string][]reply) *testServer {
	t.Helper()

	var mu sync.Mutex
	idx := make(map[string]int)

	return newTestServer(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		key := r.Method + " " + r.URL.Path

		mu.Lock()
		seq, ok := routes[key]
		i := idx[key]
		idx[key]++
		mu.Unlock()

		if !ok || len(seq) == 0 {
			writeJSON(w, http.StatusNotFound, errJSON("NOT_FOUND", 404, false))

			return
		}

		rep := seq[min(i, len(seq)-1)]
		writeJSON(w, rep.status, rep.body)
	})
}

// pendingServer responds to any request with an accepted PENDING operation.
func pendingServer(t *testing.T) *testServer {
	t.Helper()

	return newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, http.StatusAccepted, opJSON("PENDING", ""))
	})
}

func pendingOp() *models.Operation[vm] {
	return &models.Operation[vm]{OperationID: "op-1", Status: models.OperationStatusPending}
}

type mutation struct {
	name      string
	method    string
	path      string
	body      string // Expected request body; empty - no body
	errPrefix string // Error wrapper in *AndWait

	call        func(ctx context.Context, c *Client, o *options.Options, key *string) (*models.Operation[vm], error)
	callAndWait func(ctx context.Context, c *Client, o *options.Options) (*models.Operation[vm], error)
}

func mutations() []mutation {
	return []mutation{
		{
			name: "Create", method: http.MethodPost, path: "/vms", body: `{"name":"my-vm"}`, errPrefix: "create resource",
			call: func(ctx context.Context, c *Client, o *options.Options, key *string) (*models.Operation[vm], error) {
				return CreateResource[vm, vm](ctx, c, "/vms", &vm{Name: "my-vm"}, &options.CreateOptions{Options: o, IdempotencyKey: key})
			},
			callAndWait: func(ctx context.Context, c *Client, o *options.Options) (*models.Operation[vm], error) {
				return CreateResourceAndWait[vm, vm](ctx, c, "/vms", &vm{Name: "my-vm"}, &options.CreateOptions{Options: o})
			},
		},
		{
			name: "Update", method: http.MethodPatch, path: "/vms/vm-1", body: `{"name":"new-name"}`, errPrefix: "update resource",
			call: func(ctx context.Context, c *Client, o *options.Options, key *string) (*models.Operation[vm], error) {
				return UpdateResource[vm, vm](ctx, c, "/vms/vm-1", &vm{Name: "new-name"}, &options.UpdateOptions{Options: o, IdempotencyKey: key})
			},
			callAndWait: func(ctx context.Context, c *Client, o *options.Options) (*models.Operation[vm], error) {
				return UpdateResourceAndWait[vm, vm](ctx, c, "/vms/vm-1", &vm{Name: "new-name"}, &options.UpdateOptions{Options: o})
			},
		},
		{
			name: "Delete", method: http.MethodDelete, path: "/vms/vm-1", body: "", errPrefix: "delete resource",
			call: func(ctx context.Context, c *Client, o *options.Options, key *string) (*models.Operation[vm], error) {
				return DeleteResource[vm](ctx, c, "/vms/vm-1", &options.DeleteOptions{Options: o, IdempotencyKey: key})
			},
			callAndWait: func(ctx context.Context, c *Client, o *options.Options) (*models.Operation[vm], error) {
				return DeleteResourceAndWait[vm](ctx, c, "/vms/vm-1", &options.DeleteOptions{Options: o})
			},
		},
	}
}

func TestMutatingResources(t *testing.T) {
	t.Parallel()

	for _, m := range mutations() {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()

			t.Run("sends request and parses operation", func(t *testing.T) {
				t.Parallel()

				srv := pendingServer(t)
				c := newTestClient(srv, nil)

				op, err := m.call(t.Context(), c, nil, nil)
				if err != nil {
					t.Fatalf("error = %v", err)
				}

				if op == nil || op.OperationID != "op-1" || op.Status != models.OperationStatusPending ||
					op.Type != models.OperationTypeCreate || op.ResourceID != "vm-1" || op.TraceID != "trace-1" {
					t.Errorf("operation = %+v", op)
				}

				if n := len(srv.requests()); n != 1 {
					t.Fatalf("requests = %d, want 1 (no polling without AndWait)", n)
				}
				req := srv.last(t)
				if req.Method != m.method || req.Path != m.path {
					t.Errorf("request = %s %s, want %s %s", req.Method, req.Path, m.method, m.path)
				}
				if req.Body != m.body {
					t.Errorf("body = %q, want %q", req.Body, m.body)
				}
				wantContentType := ""
				if m.body != "" {
					wantContentType = "application/json; charset=utf-8"
				}
				if got := req.Header.Get("Content-Type"); got != wantContentType {
					t.Errorf("Content-Type = %q, want %q", got, wantContentType)
				}
				if got := req.Header.Get("Accept"); got != "application/json; charset=utf-8" {
					t.Errorf("Accept = %q", got)
				}
				if got := req.Header.Values("Idempotency-Key"); len(got) != 1 || !idemKeyFormat.MatchString(got[0]) {
					t.Errorf("Idempotency-Key = %v, want one random 32-char hex value", got)
				}
			})

			t.Run("parses the result", func(t *testing.T) {
				t.Parallel()

				srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeJSON(w, http.StatusOK, opJSON("SUCCESS", vmResultExtra))
				})

				op, err := m.call(t.Context(), newTestClient(srv, nil), nil, nil)
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if op.Status != models.OperationStatusSuccess || op.Result == nil || op.Result.ID != "vm-1" || op.Result.Name != "my-vm" {
					t.Errorf("operation = %+v", op)
				}
			})

			t.Run("explicit idempotency key", func(t *testing.T) {
				t.Parallel()

				srv := pendingServer(t)
				if _, err := m.call(t.Context(), newTestClient(srv, nil), nil, ptr("my-key")); err != nil {
					t.Fatalf("error = %v", err)
				}

				if got := srv.last(t).Header.Values("Idempotency-Key"); len(got) != 1 || got[0] != "my-key" {
					t.Errorf("Idempotency-Key = %v, want [my-key]", got)
				}
			})

			t.Run("random idempotency keys differ between calls", func(t *testing.T) {
				t.Parallel()

				srv := pendingServer(t)
				c := newTestClient(srv, nil)

				for range 2 {
					if _, err := m.call(t.Context(), c, nil, nil); err != nil {
						t.Fatalf("error = %v", err)
					}
				}

				reqs := srv.requests()
				k1, k2 := reqs[0].Header.Get("Idempotency-Key"), reqs[1].Header.Get("Idempotency-Key")
				if k1 == "" || k1 == k2 {
					t.Errorf("keys = %q, %q, want two different non-empty keys", k1, k2)
				}
			})

			t.Run("per-call options do not leak into the client", func(t *testing.T) {
				t.Parallel()

				srv := pendingServer(t)
				c := newTestClient(srv, tokenOptions("base-token"))

				if _, err := m.call(t.Context(), c, tokenOptions("call-token"), nil); err != nil {
					t.Fatalf("first call error = %v", err)
				}
				if _, err := m.call(t.Context(), c, nil, nil); err != nil {
					t.Fatalf("second call error = %v", err)
				}

				reqs := srv.requests()
				if got := reqs[0].Header.Get("X-Auth-Token"); got != "call-token" {
					t.Errorf("first X-Auth-Token = %q, want call-token", got)
				}
				if got := reqs[1].Header.Get("X-Auth-Token"); got != "base-token" {
					t.Errorf("second X-Auth-Token = %q, want base-token", got)
				}
				if got := *c.GetOptions().GetToken(); got != "base-token" {
					t.Errorf("client token = %q, want base-token", got)
				}
			})

			t.Run("per-call retry resends the same key and body", func(t *testing.T) {
				t.Parallel()

				srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, n int) {
					if n == 1 {
						writeJSON(w, http.StatusServiceUnavailable, errJSON("UNAVAILABLE", 503, true))

						return
					}
					writeJSON(w, http.StatusAccepted, opJSON("PENDING", ""))
				})
				c := newTestClient(srv, nil)

				retry := &options.Options{Retry: &options.Retry{Attempts: 3, Delay: time.Millisecond}}
				op, err := m.call(t.Context(), c, retry, nil)
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if op.Status != models.OperationStatusPending {
					t.Errorf("status = %s, want PENDING", op.Status)
				}

				reqs := srv.requests()
				if len(reqs) != 2 {
					t.Fatalf("requests = %d, want 2", len(reqs))
				}
				k1, k2 := reqs[0].Header.Get("Idempotency-Key"), reqs[1].Header.Get("Idempotency-Key")
				if k1 == "" || k1 != k2 {
					t.Errorf("keys = %q, %q, want the same key on retry", k1, k2)
				}
				if reqs[0].Body != m.body || reqs[1].Body != m.body {
					t.Errorf("bodies = %q, %q, want %q", reqs[0].Body, reqs[1].Body, m.body)
				}
				if c.GetOptions().Retry != nil {
					t.Error("per-call retry leaked into the client options")
				}
			})

			t.Run("api error", func(t *testing.T) {
				t.Parallel()

				srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeJSON(w, http.StatusConflict, errJSON("CONFLICT", 409, false))
				})

				op, err := m.call(t.Context(), newTestClient(srv, nil), nil, nil)
				if op != nil {
					t.Errorf("operation = %+v, want nil", op)
				}

				apiErr, ok := errors.AsType[*models.CloudAPIError](err)
				if !ok || apiErr.Code != models.CodeConflict || apiErr.Status != 409 {
					t.Fatalf("error = %v, want CONFLICT CloudAPIError", err)
				}
				if !strings.HasPrefix(err.Error(), "handle resource: ") {
					t.Errorf("error = %q, want prefix %q", err, "handle resource: ")
				}
			})

			t.Run("transport error", func(t *testing.T) {
				t.Parallel()

				boom := errors.New("boom")
				c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
					return nil, boom
				}), nil)

				op, err := m.call(t.Context(), c, nil, nil)
				if op != nil {
					t.Errorf("operation = %+v, want nil", op)
				}
				if !errors.Is(err, boom) {
					t.Errorf("error = %v, want errors.Is boom", err)
				}
			})

			t.Run("invalid response body", func(t *testing.T) {
				t.Parallel()

				srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
					writeJSON(w, http.StatusAccepted, "not json")
				})

				op, err := m.call(t.Context(), newTestClient(srv, nil), nil, nil)
				if op != nil {
					t.Errorf("operation = %+v, want nil", op)
				}
				if err == nil || !strings.Contains(err.Error(), "unmarshal response") {
					t.Errorf("error = %v, want it to contain %q", err, "unmarshal response")
				}
			})
		})
	}
}

func TestCreateResource_MarshalError(t *testing.T) {
	t.Parallel()

	type unmarshalable struct {
		C chan int `json:"c"`
	}

	srv := pendingServer(t)
	op, err := CreateResource[unmarshalable, vm](t.Context(), newTestClient(srv, nil), "/vms", &unmarshalable{C: make(chan int)}, nil)

	if op != nil {
		t.Errorf("operation = %+v, want nil", op)
	}
	if err == nil || !strings.Contains(err.Error(), "marshal body") {
		t.Errorf("error = %v, want it to contain %q", err, "marshal body")
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("requests = %d, want 0", n)
	}
}

func TestMutatingResources_AndWait(t *testing.T) {
	t.Parallel()

	for _, m := range mutations() {
		route := m.method + " " + m.path

		t.Run(m.name, func(t *testing.T) {
			t.Parallel()

			t.Run("already terminal operation is not polled", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route: {{http.StatusAccepted, opJSON("SUCCESS", vmResultExtra)}},
				})

				op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if op.Status != models.OperationStatusSuccess || op.Result == nil || op.Result.Name != "my-vm" {
					t.Errorf("operation = %+v", op)
				}
				if n := srv.count(http.MethodGet, "/operations/op-1"); n != 0 {
					t.Errorf("polls = %d, want 0", n)
				}
			})

			t.Run("polls the operation until success", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route:     {{http.StatusAccepted, opJSON("PENDING", "")}},
					pollRoute: {{http.StatusOK, opJSON("SUCCESS", vmResultExtra)}},
				})

				op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
				if err != nil {
					t.Fatalf("error = %v", err)
				}
				if op.Status != models.OperationStatusSuccess || op.Result == nil || op.Result.Name != "my-vm" {
					t.Errorf("operation = %+v, want the polled SUCCESS operation with result", op)
				}
				if n := srv.count(http.MethodGet, "/operations/op-1"); n != 1 {
					t.Errorf("polls = %d, want 1", n)
				}
				if n := srv.count(m.method, m.path); n != 1 {
					t.Errorf("mutating requests = %d, want 1", n)
				}
			})

			for _, status := range []string{"FAILED", "CANCELLED"} {
				t.Run("polled "+status+" gives ErrOperationFailed", func(t *testing.T) {
					t.Parallel()

					srv := routeServer(t, map[string][]reply{
						route:     {{http.StatusAccepted, opJSON("PENDING", "")}},
						pollRoute: {{http.StatusOK, opJSON(status, "")}},
					})

					op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
					if !errors.Is(err, ErrOperationFailed) {
						t.Errorf("error = %v, want ErrOperationFailed", err)
					}
					if op == nil || string(op.Status) != status {
						t.Errorf("operation = %+v, want status %s", op, status)
					}
				})
			}

			t.Run("terminal failed operation is not polled", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route: {{http.StatusAccepted, opJSON("FAILED", "")}},
				})

				op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
				if !errors.Is(err, ErrOperationFailed) {
					t.Errorf("error = %v, want ErrOperationFailed", err)
				}
				if op == nil || op.Status != models.OperationStatusFailed {
					t.Errorf("operation = %+v, want FAILED", op)
				}
				if n := srv.count(http.MethodGet, "/operations/op-1"); n != 0 {
					t.Errorf("polls = %d, want 0", n)
				}
			})

			t.Run("request error is wrapped", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route: {{http.StatusConflict, errJSON("CONFLICT", 409, false)}},
				})

				op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
				if op != nil {
					t.Errorf("operation = %+v, want nil", op)
				}
				if err == nil || !strings.HasPrefix(err.Error(), m.errPrefix+": handle resource: ") {
					t.Errorf("error = %v, want prefix %q", err, m.errPrefix+": handle resource: ")
				}
				if apiErr, ok := errors.AsType[*models.CloudAPIError](err); !ok || apiErr.Code != models.CodeConflict {
					t.Errorf("error = %v, want CONFLICT CloudAPIError in the chain", err)
				}
				if n := srv.count(http.MethodGet, "/operations/op-1"); n != 0 {
					t.Errorf("polls = %d, want 0", n)
				}
			})

			t.Run("per-call options are used for polling", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route:     {{http.StatusAccepted, opJSON("PENDING", "")}},
					pollRoute: {{http.StatusOK, opJSON("SUCCESS", "")}},
				})

				if _, err := m.callAndWait(t.Context(), newTestClient(srv, nil), tokenOptions("call-token")); err != nil {
					t.Fatalf("error = %v", err)
				}

				reqs := srv.requests()
				if len(reqs) != 2 {
					t.Fatalf("requests = %d, want 2", len(reqs))
				}
				for i, r := range reqs {
					if got := r.Header.Get("X-Auth-Token"); got != "call-token" {
						t.Errorf("request %d (%s %s): X-Auth-Token = %q, want call-token", i, r.Method, r.Path, got)
					}
				}
			})

			t.Run("non-retryable polling error is returned with the last operation", func(t *testing.T) {
				t.Parallel()

				srv := routeServer(t, map[string][]reply{
					route:     {{http.StatusAccepted, opJSON("PENDING", "")}},
					pollRoute: {{http.StatusNotFound, errJSON("NOT_FOUND", 404, false)}},
				})

				op, err := m.callAndWait(t.Context(), newTestClient(srv, nil), nil)
				if apiErr, ok := errors.AsType[*models.CloudAPIError](err); !ok || apiErr.Code != models.CodeNotFound {
					t.Errorf("error = %v, want NOT_FOUND CloudAPIError", err)
				}
				if op == nil || op.Status != models.OperationStatusPending {
					t.Errorf("operation = %+v, want the last known PENDING operation", op)
				}
				if n := srv.count(http.MethodGet, "/operations/op-1"); n != 1 {
					t.Errorf("polls = %d, want 1 (no retries for non-retryable errors)", n)
				}
			})
		})
	}
}

func TestReadResource(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, `{"id":"vm-1","name":"my-vm"}`)
		})

		got, err := ReadResource[vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1", nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if got == nil || got.ID != "vm-1" || got.Name != "my-vm" {
			t.Errorf("resource = %+v", got)
		}

		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/vms/vm-1" {
			t.Errorf("request = %s %s, want GET /vms/vm-1", req.Method, req.Path)
		}
		if req.Body != "" {
			t.Errorf("body = %q, want empty", req.Body)
		}
		if got := req.Header.Get("Content-Type"); got != "" {
			t.Errorf("Content-Type = %q, want empty", got)
		}
		if got := req.Header.Values("Idempotency-Key"); len(got) != 0 {
			t.Errorf("Idempotency-Key = %v, want none for reads", got)
		}
	})

	t.Run("per-call options do not leak into the client", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, `{"id":"vm-1"}`)
		})
		c := newTestClient(srv, tokenOptions("base-token"))

		if _, err := ReadResource[vm](t.Context(), c, "/vms/vm-1", &options.ReadOptions{Options: tokenOptions("call-token")}); err != nil {
			t.Fatalf("first call error = %v", err)
		}
		if _, err := ReadResource[vm](t.Context(), c, "/vms/vm-1", nil); err != nil {
			t.Fatalf("second call error = %v", err)
		}

		reqs := srv.requests()
		if got := reqs[0].Header.Get("X-Auth-Token"); got != "call-token" {
			t.Errorf("first X-Auth-Token = %q, want call-token", got)
		}
		if got := reqs[1].Header.Get("X-Auth-Token"); got != "base-token" {
			t.Errorf("second X-Auth-Token = %q, want base-token", got)
		}
	})

	t.Run("per-call retry", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, n int) {
			if n < 3 {
				writeJSON(w, http.StatusBadGateway, errJSON("UNAVAILABLE", 502, true))

				return
			}
			writeJSON(w, http.StatusOK, `{"id":"vm-1"}`)
		})

		got, err := ReadResource[vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1", &options.ReadOptions{
			Options: &options.Options{Retry: &options.Retry{Attempts: 3, Delay: time.Millisecond}},
		})
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if got.ID != "vm-1" {
			t.Errorf("resource = %+v", got)
		}
		if n := len(srv.requests()); n != 3 {
			t.Errorf("requests = %d, want 3", n)
		}
	})

	t.Run("api error", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusNotFound, errJSON("NOT_FOUND", 404, false))
		})

		got, err := ReadResource[vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1", nil)
		if got != nil {
			t.Errorf("resource = %+v, want nil", got)
		}

		apiErr, ok := errors.AsType[*models.CloudAPIError](err)
		if !ok || apiErr.Code != models.CodeNotFound {
			t.Fatalf("error = %v, want NOT_FOUND CloudAPIError", err)
		}
		if !strings.HasPrefix(err.Error(), "handle resource: ") {
			t.Errorf("error = %q, want prefix %q", err, "handle resource: ")
		}
	})

	t.Run("invalid body", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, "{broken")
		})

		got, err := ReadResource[vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1", nil)
		if got != nil {
			t.Errorf("resource = %+v, want nil", got)
		}
		if err == nil || !strings.Contains(err.Error(), "unmarshal response") {
			t.Errorf("error = %v, want it to contain %q", err, "unmarshal response")
		}
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		}), nil)

		if _, err := ReadResource[vm](t.Context(), c, "/vms/vm-1", nil); !errors.Is(err, boom) {
			t.Errorf("error = %v, want errors.Is boom", err)
		}
	})
}

func TestListResource(t *testing.T) {
	t.Parallel()

	const listBody = `{"items":[{"id":"vm-1","name":"a"},{"id":"vm-2","name":"b"}],"next_page_token":"next"}`

	t.Run("without options", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})

		list, err := ListResource[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if len(list.Items) != 2 || list.NextPageToken != "next" {
			t.Fatalf("list = %+v", list)
		}
		if list.Items[0].ID != "vm-1" || list.Items[1].Name != "b" {
			t.Errorf("items = %+v, %+v", list.Items[0], list.Items[1])
		}

		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/vms" {
			t.Errorf("request = %s %s, want GET /vms", req.Method, req.Path)
		}
		if len(req.Query) != 0 {
			t.Errorf("query = %v, want empty", req.Query)
		}
		if got := req.Header.Values("Idempotency-Key"); len(got) != 0 {
			t.Errorf("Idempotency-Key = %v, want none for reads", got)
		}
	})

	t.Run("pagination", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})

		_, err := ListResource[vm](t.Context(), newTestClient(srv, nil), "/vms", url.Values{
			"page_size":  {"25"},
			"page_token": {"a b&c"},
		}, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		q := srv.last(t).Query
		if len(q) != 2 || q.Get("page_size") != "25" || q.Get("page_token") != "a b&c" {
			t.Errorf("query = %v, want page_size=25 and page_token=\"a b&c\"", q)
		}
	})

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, `{"items":[]}`)
		})

		list, err := ListResource[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if len(list.Items) != 0 || list.NextPageToken != "" {
			t.Errorf("list = %+v, want empty", list)
		}
	})

	t.Run("per-call options do not leak into the client", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, listBody)
		})
		c := newTestClient(srv, tokenOptions("base-token"))

		if _, err := ListResource[vm](t.Context(), c, "/vms", nil, &options.ListOptions{Options: tokenOptions("call-token")}); err != nil {
			t.Fatalf("first call error = %v", err)
		}
		if _, err := ListResource[vm](t.Context(), c, "/vms", nil, nil); err != nil {
			t.Fatalf("second call error = %v", err)
		}

		reqs := srv.requests()
		if got := reqs[0].Header.Get("X-Auth-Token"); got != "call-token" {
			t.Errorf("first X-Auth-Token = %q, want call-token", got)
		}
		if got := reqs[1].Header.Get("X-Auth-Token"); got != "base-token" {
			t.Errorf("second X-Auth-Token = %q, want base-token", got)
		}
	})

	t.Run("api error", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusUnauthorized, errJSON("UNAUTHENTICATED", 401, false))
		})

		list, err := ListResource[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil)
		if list != nil {
			t.Errorf("list = %+v, want nil", list)
		}

		apiErr, ok := errors.AsType[*models.CloudAPIError](err)
		if !ok || apiErr.Code != models.CodeUnauthenticated {
			t.Fatalf("error = %v, want UNAUTHENTICATED CloudAPIError", err)
		}
		if !strings.HasPrefix(err.Error(), "handle resource: ") {
			t.Errorf("error = %q, want prefix %q", err, "handle resource: ")
		}
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		c := newClientWithDoer(base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, boom
		}), nil)

		if _, err := ListResource[vm](t.Context(), c, "/vms", nil, nil); !errors.Is(err, boom) {
			t.Errorf("error = %v, want errors.Is boom", err)
		}
	})
}

// pagesServer responds with a page by the page_token from the request, "" - first page.
func pagesServer(t *testing.T, pages map[string]reply) *testServer {
	t.Helper()

	return newTestServer(t, func(w http.ResponseWriter, r *http.Request, _ int) {
		page := pages[r.URL.Query().Get("page_token")]
		writeJSON(w, page.status, page.body)
	})
}

func TestIterResources(t *testing.T) {
	t.Parallel()

	collect := func(t *testing.T, srv *testServer, query url.Values) ([]string, error) {
		t.Helper()

		var ids []string
		for item, err := range IterResources[vm](t.Context(), newTestClient(srv, nil), "/vms", query, nil) {
			if err != nil {
				return ids, err
			}
			ids = append(ids, item.ID)
		}

		return ids, nil
	}

	pageTokens := func(srv *testServer) []string {
		var tokens []string
		for _, req := range srv.requests() {
			tokens = append(tokens, req.Query.Get("page_token"))
		}

		return tokens
	}

	t.Run("all pages", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"},{"id":"vm-2","name":"b"}],"next_page_token":"p2"}`},
			"p2": {http.StatusOK, `{"items":[],"next_page_token":"p3"}`},
			"p3": {http.StatusOK, `{"items":[{"id":"vm-3","name":"c"}]}`},
		})
		query := url.Values{"page_size": {"2"}, "name": {"a"}}

		ids, err := collect(t, srv, query)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if !slices.Equal(ids, []string{"vm-1", "vm-2", "vm-3"}) {
			t.Errorf("ids = %v, want vm-1 vm-2 vm-3", ids)
		}
		if got := pageTokens(srv); !slices.Equal(got, []string{"", "p2", "p3"}) {
			t.Errorf("page tokens = %q, want \"\" p2 p3", got)
		}
		for i, req := range srv.requests() {
			if req.Query.Get("page_size") != "2" || req.Query.Get("name") != "a" {
				t.Errorf("request %d query = %v, want page_size=2 and name=a", i+1, req.Query)
			}
		}
		if query.Has("page_token") {
			t.Errorf("query = %v, want caller query untouched", query)
		}
	})

	t.Run("single page", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"": {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}]}`},
		})

		ids, err := collect(t, srv, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if !slices.Equal(ids, []string{"vm-1"}) || len(srv.requests()) != 1 {
			t.Errorf("ids = %v, requests = %d, want vm-1 in one request", ids, len(srv.requests()))
		}
	})

	t.Run("starts from the given page token", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"p2": {http.StatusOK, `{"items":[{"id":"vm-3","name":"c"}]}`},
		})

		ids, err := collect(t, srv, url.Values{"page_token": {"p2"}})
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if !slices.Equal(ids, []string{"vm-3"}) {
			t.Errorf("ids = %v, want vm-3", ids)
		}
	})

	t.Run("repeated page token", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}],"next_page_token":"p2"}`},
			"p2": {http.StatusOK, `{"items":[{"id":"vm-2","name":"b"}],"next_page_token":"p2"}`},
		})

		ids, err := collect(t, srv, nil)
		if !errors.Is(err, ErrPageTokenRepeated) {
			t.Fatalf("error = %v, want ErrPageTokenRepeated", err)
		}

		if !slices.Equal(ids, []string{"vm-1", "vm-2"}) || len(srv.requests()) != 2 {
			t.Errorf("ids = %v, requests = %d, want vm-1 vm-2 in two requests", ids, len(srv.requests()))
		}
	})

	t.Run("api error on a later page", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}],"next_page_token":"p2"}`},
			"p2": {http.StatusUnauthorized, errJSON("UNAUTHENTICATED", 401, false)},
		})

		ids, err := collect(t, srv, nil)

		apiErr, ok := errors.AsType[*models.CloudAPIError](err)
		if !ok || apiErr.Code != models.CodeUnauthenticated {
			t.Fatalf("error = %v, want UNAUTHENTICATED CloudAPIError", err)
		}
		if !slices.Equal(ids, []string{"vm-1"}) || len(srv.requests()) != 2 {
			t.Errorf("ids = %v, requests = %d, want vm-1 in two requests", ids, len(srv.requests()))
		}
	})

	t.Run("stops when the consumer stops", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}],"next_page_token":"p2"}`},
			"p2": {http.StatusOK, `{"items":[{"id":"vm-2","name":"b"}]}`},
		})

		for range IterResources[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil) {
			break
		}

		if got := len(srv.requests()); got != 1 {
			t.Errorf("requests = %d, want 1", got)
		}
	})
}

func TestWaitForOperation(t *testing.T) {
	t.Parallel()

	t.Run("terminal operation is returned without requests", func(t *testing.T) {
		t.Parallel()

		for _, status := range []models.OperationStatus{
			models.OperationStatusSuccess,
			models.OperationStatusFailed,
			models.OperationStatusCancelled,
		} {
			srv := routeServer(t, nil)
			op := &models.Operation[vm]{OperationID: "op-1", Status: status}

			got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), op, nil)

			if got != op {
				t.Errorf("%s: returned operation is not the passed one", status)
			}
			if failed := status != models.OperationStatusSuccess; errors.Is(err, ErrOperationFailed) != failed {
				t.Errorf("%s: error = %v, want ErrOperationFailed = %t", status, err, failed)
			}
			if status == models.OperationStatusSuccess && err != nil {
				t.Errorf("%s: error = %v, want nil", status, err)
			}
			if n := len(srv.requests()); n != 0 {
				t.Errorf("%s: requests = %d, want 0", status, n)
			}
		}
	})

	t.Run("first poll has no delay", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("SUCCESS", vmResultExtra)}},
		})
		op := pendingOp()

		start := time.Now()
		got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), op, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if got == op || got.Status != models.OperationStatusSuccess || got.Result == nil || got.Result.Name != "my-vm" {
			t.Errorf("operation = %+v, want a new SUCCESS operation with result", got)
		}
		if elapsed := time.Since(start); elapsed > 900*time.Millisecond {
			t.Errorf("elapsed = %v, want the first poll without the 1s delay", elapsed)
		}
		if n := srv.count(http.MethodGet, "/operations/op-1"); n != 1 {
			t.Errorf("polls = %d, want 1", n)
		}
	})

	t.Run("waits one second between polls", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {
				{http.StatusOK, opJSON("IN_PROGRESS", "")},
				{http.StatusOK, opJSON("SUCCESS", vmResultExtra)},
			},
		})

		start := time.Now()
		got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), pendingOp(), nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if got.Status != models.OperationStatusSuccess {
			t.Errorf("status = %s, want SUCCESS", got.Status)
		}
		if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
			t.Errorf("elapsed = %v, want at least ~1s between polls", elapsed)
		}
		if n := srv.count(http.MethodGet, "/operations/op-1"); n != 2 {
			t.Errorf("polls = %d, want 2", n)
		}
	})

	t.Run("retryable api error is retried", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {
				{http.StatusServiceUnavailable, errJSON("UNAVAILABLE", 503, true)},
				{http.StatusOK, opJSON("SUCCESS", "")},
			},
		})

		got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), pendingOp(), nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if got.Status != models.OperationStatusSuccess {
			t.Errorf("status = %s, want SUCCESS", got.Status)
		}
		if n := srv.count(http.MethodGet, "/operations/op-1"); n != 2 {
			t.Errorf("polls = %d, want 2", n)
		}
	})

	t.Run("non-retryable api error stops waiting", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusForbidden, errJSON("PERMISSION_DENIED", 403, false)}},
		})
		op := pendingOp()

		got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), op, nil)

		if apiErr, ok := errors.AsType[*models.CloudAPIError](err); !ok || apiErr.Code != models.CodePermissionDenied {
			t.Errorf("error = %v, want PERMISSION_DENIED CloudAPIError", err)
		}
		if got != op {
			t.Errorf("operation = %+v, want the passed operation", got)
		}
		if n := srv.count(http.MethodGet, "/operations/op-1"); n != 1 {
			t.Errorf("polls = %d, want 1", n)
		}
	})

	t.Run("failed operation", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("FAILED", "")}},
		})

		got, err := WaitForOperation(t.Context(), newTestClient(srv, nil), pendingOp(), nil)
		if !errors.Is(err, ErrOperationFailed) {
			t.Errorf("error = %v, want ErrOperationFailed", err)
		}
		if got == nil || got.Status != models.OperationStatusFailed {
			t.Errorf("operation = %+v, want FAILED", got)
		}
	})

	t.Run("options are applied to polling", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("SUCCESS", "")}},
		})
		c := newTestClient(srv, tokenOptions("base-token"))

		if _, err := WaitForOperation(t.Context(), c, pendingOp(), tokenOptions("poll-token")); err != nil {
			t.Fatalf("error = %v", err)
		}
		if got := srv.last(t).Header.Get("X-Auth-Token"); got != "poll-token" {
			t.Errorf("X-Auth-Token = %q, want poll-token", got)
		}
		if got := *c.GetOptions().GetToken(); got != "base-token" {
			t.Errorf("client token = %q, want base-token", got)
		}
	})

	t.Run("client options are used when no options are passed", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("SUCCESS", "")}},
		})

		if _, err := WaitForOperation(t.Context(), newTestClient(srv, tokenOptions("base-token")), pendingOp(), nil); err != nil {
			t.Fatalf("error = %v", err)
		}
		if got := srv.last(t).Header.Get("X-Auth-Token"); got != "base-token" {
			t.Errorf("X-Auth-Token = %q, want base-token", got)
		}
	})

	t.Run("context deadline while waiting returns the last known operation", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("IN_PROGRESS", "")}},
		})
		ctx, cancel := context.WithTimeout(t.Context(), waitCtxTimeout)
		defer cancel()

		got, err := WaitForOperation(ctx, newTestClient(srv, nil), pendingOp(), nil)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want context.DeadlineExceeded", err)
		}
		if got == nil || got.Status != models.OperationStatusInProgress {
			t.Errorf("operation = %+v, want the last polled IN_PROGRESS operation", got)
		}
		if n := srv.count(http.MethodGet, "/operations/op-1"); n != 1 {
			t.Errorf("polls = %d, want 1", n)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, opJSON("SUCCESS", "")}},
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		op := pendingOp()

		got, err := WaitForOperation(ctx, newTestClient(srv, nil), op, nil)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
		if got != op {
			t.Errorf("operation = %+v, want the passed operation", got)
		}
	})

	t.Run("transport errors are retried until the context is done", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{handler: func(*http.Request, int) (*http.Response, error) {
			return nil, errors.New("connection reset")
		}}
		ctx, cancel := context.WithTimeout(t.Context(), waitCtxTimeout)
		defer cancel()
		op := pendingOp()

		got, err := WaitForOperation(ctx, newClientWithDoer(d, nil), op, nil)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want context.DeadlineExceeded", err)
		}
		if got != op {
			t.Errorf("operation = %+v, want the passed operation", got)
		}
		if n := len(d.requests()); n != 1 {
			t.Errorf("polls = %d, want 1", n)
		}
	})

	t.Run("unparseable response is retried until the context is done", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, "not json"}},
		})
		ctx, cancel := context.WithTimeout(t.Context(), waitCtxTimeout)
		defer cancel()
		op := pendingOp()

		got, err := WaitForOperation(ctx, newTestClient(srv, nil), op, nil)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want context.DeadlineExceeded", err)
		}
		if got != op {
			t.Errorf("operation = %+v, want the passed operation", got)
		}
	})

	t.Run("response without status does not replace the operation", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			pollRoute: {{http.StatusOK, `{}`}},
		})
		ctx, cancel := context.WithTimeout(t.Context(), waitCtxTimeout)
		defer cancel()
		op := pendingOp()

		got, err := WaitForOperation(ctx, newTestClient(srv, nil), op, nil)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want context.DeadlineExceeded", err)
		}
		if got != op {
			t.Errorf("operation = %+v, want the passed operation", got)
		}
	})

	t.Run("invalid operation id", func(t *testing.T) {
		t.Parallel()

		d := &fakeDoer{}
		op := &models.Operation[vm]{OperationID: "%zz", Status: models.OperationStatusPending}

		got, err := WaitForOperation(t.Context(), newClientWithDoer(d, nil), op, nil)

		if got != nil {
			t.Errorf("operation = %+v, want nil", got)
		}
		if err == nil || !strings.Contains(err.Error(), "make request") {
			t.Errorf("error = %v, want it to contain %q", err, "make request")
		}
		if n := len(d.requests()); n != 0 {
			t.Errorf("requests = %d, want 0", n)
		}
	})
}

func TestListAllResources(t *testing.T) {
	t.Parallel()

	t.Run("all pages", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}],"next_page_token":"p2"}`},
			"p2": {http.StatusOK, `{"items":[{"id":"vm-2","name":"b"}]}`},
		})

		vms, err := ListAllResources[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}

		if len(vms) != 2 || vms[0].ID != "vm-1" || vms[1].ID != "vm-2" {
			t.Errorf("vms = %+v, want vm-1 vm-2", vms)
		}
	})

	t.Run("error on a later page drops collected items", func(t *testing.T) {
		t.Parallel()

		srv := pagesServer(t, map[string]reply{
			"":   {http.StatusOK, `{"items":[{"id":"vm-1","name":"a"}],"next_page_token":"p2"}`},
			"p2": {http.StatusUnauthorized, errJSON("UNAUTHENTICATED", 401, false)},
		})

		vms, err := ListAllResources[vm](t.Context(), newTestClient(srv, nil), "/vms", nil, nil)
		if _, ok := errors.AsType[*models.CloudAPIError](err); !ok || vms != nil {
			t.Errorf("vms = %+v, error = %v, want nil and CloudAPIError", vms, err)
		}
	})
}
