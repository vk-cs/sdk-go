package base

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"runtime/debug"
	"strings"
)

type HTTPClientFunc func(r *http.Request) (*http.Response, error)

func (f HTTPClientFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

type MultiCloserFunc func(next io.Closer) io.Closer

type CloserFunc func() error

func (f CloserFunc) Close() error {
	return f()
}

func RandomIdempotencyKey() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("failed to generate idempotency key: %w", err))
	}

	return hex.EncodeToString(b)
}

func UserAgent(useragent, service string) string {
	var parts []string
	for _, module := range ImportedModules() {
		name, _, _ := strings.Cut(module, "/")
		if name == "base" || name == "cloudapi" || name == service {
			parts = append(parts, "vkc-sdk-go-"+module)
		}
	}
	parts = append(parts, fmt.Sprintf("(%s; %s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH))
	if useragent != "" {
		parts = append(parts, useragent)
	}

	return strings.Join(parts, " ")
}

func ImportedModules() []string {
	const basePath = "github.com/vk-cs/sdk-go"

	var modules []string
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if module, ok := strings.CutPrefix(dep.Path, basePath); ok {
				module = strings.TrimPrefix(module, "/")
				module = strings.TrimPrefix(module, "services/")

				modules = append(modules, fmt.Sprintf("%s/%s", module, dep.Version))
			}
		}
	}

	return modules
}
