package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/vk-cs/sdk-go/base"
	"github.com/vk-cs/sdk-go/base/client/decorators"
	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

type Client struct {
	endpoint  string
	useragent string
	options   *options.Options
	doer      base.HTTPClient
}

func NewClient(opts *options.Options) *Client {
	endpoint := options.DefaultEndpoint
	if opts.GetEndpoint() != "" {
		endpoint = opts.GetEndpoint()
	}

	client := &Client{
		endpoint:  strings.TrimRight(endpoint, "/"),
		useragent: opts.GetUserAgent(),
		options:   options.MergeOptions(options.DefaultOptions(), opts),
	}
	client.applyOptions(client.GetOptions())

	return client
}

func CloneClient(client *Client) *Client {
	return &Client{
		endpoint:  client.endpoint,
		useragent: client.useragent,
		options:   client.GetOptions().Clone(),
		doer:      client.doer,
	}
}

func CloneClientWithOptions(client *Client, opts *options.Options) *Client {
	tmpClient := CloneClient(client)
	tmpClient.applyOptions(opts)

	return tmpClient
}

func (c *Client) handleResource(ctx context.Context, method, path string, body any, headers http.Header, out any) error {
	req, err := c.MakeRequest(ctx, method, path, body, headers)
	if err != nil {
		return fmt.Errorf("make request: %w", err)
	}

	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return c.ParseResource(resp, out)
}

func (c *Client) ParseResource(resp *http.Response, out any) error {
	if resp.StatusCode >= http.StatusBadRequest {
		if apiError := models.ParseCloudAPIError(resp.Body); apiError != nil {
			return apiError
		}

		return &models.CloudAPIError{Status: resp.StatusCode}
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("unmarshal response: %w", err)
	}

	return nil
}

func (c *Client) GetOperation(ctx context.Context, id string, opts *options.GetOperationOptions, out any) error {
	tmpClient := CloneClientWithOptions(c, options.MergeOptions(c.GetOptions(), opts.GetOptions()))

	req, err := c.MakeRequest(ctx, http.MethodGet, "/operations/"+id, nil, nil)
	if err != nil {
		return fmt.Errorf("make request: %w", err)
	}

	resp, err := tmpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return c.ParseOperation(resp, out)
}

func (c *Client) ParseOperation(resp *http.Response, out any) error {
	if resp.StatusCode != http.StatusOK {
		if apiError := models.ParseCloudAPIError(resp.Body); apiError != nil {
			return apiError
		}

		return &models.CloudAPIError{Status: resp.StatusCode}
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("unmarshal response: %w", err)
	}

	return nil
}

func (c *Client) ListOperations(ctx context.Context, opts *options.ListOperationsOptions, out any) error {
	tmpClient := CloneClientWithOptions(c, options.MergeOptions(c.GetOptions(), opts.GetOptions()))

	params := make(url.Values)
	AddPaginationToURLValues(params, opts.GetPageSize(), opts.GetPageToken())
	AddOperationsFilterToURLValues(params, opts.GetStatus(), opts.GetResourceType())

	req, err := c.MakeRequest(ctx, http.MethodGet, "/operations?"+params.Encode(), nil, nil)
	if err != nil {
		return fmt.Errorf("make request: %w", err)
	}

	resp, err := tmpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return c.ParseOperations(resp, out)
}

func (c *Client) ParseOperations(resp *http.Response, out any) error {
	if resp.StatusCode != http.StatusOK {
		if apiError := models.ParseCloudAPIError(resp.Body); apiError != nil {
			return apiError
		}

		return &models.CloudAPIError{Status: resp.StatusCode}
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("unmarshal response: %w", err)
	}

	return nil
}

func (c *Client) Do(r *http.Request) (*http.Response, error) {
	resp, err := c.doer.Do(r)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	return resp, nil
}

func (c *Client) MakeRequest(ctx context.Context, method, path string, body any, headers http.Header) (*http.Request, error) {
	var data io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal body: %w", err)
		}

		data = bytes.NewBuffer(raw)
	}

	rawPath, rawQuery, hasQuery := strings.Cut(path, "?")

	urlPath, err := url.JoinPath(c.endpoint, rawPath)
	if err != nil {
		return nil, fmt.Errorf("make url: %w", err)
	}

	if hasQuery {
		urlPath += "?" + rawQuery
	}

	req, err := http.NewRequestWithContext(ctx, method, urlPath, data)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json; charset=utf-8")
	service, _, _ := strings.Cut(strings.TrimPrefix(rawPath, "/"), "/")
	req.Header.Set("User-Agent", base.UserAgent(c.useragent, strings.ReplaceAll(service, "-", "")))
	if data != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	if headers != nil {
		for k, v := range maps.All(headers) {
			for h := range slices.Values(v) {
				req.Header.Add(k, h)
			}
		}
	}

	return req, nil
}

const keystonePath = "/infra/identity"

func endpointKeystoneURL(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return ""
	}

	return u.Scheme + "://" + u.Host + keystonePath
}

func (c *Client) GetOptions() *options.Options {
	return c.options
}

func (c *Client) applyOptions(opts *options.Options) {
	opts = opts.Clone()
	doer := opts.GetDoer()

	if opts.GetLogger() != nil {
		doer = decorators.WithLogging(opts.GetLogger(), opts.Logging.Level)(doer)
	}

	if opts.GetCreds() != nil {
		keystoneURL := endpointKeystoneURL(c.endpoint)
		if opts.GetCreds().GetKeystoneURL() != "" {
			keystoneURL = opts.GetCreds().GetKeystoneURL()
		}

		doer = decorators.WithCredentials(
			keystoneURL,
			opts.GetCreds().GetUsername(),
			opts.GetCreds().GetPassword(),
			opts.GetCreds().GetProjectID(),
			opts.GetCreds().GetDomain(),
		)(doer)
	}

	if opts.GetToken() != nil {
		doer = decorators.WithAuthToken(*opts.GetToken())(doer)
	}

	if opts.Timeout != nil {
		doer = decorators.WithTimeout(*opts.Timeout)(doer)
	}

	if opts.Retry != nil {
		doer = decorators.WithRetry(opts.Retry.Attempts, opts.Retry.Delay)(doer)
	}

	c.doer = doer
	c.options = opts
}
