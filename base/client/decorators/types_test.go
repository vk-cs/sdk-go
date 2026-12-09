package decorators

import (
	"errors"
	"net/http"
	"testing"

	"github.com/vk-cs/sdk-go/base"
)

func TestHTTPRoundTripper_RoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("delegates to doer", func(t *testing.T) {
		t.Parallel()

		wantReq, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		wantResp := newResponse(http.StatusAccepted, "")

		var gotReq *http.Request
		rt := &HTTPRoundTripper{doer: base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			gotReq = r

			return wantResp, nil
		})}

		resp, err := rt.RoundTrip(wantReq)
		if err != nil {
			t.Fatalf("RoundTrip() error = %v", err)
		}
		if gotReq != wantReq {
			t.Error("request was not passed to the doer")
		}
		if resp != wantResp {
			t.Error("response was not returned from the doer")
		}
	})

	t.Run("propagates error", func(t *testing.T) {
		t.Parallel()

		wantErr := errors.New("boom")
		rt := &HTTPRoundTripper{doer: base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return nil, wantErr
		})}

		req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		if _, err := rt.RoundTrip(req); !errors.Is(err, wantErr) {
			t.Errorf("RoundTrip() error = %v, want %v", err, wantErr)
		}
	})

	t.Run("works as http.RoundTripper in http.Client", func(t *testing.T) {
		t.Parallel()

		var rt http.RoundTripper = &HTTPRoundTripper{doer: base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
			return newResponse(http.StatusTeapot, "tea"), nil
		})}

		client := &http.Client{Transport: rt}
		resp, err := client.Get("http://api.test/")
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusTeapot {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusTeapot)
		}
	})
}

func TestDecorator_Composition(t *testing.T) {
	t.Parallel()

	// Decorator - is a regular wrapper function: order of application determines order of calls.
	var order []string
	mk := func(name string) Decorator {
		return func(next base.HTTPClient) base.HTTPClient {
			return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
				order = append(order, name)

				return next.Do(r)
			})
		}
	}

	var client base.HTTPClient = base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
		order = append(order, "doer")

		return newResponse(http.StatusOK, ""), nil
	})
	for _, d := range []Decorator{mk("inner"), mk("middle"), mk("outer")} {
		client = d(client)
	}

	req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
	if err := doAndClose(t, client, req); err != nil {
		t.Fatal(err)
	}

	want := []string{"outer", "middle", "inner", "doer"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}
