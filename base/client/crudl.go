package client

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

func CreateResource[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.CreateOptions,
) (*models.Operation[RESP], error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	headers := make(http.Header)
	AddIdempotencyKeyToHeaders(headers, opts.GetIdempotencyKey())

	var operation models.Operation[RESP]
	if err := tmpClient.handleResource(ctx, http.MethodPost, path, body, headers, &operation); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &operation, nil
}

func CreateResourceAndWait[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.CreateOptions,
) (*models.Operation[RESP], error) {
	operation, err := CreateResource[BODY, RESP](ctx, client, path, body, opts)
	if err != nil {
		return nil, fmt.Errorf("create resource: %w", err)
	}

	return WaitForOperation(ctx, client, operation, opts.GetOptions())
}

func ReadResource[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	opts *options.ReadOptions,
) (*RESP, error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	var resource RESP
	if err := tmpClient.handleResource(ctx, http.MethodGet, path, nil, nil, &resource); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &resource, nil
}

func UpdateResource[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.UpdateOptions,
) (*models.Operation[RESP], error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	headers := make(http.Header)
	AddIdempotencyKeyToHeaders(headers, opts.GetIdempotencyKey())

	var operation models.Operation[RESP]
	if err := tmpClient.handleResource(ctx, http.MethodPatch, path, body, headers, &operation); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &operation, nil
}

func UpdateResourceAndWait[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.UpdateOptions,
) (*models.Operation[RESP], error) {
	operation, err := UpdateResource[BODY, RESP](ctx, client, path, body, opts)
	if err != nil {
		return nil, fmt.Errorf("update resource: %w", err)
	}

	return WaitForOperation(ctx, client, operation, opts.GetOptions())
}

func DeleteResource[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	opts *options.DeleteOptions,
) (*models.Operation[RESP], error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	headers := make(http.Header)
	AddIdempotencyKeyToHeaders(headers, opts.GetIdempotencyKey())

	var operation models.Operation[RESP]
	if err := tmpClient.handleResource(ctx, http.MethodDelete, path, nil, headers, &operation); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &operation, nil
}

func DeleteResourceAndWait[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	opts *options.DeleteOptions,
) (*models.Operation[RESP], error) {
	operation, err := DeleteResource[RESP](ctx, client, path, opts)
	if err != nil {
		return nil, fmt.Errorf("delete resource: %w", err)
	}

	return WaitForOperation(ctx, client, operation, opts.GetOptions())
}

func ListResource[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	query url.Values,
	opts *options.ListOptions,
) (*models.ResourceList[RESP], error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	var resources models.ResourceList[RESP]
	if err := tmpClient.handleResource(ctx, http.MethodGet, path+"?"+query.Encode(), nil, nil, &resources); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &resources, nil
}

func IterResources[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	query url.Values,
	opts *options.ListOptions,
) iter.Seq2[*RESP, error] {
	return func(yield func(*RESP, error) bool) {
		page := maps.Clone(query)
		if page == nil {
			page = make(url.Values)
		}

		seen := make(map[string]struct{})
		for {
			list, err := ListResource[RESP](ctx, client, path, page, opts)
			if err != nil {
				yield(nil, fmt.Errorf("list resource: %w", err))

				return
			}

			for _, item := range list.Items {
				if !yield(item, nil) {
					return
				}
			}

			token := list.NextPageToken
			if token == "" {
				return
			}
			if _, ok := seen[token]; ok {
				yield(nil, fmt.Errorf("%w: %q", ErrPageTokenRepeated, token))

				return
			}

			seen[token] = struct{}{}
			page.Set("page_token", token)
		}
	}
}

func ListAllResources[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	query url.Values,
	opts *options.ListOptions,
) ([]*RESP, error) {
	var resources []*RESP
	for resource, err := range IterResources[RESP](ctx, client, path, query, opts) {
		if err != nil {
			return nil, err
		}

		resources = append(resources, resource)
	}

	return resources, nil
}

// Polling delay between operation checks doubles from minimum to maximum
const (
	operationPollMinDelay = time.Second
	operationPollMaxDelay = 30 * time.Second
)

func WaitForOperation[RESP any](
	ctx context.Context,
	client *Client,
	operation *models.Operation[RESP],
	opts *options.Options,
) (*models.Operation[RESP], error) {
	delay := operationPollMinDelay
	var tmpClient *Client
	for {
		// check operation
		if operation.Status.Terminal() {
			if operation.Status != models.OperationStatusSuccess {
				return operation, fmt.Errorf("%w: %w", ErrOperationFailed, operation.Error)
			}

			return operation, nil
		}

		// lazy init client
		if tmpClient == nil {
			tmpClient = CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts))
		}

		// create request
		req, err := tmpClient.MakeRequest(ctx, http.MethodGet, "/operations/"+operation.OperationID, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("make request: %w", err)
		}

		// get operation
		var resp *http.Response
		var lastOperation models.Operation[RESP]
		err = func() error {
			resp, err = tmpClient.Do(req)
			if err != nil {
				return fmt.Errorf("do request: %w", err)
			}
			defer resp.Body.Close()

			return tmpClient.ParseOperation(resp, &lastOperation)
		}()

		// overwrite operation
		if lastOperation.Status != models.OperationStatusUnknown {
			operation = &lastOperation
		}

		// check result
		if err != nil {
			if !models.IsRetryable(err) {
				return operation, err
			}
		} else if operation.Status.Terminal() {
			continue
		}

		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return operation, ctx.Err()
		}

		delay = min(delay*2, operationPollMaxDelay)
	}
}
