package decorators

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/vk-cs/sdk-go/base"
)

func WithLogging(logger base.Logger, level slog.Level) Decorator {
	return func(next base.HTTPClient) base.HTTPClient {
		return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			start := time.Now()

			resp, err := next.Do(r)
			if err != nil {
				logger.Log(r.Context(), level, "request:",
					"method", r.Method, "path", r.URL.Path, "error", err.Error(), "took", time.Since(start))
			} else {
				logger.Log(r.Context(), level, "request:",
					"method", r.Method, "path", r.URL.Path, "code", resp.StatusCode, "took", time.Since(start))
			}

			return resp, err
		})
	}
}
