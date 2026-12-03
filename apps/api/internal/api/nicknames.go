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

func mayHoldNicknameUncached(t reflect.Type, visiting map[reflect.Type]bool) bool {
	if visiting[t] {
		// A recursive type: whatever it holds shows on another path.
		return false
	}
	visiting[t] = true
	defer delete(visiting, t)
	switch t.Kind() {
	case reflect.Interface, reflect.Map:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return mayHoldNicknameUncached(t.Elem(), visiting)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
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
func withoutNicknames(v reflect.Value) reflect.Value {
	if !mayHoldNickname(v.Type()) {
		return v
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(withoutNicknames(v.Elem()))
		return out
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(withoutNicknames(v.Elem()))
		return out
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(withoutNicknames(v.Index(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			out.Index(i).Set(withoutNicknames(v.Index(i)))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			k := iter.Key()
			if k.Kind() == reflect.String && k.String() == nicknameKey {
				continue
			}
			out.SetMapIndex(k, withoutNicknames(iter.Value()))
		}
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := range v.NumField() {
			f := v.Type().Field(i)
			switch {
			case isNicknameField(f):
				out.Field(i).SetZero()
			case f.IsExported():
				out.Field(i).Set(withoutNicknames(v.Field(i)))
			}
		}
		return out
	}
	return v
}
