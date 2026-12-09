package models

type ResourceList[T any] struct {
	Items         []*T   `json:"items"`
	NextPageToken string `json:"next_page_token,omitempty"`
}
