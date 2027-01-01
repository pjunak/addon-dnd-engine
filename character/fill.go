package character

import (
	"reflect"
	"sync"
)

// FillEmpty replaces nil slices and maps that the schema requires with empty
// ones, so a value never encodes them as null. Optional (omitempty) fields
// stay nil and are omitted. Pass a pointer.
func FillEmpty(value any) {
	fill(reflect.ValueOf(value))
}

func fill(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			fill(value.Elem())
		}
	case reflect.Struct:
		fillStruct(value)
	case reflect.Slice:
		if !holdsLists(value.Type().Elem()) {
			return
		}
		for index := range value.Len() {
			element := value.Index(index)
			fillRequired(element)
			fill(element)
		}
	case reflect.Map:
		if !holdsLists(value.Type().Elem()) {
			return
		}
		for entries := value.MapRange(); entries.Next(); {
			element := reflect.New(entries.Value().Type()).Elem()
			element.Set(entries.Value())
			fillRequired(element)
			fill(element)
			value.SetMapIndex(entries.Key(), element)
		}
	}
}

// holdsLists says whether values of a type can hold a slice or map.
func holdsLists(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Struct, reflect.Slice, reflect.Map:
		return true
	default:
		return false
	}
}

// fillField is a struct field that can hold lists. A required one is never nil.
type fillField struct {
	index    int
	required bool
}

var fillFields sync.Map // of []fillField by reflect.Type

func fieldsToFill(t reflect.Type) []fillField {
	if known, ok := fillFields.Load(t); ok {
		return known.([]fillField)
	}
	optional := map[string]bool{}
	for _, current := range structFields(t) {
		optional[current.Name] = current.Optional
	}
	result := []fillField{}
	for index := range t.NumField() {
		described := t.Field(index)
		if described.IsExported() && holdsLists(described.Type) {
			result = append(result, fillField{index, !described.Anonymous && !optional[jsonName(described)]})
		}
	}
	fillFields.Store(t, result)
	return result
}

func fillStruct(value reflect.Value) {
	if !value.CanSet() {
		return
	}
	for _, described := range fieldsToFill(value.Type()) {
		current := value.Field(described.index)
		if described.required {
			fillRequired(current)
		}
		fill(current)
	}
}

func fillRequired(value reflect.Value) {
	switch value.Kind() {
	case reflect.Slice:
		if value.IsNil() && value.Type() != rawMessageType {
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		}
	case reflect.Map:
		if value.IsNil() {
			value.Set(reflect.MakeMap(value.Type()))
		}
	}
}

func jsonName(described reflect.StructField) string {
	tag := described.Tag.Get("json")
	for index := range len(tag) {
		if tag[index] == ',' {
			tag = tag[:index]
			break
		}
	}
	if tag == "" {
		return described.Name
	}
	return tag
}
