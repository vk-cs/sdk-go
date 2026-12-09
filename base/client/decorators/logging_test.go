package decorators

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/vk-cs/sdk-go/base"
)

type logRecord struct {
	ctx   context.Context
	level slog.Level
	msg   string
	args  []any
}

// argsMap converts a flat list of key, value, ... into a map.
func (r logRecord) argsMap(t *testing.T) map[string]any {
	t.Helper()

	if len(r.args)%2 != 0 {
		t.Fatalf("odd number of log args: %v", r.args)
	}

	m := make(map[string]any, len(r.args)/2)
	for i := 0; i < len(r.args); i += 2 {
		key, ok := r.args[i].(string)
		if !ok {
			t.Fatalf("log arg key %v is not a string", r.args[i])
		}
		m[key] = r.args[i+1]
	}

	return m
}

type recordingLogger struct {
	mu      sync.Mutex
	records []logRecord
}

func (l *recordingLogger) Log(ctx context.Context, level slog.Level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.records = append(l.records, logRecord{ctx: ctx, level: level, msg: msg, args: args})
}

func (l *recordingLogger) all() []logRecord {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]logRecord(nil), l.records...)
}

func TestWithLogging_Success(t *testing.T) {
	t.Parallel()

	logger := &recordingLogger{}
	wantResp := newResponse(http.StatusCreated, "")
	next := base.HTTPClientFunc(func(*http.Request) (*http.Response, error) { return wantResp, nil })

	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "marker")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://api.test/vms?page_size=10", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := WithLogging(logger, slog.LevelWarn)(next).Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if resp != wantResp {
		t.Error("response must be returned as is")
	}

	records := logger.all()
	if len(records) != 1 {
		t.Fatalf("log records = %d, want 1", len(records))
	}

	rec := records[0]
	if rec.level != slog.LevelWarn {
		t.Errorf("level = %v, want %v", rec.level, slog.LevelWarn)
	}
	if rec.msg != "request:" {
		t.Errorf("msg = %q, want %q", rec.msg, "request:")
	}
	if rec.ctx.Value(key{}) != "marker" {
		t.Error("request context must be passed to the logger")
	}

	args := rec.argsMap(t)
	if args["method"] != http.MethodPost {
		t.Errorf("method = %v, want POST", args["method"])
	}
	if args["path"] != "/vms" {
		t.Errorf("path = %v, want /vms (without query)", args["path"])
	}
	if args["code"] != http.StatusCreated {
		t.Errorf("code = %v, want %d", args["code"], http.StatusCreated)
	}
	if took, ok := args["took"].(time.Duration); !ok || took < 0 {
		t.Errorf("took = %v, want non-negative time.Duration", args["took"])
	}
	if _, ok := args["error"]; ok {
		t.Error("error must not be logged on success")
	}
}

func TestWithLogging_Error(t *testing.T) {
	t.Parallel()

	logger := &recordingLogger{}
	wantErr := errors.New("connection reset")
	next := base.HTTPClientFunc(func(*http.Request) (*http.Response, error) { return nil, wantErr })

	req, err := http.NewRequest(http.MethodGet, "http://api.test/vms/1", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := WithLogging(logger, slog.LevelInfo)(next).Do(req)
	if resp != nil {
		t.Errorf("resp = %v, want nil", resp)
	}
	if !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}

	records := logger.all()
	if len(records) != 1 {
		t.Fatalf("log records = %d, want 1", len(records))
	}

	rec := records[0]
	if rec.level != slog.LevelInfo {
		t.Errorf("level = %v, want %v", rec.level, slog.LevelInfo)
	}

	args := rec.argsMap(t)
	if args["method"] != http.MethodGet || args["path"] != "/vms/1" {
		t.Errorf("method/path = %v %v", args["method"], args["path"])
	}
	if args["error"] != "connection reset" {
		t.Errorf("error = %v, want %q", args["error"], "connection reset")
	}
	if _, ok := args["code"]; ok {
		t.Error("code must not be logged on error")
	}
	if _, ok := args["took"].(time.Duration); !ok {
		t.Errorf("took = %v, want time.Duration", args["took"])
	}
}

func TestWithLogging_LogsEveryRequest(t *testing.T) {
	t.Parallel()

	logger := &recordingLogger{}
	next := base.HTTPClientFunc(func(*http.Request) (*http.Response, error) {
		return newResponse(http.StatusOK, ""), nil
	})
	client := WithLogging(logger, slog.LevelDebug)(next)

	for range 3 {
		req, _ := http.NewRequest(http.MethodGet, "http://api.test/", nil)
		if err := doAndClose(t, client, req); err != nil {
			t.Fatal(err)
		}
	}

	if got := len(logger.all()); got != 3 {
		t.Errorf("log records = %d, want 3", got)
	}
}
