package decorators

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"github.com/vk-cs/sdk-go/base"
)

func WithRetry(attempts int, delay time.Duration) Decorator {
	return func(next base.HTTPClient) base.HTTPClient {
		client := retryablehttp.NewClient()
		client.Logger = nil
		client.RetryMax = attempts - 1
		client.RetryWaitMin = delay / 2
		client.RetryWaitMax = delay
		client.HTTPClient = &http.Client{Transport: &HTTPRoundTripper{doer: next}}
		client.ErrorHandler = retryablehttp.PassthroughErrorHandler
		client.CheckRetry = func(ctx context.Context, resp *http.Response, err error) (bool, error) {
			if errors.Is(err, ErrKeystoneAuthForbidden) {
				return false, err
			}
			if err, ok := errors.AsType[HTTPStatusCodeError](err); ok {
				return err.StatusCode >= http.StatusInternalServerError || err.StatusCode == http.StatusTooManyRequests, nil
			}

			return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
		}

		return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			req, err := retryablehttp.FromRequest(r)
			if err != nil {
				return nil, fmt.Errorf("create retry request: %w", err)
			}

			return client.Do(req)
		})
	}
}
