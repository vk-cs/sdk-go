package decorators

import (
	"net/http"

	"github.com/vk-cs/sdk-go/base"
)

type Decorator func(next base.HTTPClient) base.HTTPClient

type HTTPRoundTripper struct {
	doer base.HTTPClient
}

func (d *HTTPRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return d.doer.Do(r)
}
