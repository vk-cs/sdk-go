package decorators

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/vk-cs/sdk-go/base"
)

func WithTimeout(timeout time.Duration) Decorator {
	return func(next base.HTTPClient) base.HTTPClient {
		return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			ctx, cancel := context.WithTimeout(r.Context(), timeout)

			resp, err := next.Do(r.WithContext(ctx))
			if err != nil {
				cancel()
			} else {
				resp.Body = struct {
					io.Reader
					io.Closer
				}{
					Reader: resp.Body,
					Closer: base.MultiCloserFunc(func(next io.Closer) io.Closer {
						return base.CloserFunc(func() error {
							cancel()

							return next.Close()
						})
					})(resp.Body),
				}
			}

			return resp, err
		})
	}
}
