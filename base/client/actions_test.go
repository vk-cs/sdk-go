package client

import (
	"errors"
	"net/http"
	"testing"

	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

type uploadInput struct {
	ImageName string `json:"image_name"`
}

type uploadOutput struct {
	ImageID string `json:"image_id"`
}

type summary struct {
	TotalCount int `json:"total_count"`
}

func TestActionResource(t *testing.T) {
	t.Parallel()

	t.Run("posts input to the action path with idempotency key", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusAccepted, opJSON("PENDING", `,"action":"uploadToImage"`))
		})

		op, err := ActionResource[uploadInput, uploadOutput](
			t.Context(), newTestClient(srv, nil), "/vms/vm-1:uploadToImage", &uploadInput{ImageName: "img"}, nil,
		)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if op.Action != "uploadToImage" || op.Status != models.OperationStatusPending {
			t.Errorf("operation = %+v", op)
		}

		req := srv.last(t)
		if req.Method != http.MethodPost || req.Path != "/vms/vm-1:uploadToImage" {
			t.Errorf("request = %s %s", req.Method, req.Path)
		}

		if req.Body != `{"image_name":"img"}` {
			t.Errorf("body = %q", req.Body)
		}
		if got := req.Header.Values("Idempotency-Key"); len(got) != 1 || !idemKeyFormat.MatchString(got[0]) {
			t.Errorf("Idempotency-Key = %v", got)
		}
	})

	t.Run("nil body sends no body", func(t *testing.T) {
		t.Parallel()

		srv := pendingServer(t)

		if _, err := ActionResource[uploadInput, vm](t.Context(), newTestClient(srv, nil), "/vms:reboot", nil, nil); err != nil {
			t.Fatalf("error = %v", err)
		}

		req := srv.last(t)
		if req.Path != "/vms:reboot" || req.Body != "" || req.Header.Get("Content-Type") != "" {
			t.Errorf("request = %s, body %q, Content-Type %q", req.Path, req.Body, req.Header.Get("Content-Type"))
		}
	})

	t.Run("explicit idempotency key", func(t *testing.T) {
		t.Parallel()

		srv := pendingServer(t)
		opts := &options.ActionOptions{IdempotencyKey: ptr("my-idmp")}

		if _, err := ActionResource[uploadInput, vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1:reboot", nil, opts); err != nil {
			t.Fatalf("error = %v", err)
		}
		if got := srv.last(t).Header.Values("Idempotency-Key"); len(got) != 1 || got[0] != "my-idmp" {
			t.Errorf("Idempotency-Key = %v, want [my-idmp]", got)
		}
	})

	t.Run("api error", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusNotImplemented, errJSON("NOT_IMPLEMENTED", 501, false))
		})

		op, err := ActionResource[uploadInput, vm](t.Context(), newTestClient(srv, nil), "/vms/vm-1:reboot", nil, nil)
		if op != nil {
			t.Errorf("operation = %+v, want nil", op)
		}
		if apiErr, ok := errors.AsType[*models.CloudAPIError](err); !ok || apiErr.Status != 501 {
			t.Errorf("error = %v, want 501 CloudAPIError", err)
		}
	})
}

func TestActionResourceAndWait(t *testing.T) {
	t.Parallel()

	t.Run("polls until success with typed output", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			"POST /vms/vm-1:uploadToImage": {{http.StatusAccepted, opJSON("PENDING", "")}},
			pollRoute:                      {{http.StatusOK, opJSON("SUCCESS", `,"result":{"image_id":"img-1"}`)}},
		})

		op, err := ActionResourceAndWait[uploadInput, uploadOutput](
			t.Context(), newTestClient(srv, nil), "/vms/vm-1:uploadToImage", &uploadInput{ImageName: "img"}, nil,
		)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if op.Result == nil || op.Result.ImageID != "img-1" {
			t.Errorf("operation = %+v", op)
		}
	})

	t.Run("partially failed returns operation with result and error", func(t *testing.T) {
		t.Parallel()

		srv := routeServer(t, map[string][]reply{
			"POST /vms:reboot": {{http.StatusAccepted, opJSON("PENDING", "")}},
			pollRoute: {{http.StatusOK, opJSON("PARTIALLY_FAILED",
				`,"result":{"id":"vm-1","name":"ok"},"error":{"code":"INTERNAL","message":"partial","status":500}`)}},
		})

		op, err := ActionResourceAndWait[uploadInput, vm](t.Context(), newTestClient(srv, nil), "/vms:reboot", nil, nil)
		if !errors.Is(err, ErrOperationFailed) {
			t.Fatalf("error = %v, want ErrOperationFailed", err)
		}
		if op == nil || op.Status != models.OperationStatusPartiallyFailed || op.Result == nil || op.Error == nil {
			t.Errorf("operation = %+v", op)
		}
	})
}

func TestReadActionResource(t *testing.T) {
	t.Parallel()

	t.Run("gets the action path with query and parses output", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, `{"total_count":3}`)
		})

		out, err := ReadActionResource[summary](t.Context(), newTestClient(srv, nil), "/vms:summary?id=a&id=b", nil)
		if err != nil {
			t.Fatalf("error = %v", err)
		}
		if out.TotalCount != 3 {
			t.Errorf("output = %+v", out)
		}

		req := srv.last(t)
		if req.Method != http.MethodGet || req.Path != "/vms:summary" {
			t.Errorf("request = %s %s", req.Method, req.Path)
		}
		if got := req.Query["id"]; len(got) != 2 || got[0] != "a" || got[1] != "b" {
			t.Errorf("query id = %v", got)
		}
		if got := req.Header.Values("Idempotency-Key"); len(got) != 0 {
			t.Errorf("Idempotency-Key = %v, want none on read", got)
		}
	})

	t.Run("no query", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t, func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, http.StatusOK, `{"total_count":0}`)
		})

		if _, err := ReadActionResource[summary](t.Context(), newTestClient(srv, nil), "/vms/vm-1:console", nil); err != nil {
			t.Fatalf("error = %v", err)
		}
		if req := srv.last(t); req.Path != "/vms/vm-1:console" || len(req.Query) != 0 {
			t.Errorf("request = %s ?%v", req.Path, req.Query)
		}
	})
}
