package client

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/vk-cs/sdk-go/base"
)

const (
	idempotencyKeyHeader = "Idempotency-Key"
)

func AddIdempotencyKeyToHeaders(headers http.Header, idempotencyKey *string) {
	if idempotencyKey != nil {
		headers.Add(idempotencyKeyHeader, *idempotencyKey)
	} else {
		headers.Add(idempotencyKeyHeader, base.RandomIdempotencyKey())
	}
}

func AddPaginationToURLValues(params url.Values, pageSize *int, pageToken *string) {
	if pageSize != nil {
		params.Set("page_size", strconv.Itoa(*pageSize))
	}
	if pageToken != nil {
		params.Set("page_token", *pageToken)
	}
}

func AddOperationsFilterToURLValues(params url.Values, status *string, resourceType *string) {
	if status != nil {
		params.Set("status", *status)
	}
	if resourceType != nil {
		params.Set("resource_type", *resourceType)
	}
}
