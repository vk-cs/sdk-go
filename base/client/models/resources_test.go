package models_test

import (
	"encoding/json"
	"testing"

	"github.com/vk-cs/sdk-go/base/client/models"
)

func TestResourceList_Unmarshal(t *testing.T) {
	t.Parallel()

	const payload = `{
		"items": [{"id": "vm-1", "name": "a"}, {"id": "vm-2", "name": "b"}],
		"next_page_token": "next"
	}`

	var got models.ResourceList[vmResult]
	if err := json.Unmarshal([]byte(payload), &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if len(got.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(got.Items))
	}
	if *got.Items[0] != (vmResult{ID: "vm-1", Name: "a"}) {
		t.Errorf("Items[0] = %+v", got.Items[0])
	}
	if *got.Items[1] != (vmResult{ID: "vm-2", Name: "b"}) {
		t.Errorf("Items[1] = %+v", got.Items[1])
	}
	if got.NextPageToken != "next" {
		t.Errorf("NextPageToken = %q, want next", got.NextPageToken)
	}
}

func TestResourceList_Unmarshal_Empty(t *testing.T) {
	t.Parallel()

	var got models.ResourceList[vmResult]
	if err := json.Unmarshal([]byte(`{"items": []}`), &got); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if len(got.Items) != 0 {
		t.Errorf("Items = %+v, want empty", got.Items)
	}
	if got.NextPageToken != "" {
		t.Errorf("NextPageToken = %q, want empty", got.NextPageToken)
	}
}

func TestResourceList_Marshal_OmitsEmptyToken(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(models.ResourceList[vmResult]{Items: []*vmResult{{ID: "vm-1", Name: "a"}}})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(raw), `{"items":[{"id":"vm-1","name":"a"}]}`; got != want {
		t.Errorf("Marshal() = %s, want %s", got, want)
	}
}
