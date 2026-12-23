package sim

import (
	"encoding/json"
	"reflect"
	"strings"
)

var jsonMarshaler = reflect.TypeFor[json.Marshaler]()

// sparseJSON is v's JSON without the struct fields that hold their zero value
// or an empty list, and without the zero tail of a fixed array: the decoder
// gives each of them back. A kept body holds hundreds of zero fields.
func sparseJSON(v any) ([]byte, error) {
	return appendSparseJSON(nil, reflect.ValueOf(v), true)
}

func sparseZero(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Slice, reflect.Map:
		return v.Len() == 0
	}
	return v.IsZero()
}

// appendSparseJSON writes v. own is the value whose own MarshalJSON called
// this, which must not be asked again.
func appendSparseJSON(b []byte, v reflect.Value, own bool) ([]byte, error) {
	whole := func() ([]byte, error) {
		raw, err := json.Marshal(v.Interface())
		return append(b, raw...), err
	}
	if !own && v.Type().Implements(jsonMarshaler) {
		return whole()
	}
	var err error
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return whole()
		}
		return appendSparseJSON(b, v.Elem(), false)
	case reflect.Struct:
		b = append(b, '{')
		first := true
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if !f.IsExported() || name == "-" || sparseZero(v.Field(i)) {
				continue
			}
			if name == "" {
				name = f.Name
			}
			if !first {
				b = append(b, ',')
			}
			first = false
			b = append(append(append(b, '"'), name...), '"', ':')
			if b, err = appendSparseJSON(b, v.Field(i), false); err != nil {
				return b, err
			}
		}
		return append(b, '}'), nil
	case reflect.Slice, reflect.Array:
		n := v.Len()
		if v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Uint8 {
			return whole()
		}
		for v.Kind() == reflect.Array && n > 0 && sparseZero(v.Index(n-1)) {
			n--
		}
		b = append(b, '[')
		for i := range n {
			if i > 0 {
				b = append(b, ',')
			}
			if b, err = appendSparseJSON(b, v.Index(i), false); err != nil {
				return b, err
			}
		}
		return append(b, ']'), nil
	}
	return whole()
}
