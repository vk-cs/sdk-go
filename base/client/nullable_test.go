package client

import (
	"encoding/json"
	"testing"

	"github.com/oapi-codegen/nullable"
)

func TestNullableHelpers(t *testing.T) {
	t.Parallel()

	type update struct {
		Name        nullable.Nullable[string]   `json:"name,omitempty"`
		Description nullable.Nullable[string]   `json:"description,omitempty"`
		Tags        nullable.Nullable[[]string] `json:"tags,omitempty"`
	}

	got, err := json.Marshal(update{Name: Set("web"), Description: Null[string]()})
	if err != nil {
		t.Fatalf("error = %v", err)
	}

	if want := `{"name":"web","description":null}`; string(got) != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}
