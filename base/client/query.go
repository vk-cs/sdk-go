package client

import (
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

func Query(params any) url.Values {
	values := make(url.Values)

	v := reflect.ValueOf(params)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return values
		}

		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return values
	}

	for i := range v.NumField() {
		name, omitEmpty := formTag(v.Type().Field(i))
		if name == "" {
			continue
		}

		field := v.Field(i)
		for field.Kind() == reflect.Pointer && !field.IsNil() {
			field = field.Elem()
		}

		switch {
		case field.Kind() == reflect.Pointer:
		case field.Kind() == reflect.Slice:
			for j := range field.Len() {
				values.Add(name, queryValue(field.Index(j)))
			}
		case omitEmpty && field.IsZero() && v.Field(i).Kind() != reflect.Pointer:
		default:
			values.Set(name, queryValue(field))
		}
	}

	return values
}

func queryValue(v reflect.Value) string {
	if t, ok := v.Interface().(time.Time); ok {
		return t.UTC().Format(time.RFC3339Nano)
	}

	switch v.Kind() {
	case reflect.Float32:
		return strconv.FormatFloat(v.Float(), 'f', -1, 32)
	case reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'f', -1, 64)
	default:
		return fmt.Sprint(v.Interface())
	}
}

func formTag(field reflect.StructField) (string, bool) {
	if !field.IsExported() {
		return "", false
	}

	name, opts, _ := strings.Cut(field.Tag.Get("form"), ",")
	if name == "-" {
		return "", false
	}

	return name, strings.Contains(opts, "omitempty")
}
