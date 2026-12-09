package decorators

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/maypok86/otter/v2"

	"github.com/vk-cs/sdk-go/base"
)

const (
	authTokenHeader = "X-Auth-Token"
)

// TODO: improve
var keystoneCache = otter.Must(&otter.Options[string, string]{
	MaximumSize:      10_000,
	ExpiryCalculator: otter.ExpiryCreating[string, string](time.Hour - time.Minute),
})

func WithAuthToken(token string) Decorator {
	return func(next base.HTTPClient) base.HTTPClient {
		return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			r = r.Clone(r.Context())
			r.Header.Set(authTokenHeader, token)

			return next.Do(r)
		})
	}
}

func WithCredentials(keystoneURL, username, password, projectID, domain string) Decorator {
	return func(next base.HTTPClient) base.HTTPClient {
		keystoneURL = strings.TrimRight(keystoneURL, "/")
		if domain == "" {
			domain = "users"
		}

		keystoneCacheKey := func() string {
			h := sha256.New()
			for _, s := range []string{keystoneURL, username, password, projectID, domain} {
				h.Write([]byte(s))
				h.Write([]byte{0})
			}
			return hex.EncodeToString(h.Sum(nil))
		}

		inBody := fmt.Sprintf(
			`{
					  "auth": {
						"identity": {
						  "methods": [
							"password"
						  ],
						  "password": {
							"user": {
							  "name": %q,
							  "password": %q,
							  "domain": {
								"id": %q
							  }
							}
						  }
						},
						"scope": {
						  "project": {
							"id": %q
						  }
						}
					  }
					}`, username, password, domain, projectID)

		return base.HTTPClientFunc(func(r *http.Request) (*http.Response, error) {
			r = r.Clone(r.Context())

			// get from cache
			cacheKey := keystoneCacheKey()
			if token, ok := keystoneCache.GetIfPresent(cacheKey); ok {
				// set to header
				r.Header.Set(authTokenHeader, token)

				return next.Do(r)
			}

			// get from keystone
			req, err := http.NewRequestWithContext(
				r.Context(),
				http.MethodPost,
				keystoneURL+"/v3/auth/tokens",
				bytes.NewBufferString(inBody),
			)
			if err != nil {
				return nil, fmt.Errorf("keystone: create request: %w", err)
			}
			req.Header.Set("Accept", "application/json; charset=utf-8")
			req.Header.Set("Content-Type", "application/json; charset=utf-8")

			resp, err := next.Do(req)
			if err != nil {
				return nil, fmt.Errorf("keystone: do request: %w", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusCreated {
				if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
					return nil, fmt.Errorf("%w: %w", ErrKeystoneAuthForbidden, HTTPStatusCodeError{resp.StatusCode})
				}

				return nil, fmt.Errorf("%w: %w", ErrKeystoneAuthFailed, HTTPStatusCodeError{resp.StatusCode})
			}

			token := resp.Header.Get("X-Subject-Token")
			if token == "" {
				return nil, fmt.Errorf("keystone: empty token")
			}

			// set to cache
			keystoneCache.Set(cacheKey, token)

			// set to header
			r.Header.Set(authTokenHeader, token)

			return next.Do(r)
		})
	}
}
