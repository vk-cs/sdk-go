package decorators

import (
	"io"
	"net/http"
	"strings"
	"sync"
)

// newResponse creates a fresh response; each mock call needs a new one because Body is single-use.
func newResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// trackedBody - response body that remembers when it was closed.
type trackedBody struct {
	io.Reader

	mu     sync.Mutex
	closed int
}

func newTrackedBody(content string) *trackedBody {
	return &trackedBody{Reader: strings.NewReader(content)}
}

func (b *trackedBody) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.closed++

	return nil
}

func (b *trackedBody) closeCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.closed
}
