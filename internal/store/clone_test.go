// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"reflect"
	"testing"
)

// TestDeepCloneTask_SharesNothing fails for a field that the generated copy
// leaves pointing into the store, where a reader of the copy would change it.
// Run go generate in this folder after a field is added.
func TestDeepCloneTask_SharesNothing(t *testing.T) {
	var task Task
	v := reflect.ValueOf(&task).Elem()
	shared := func(f reflect.Value) bool {
		return f.Kind() == reflect.Pointer || f.Kind() == reflect.Map || f.Kind() == reflect.Slice
	}
	for i := range v.NumField() {
		f := v.Field(i)
		switch f.Kind() {
		case reflect.Pointer:
			f.Set(reflect.New(f.Type().Elem()))
		case reflect.Map:
			f.Set(reflect.MakeMap(f.Type()))
			f.SetMapIndex(reflect.Zero(f.Type().Key()), reflect.Zero(f.Type().Elem()))
		case reflect.Slice:
			f.Set(reflect.MakeSlice(f.Type(), 1, 1))
		}
	}
	clone := deepCloneTask(&task)
	c := reflect.ValueOf(&clone).Elem()
	for i := range v.NumField() {
		if shared(v.Field(i)) && v.Field(i).Pointer() == c.Field(i).Pointer() {
			t.Errorf("the copy shares %s with the original", v.Type().Field(i).Name)
		}
	}
}
