package options

import (
	"net/http"
)

func DefaultOptions() *Options {
	return &Options{Doer: http.DefaultClient}
}

func MergeOptions(dst, src *Options) *Options {
	dst = dst.Clone()
	if src == nil {
		return dst
	}

	src = src.Clone()
	if dst == nil {
		return src
	}

	if src.Endpoint != nil {
		dst.Endpoint = src.Endpoint
	}

	if src.UserAgent != nil {
		dst.UserAgent = src.UserAgent
	}

	if src.GetDoer() != nil {
		dst.Doer = src.GetDoer()
	}

	if src.Auth != nil {
		dst.Auth = src.Auth
	}

	if src.Timeout != nil {
		if *src.Timeout > 0 {
			dst.Timeout = new(*src.Timeout)
		} else {
			dst.Timeout = nil
		}
	}

	if src.Retry != nil {
		if dst.Retry == nil {
			dst.Retry = new(Retry)
		}

		if src.Retry.Attempts > 0 {
			dst.Retry.Attempts = src.Retry.Attempts
		} else {
			dst.Retry.Attempts = 1
		}

		dst.Retry.Delay = max(src.Retry.Delay, 0)
	}

	if src.Logging != nil {
		dst.Logging = src.Logging
	}

	return dst
}
