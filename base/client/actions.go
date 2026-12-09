package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/vk-cs/sdk-go/base/client/models"
	"github.com/vk-cs/sdk-go/base/client/options"
)

func ActionResource[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.ActionOptions,
) (*models.Operation[RESP], error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	headers := make(http.Header)
	AddIdempotencyKeyToHeaders(headers, opts.GetIdempotencyKey())

	var payload any
	if body != nil {
		payload = body
	}

	var operation models.Operation[RESP]
	if err := tmpClient.handleResource(ctx, http.MethodPost, path, payload, headers, &operation); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &operation, nil
}

func ActionResourceAndWait[BODY, RESP any](
	ctx context.Context,
	client *Client,
	path string,
	body *BODY,
	opts *options.ActionOptions,
) (*models.Operation[RESP], error) {
	operation, err := ActionResource[BODY, RESP](ctx, client, path, body, opts)
	if err != nil {
		return nil, fmt.Errorf("action resource: %w", err)
	}

	return WaitForOperation(ctx, client, operation, opts.GetOptions())
}

func ReadActionResource[RESP any](
	ctx context.Context,
	client *Client,
	path string,
	opts *options.ReadActionOptions,
) (*RESP, error) {
	tmpClient := CloneClientWithOptions(client, options.MergeOptions(client.GetOptions(), opts.GetOptions()))

	var out RESP
	if err := tmpClient.handleResource(ctx, http.MethodGet, path, nil, nil, &out); err != nil {
		return nil, fmt.Errorf("handle resource: %w", err)
	}

	return &out, nil
}
