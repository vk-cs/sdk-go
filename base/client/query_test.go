package client

import (
	"net/url"
	"reflect"
	"testing"
	"time"
)

type portStatus string

type portListParams struct {
	NetworkID    *string     `form:"network_id,omitempty"`
	Status       *portStatus `form:"status,omitempty"`
	AdminStateUp *bool       `form:"admin_state_up,omitempty"`
	PageSize     *int        `form:"page_size,omitempty"`
	PageToken    *string     `form:"page_token,omitempty"`
	Tags         *[]string   `form:"tags,omitempty"`
	CreatedAt    *time.Time  `form:"created_at,omitempty"`
	Size         *float32    `form:"size,omitempty"`
	Zone         string      `form:"zone"`
	Limit        int         `form:"limit,omitempty"`
	Skipped      string      `form:"-"`
	Untagged     string
	unexported   string
}

func TestQuery(t *testing.T) {
	t.Parallel()

	t.Run("set fields by form tags", func(t *testing.T) {
		t.Parallel()

		got := Query(&portListParams{
			NetworkID:    ptr("net-1"),
			Status:       ptr(portStatus("ACTIVE")),
			AdminStateUp: ptr(false),
			PageSize:     ptr(25),
			Tags:         &[]string{"a", "b"},
			CreatedAt:    ptr(time.Date(2026, 11, 24, 18, 0, 0, 500_000_000, time.FixedZone("msk", 3*60*60))),
			Size:         ptr(float32(1234567.5)),
			Zone:         "ms1",
			Skipped:      "x",
			Untagged:     "x",
			unexported:   "x",
		})

		want := url.Values{
			"network_id":     {"net-1"},
			"status":         {"ACTIVE"},
			"admin_state_up": {"false"},
			"page_size":      {"25"},
			"tags":           {"a", "b"},
			"created_at":     {"2026-11-24T15:00:00.5Z"},
			"size":           {"1234567.5"},
			"zone":           {"ms1"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
	})

	t.Run("nothing set", func(t *testing.T) {
		t.Parallel()

		for name, params := range map[string]any{
			"nil":          nil,
			"nil pointer":  (*portListParams)(nil),
			"not a struct": "x",
		} {
			if got := Query(params); len(got) != 0 {
				t.Errorf("%s: query = %v, want empty", name, got)
			}
		}

		if got := Query(portListParams{}); !reflect.DeepEqual(got, url.Values{"zone": {""}}) {
			t.Errorf("zero struct: query = %v, want only required zone", got)
		}
	})
}
