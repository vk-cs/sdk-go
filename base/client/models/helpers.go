package models

import (
	"encoding/json"
	"errors"
	"io"
)

func ParseCloudAPIError(data io.Reader) *CloudAPIError {
	type Error struct {
		Error *CloudAPIError `json:"error,omitempty"`
	}

	var err Error
	if err := json.NewDecoder(data).Decode(&err); err != nil {
		return nil
	}

	return err.Error
}

func IsRetryable(err error) bool {
	if apiError, ok := errors.AsType[*CloudAPIError](err); ok && apiError != nil {
		return apiError.Retryable
	}

	return true
}
