package sav

import (
	"fmt"
	"reflect"
	"testing"
)

// referenceShapeCheck is the shape walk over every field and element, which
// the planned walk must answer as.
func referenceShapeCheck(v reflect.Value, depth int) error {
	if depth > maxDocumentDataDepth {
		return fmt.Errorf("sav: document data depth bound exceeded")
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			return referenceShapeCheck(v.Elem(), depth+1)
		}
	case reflect.Slice, reflect.Array:
		switch v.Type().Elem().Kind() {
		case reflect.Struct, reflect.Array, reflect.Slice, reflect.Pointer, reflect.String:
			for i := 0; i < v.Len(); i++ {
				if err := referenceShapeCheck(v.Index(i), depth+1); err != nil {
					return err
				}
			}
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if err := referenceShapeCheck(v.Field(i), depth+1); err != nil {
				return err
			}
		}
	case reflect.Map, reflect.Interface:
		return fmt.Errorf("sav: document data cannot contain maps or interfaces")
	}
	return nil
}

func TestPlannedShapeWalkAnswersAsTheFullWalk(t *testing.T) {
	data, err := DecodeDocumentData(cityTestSource(t))
	if err != nil {
		t.Fatal(err)
	}
	values := []reflect.Value{reflect.ValueOf(data), reflect.ValueOf(data.Objects), reflect.ValueOf(&data.State), reflect.ValueOf(data.Campaign)}
	for _, v := range values {
		for depth := 0; depth <= maxDocumentDataDepth+1; depth++ {
			got, want := checkDocumentShape(v, depth), referenceShapeCheck(v, depth)
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("%s at depth %d: %v, want %v", v.Type(), depth, got, want)
			}
		}
	}
}
