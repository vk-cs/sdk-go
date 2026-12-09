package options

import (
	"time"

	"github.com/vk-cs/sdk-go/base"
)

const DefaultEndpoint = "https://msk.cloud.vk.ru/cloud-api/v1"

type Options struct {
	Endpoint  *string
	UserAgent *string
	Doer      base.HTTPClient
	Auth      *Authentication
	Timeout   *time.Duration
	Retry     *Retry
	Logging   *Logging
}

func (o *Options) GetEndpoint() string {
	if o != nil && o.Endpoint != nil {
		return *o.Endpoint
	}

	return ""
}

func (o *Options) GetUserAgent() string {
	if o != nil && o.UserAgent != nil {
		return *o.UserAgent
	}

	return ""
}

func (o *Options) GetDoer() base.HTTPClient {
	if o != nil && o.Doer != nil {
		return o.Doer
	}

	return nil
}

func (o *Options) GetToken() *string {
	if o != nil && o.Auth != nil && o.Auth.Token != nil {
		return o.Auth.Token
	}

	return nil
}

func (o *Options) GetCreds() *Credentials {
	if o != nil && o.Auth != nil && o.Auth.Creds != nil {
		return o.Auth.Creds
	}

	return nil
}

func (o *Options) GetLogger() base.Logger {
	if o != nil && o.Logging != nil {
		return o.Logging.Logger
	}

	return nil
}

func (o *Options) Clone() *Options {
	if o == nil {
		return nil
	}

	clone := &Options{Doer: o.GetDoer()}
	if o.Endpoint != nil {
		clone.Endpoint = new(*o.Endpoint)
	}
	if o.UserAgent != nil {
		clone.UserAgent = new(*o.UserAgent)
	}
	if o.Auth != nil {
		clone.Auth = &Authentication{}
		if o.GetToken() != nil {
			clone.Auth.Token = new(*o.GetToken())
		}
		if o.Auth.Creds != nil {
			clone.Auth.Creds = new(*o.Auth.Creds)
		}
	}
	if o.Timeout != nil {
		clone.Timeout = new(*o.Timeout)
	}
	if o.Retry != nil {
		clone.Retry = new(*o.Retry)
	}
	if o.Logging != nil {
		clone.Logging = new(*o.Logging)
	}

	return clone
}
