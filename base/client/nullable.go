package client

import "github.com/oapi-codegen/nullable"

// Set returns a field value for Update request body
func Set[T any](value T) nullable.Nullable[T] {
	return nullable.NewNullableWithValue(value)
}

// Null returns a field reset for Update request body: null is sent in the request
func Null[T any]() nullable.Nullable[T] {
	return nullable.NewNullNullable[T]()
}
