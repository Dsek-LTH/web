package api

import (
	"context"
	"reflect"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/auth"
)

// Nicknames are member-only data: a caller without a member (signed out)
// never gets one, whichever operation returns it. Rather than every DTO
// constructor checking the caller, hideNicknames clears them from the
// response: every struct field serialized as "nickname" and every
// "nickname" key in a map (search hits are maps).

// hideNicknames is a response transformer; see the comment above.
func hideNicknames(ctx huma.Context, _ string, v any) (any, error) {
	return nicknamesFor(ctx.Context(), v), nil
}

// nicknamesFor returns v as the caller in ctx may see it: unchanged for a
// member, without nicknames for anyone else.
func nicknamesFor(ctx context.Context, v any) any {
	if v == nil {
		return v
	}
	if id, ok := auth.FromContext(ctx); ok && id.MemberID != "" {
		return v
	}
	rv := reflect.ValueOf(v)
	if !mayHoldNickname(rv.Type()) {
		return v
	}
	return withoutNicknames(rv).Interface()
}

const nicknameKey = "nickname"

func isNicknameField(f reflect.StructField) bool {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	return f.IsExported() && name == nicknameKey
}

// holdsNickname caches mayHoldNickname per type.
var holdsNickname sync.Map

// mayHoldNickname reports whether a value of type t can contain a nickname:
// a nickname field somewhere inside, or a map or interface, whose contents
// only show at run time. Types that can't are passed through untouched.
func mayHoldNickname(t reflect.Type) bool {
	if cached, ok := holdsNickname.Load(t); ok {
		return cached.(bool)
	}
	result := mayHoldNicknameUncached(t, map[reflect.Type]bool{})
	holdsNickname.Store(t, result)
	return result
}

func mayHoldNicknameUncached(valueType reflect.Type, visiting map[reflect.Type]bool) bool {
	if visiting[valueType] {
		// A recursive type: whatever it holds shows on another path.
		return false
	}
	visiting[valueType] = true
	defer delete(visiting, valueType)
	switch valueType.Kind() {
	case reflect.Interface, reflect.Map:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return mayHoldNicknameUncached(valueType.Elem(), visiting)
	case reflect.Struct:
		for i := range valueType.NumField() {
			f := valueType.Field(i)
			if !f.IsExported() {
				continue
			}
			if isNicknameField(f) || mayHoldNicknameUncached(f.Type, visiting) {
				return true
			}
		}
	}
	return false
}

// withoutNicknames returns a copy of v without nicknames. It copies rather
// than clears in place, since a response may share data with a cache.
func withoutNicknames(value reflect.Value) reflect.Value {
	if !mayHoldNickname(value.Type()) {
		return value
	}
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type().Elem())
		out.Elem().Set(withoutNicknames(value.Elem()))
		return out
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type()).Elem()
		out.Set(withoutNicknames(value.Elem()))
		return out
	case reflect.Slice:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := range value.Len() {
			out.Index(i).Set(withoutNicknames(value.Index(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := range value.Len() {
			out.Index(i).Set(withoutNicknames(value.Index(i)))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		iter := value.MapRange()
		for iter.Next() {
			k := iter.Key()
			if k.Kind() == reflect.String && k.String() == nicknameKey {
				continue
			}
			out.SetMapIndex(k, withoutNicknames(iter.Value()))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := range value.NumField() {
			f := value.Type().Field(i)
			switch {
			case isNicknameField(f):
				out.Field(i).SetZero()
			case f.IsExported():
				out.Field(i).Set(withoutNicknames(value.Field(i)))
			}
		}
		return out
	}
	return value
}
