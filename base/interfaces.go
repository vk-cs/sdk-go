package base

import (
	"context"
	"log/slog"
	"net/http"
)

type Logger interface {
	Log(ctx context.Context, level slog.Level, msg string, args ...any)
}

type HTTPClient interface {
	Do(r *http.Request) (*http.Response, error)
}
