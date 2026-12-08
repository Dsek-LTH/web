package api

import (
	"fmt"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// apiTags describes every operation tag, in the order /docs lists them.
// Each huma.Operation names exactly one of these.
var apiTags = []*huma.Tag{
	{Name: "Me", Description: "The signed-in member."},
	{Name: "Articles", Description: "News articles, their likes and comments, and article tags."},
	{
		Name:        "Events",
		Description: "Events, recurring series, attendance, comments and calendar feeds.",
	},
	{Name: "Members", Description: "The member directory, profiles, pictures and pings."},
	{Name: "Committees", Description: "Committees, positions, mandates and the board."},
	{Name: "Access policies", Description: "Which roles and members hold which API policies."},
	{Name: "Nollning", Description: "Nollning seasons, phase, and phadder groups."},
	{Name: "Songs", Description: "The song archive and the printed songbook's index."},
	{Name: "Alerts", Description: "Site-wide alert banners."},
	{
		Name:        "Info pages",
		Description: "The section-based pages under /info, and named markdown documents other pages show.",
	},
	{
		Name:        "Governing documents",
		Description: "Policies, guidelines and other governing documents.",
	},
	{Name: "Documents", Description: "Meeting documents and requirement profiles stored as files."},
	{Name: "Files", Description: "Miscellaneous uploaded files and article images."},
	{Name: "Gallery", Description: "Photo albums."},
	{Name: "Medals", Description: "Medals derived from mandate history."},
	{Name: "Doors", Description: "Doors and who may open them."},
	{Name: "Bookings", Description: "Bookable resources and booking requests."},
	{Name: "Elections", Description: "Election announcements."},
	{Name: "Cafe", Description: "Cafe shifts, ciabatta of the week and opening hours."},
	{
		Name:        "Notifications",
		Description: "The signed-in member's notifications and notification settings.",
	},
	{Name: "Tickets", Description: "Free-ticket releases and their queues."},
	{Name: "Readme", Description: "Issues of the Readme newsletter."},
	{Name: "Search", Description: "Cross-entity search and the search index."},
	{Name: "Admin", Description: "Admin settings and the link shortener."},
}

// newHumaAPI builds the huma API every operation is registered on. It
// differs from huma.DefaultConfig in four ways:
//   - no `$schema` field in response bodies (DefaultConfig's link transformer);
//   - arrays are never null: their schemas aren't nullable, and
//     nonNilSlices turns every nil slice in a response into an empty one;
//   - nicknames are only for signed-in members: hideNicknames drops them
//     from every response to anyone else (nicknames.go);
//   - the tag list above, for /docs.
func newHumaAPI(mux *http.ServeMux) huma.API {
	huma.DefaultArrayNullable = false
	config := huma.DefaultConfig("D-sektionen API", "1.0.0")
	config.Info.Description = "The backend of the D-sektionen website. Translated fields come both " +
		"as a raw Swedish/English pair and as one field resolved from Accept-Language."
	config.CreateHooks = nil
	config.Tags = apiTags
	config.Transformers = append(config.Transformers, nonNilSlices, hideNicknames)
	api := humago.New(mux, config)
	// The request log reports the route pattern (/articles/{slug}), not the
	// path, so lines group by operation.
	// Spans are named the same way.
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		route := ctx.Operation().Path
		if entry := requestLogFrom(ctx.Context()); entry != nil {
			entry.route = route
		}
		span := trace.SpanFromContext(ctx.Context())
		span.SetName(ctx.Method() + " " + route)
		span.SetAttributes(semconv.HTTPRoute(route))
		next(ctx)
	})
	api.UseMiddleware(limitMultipartBody(api))
	return api
}

// Upload size limits (MaxBodyBytes) for the multipart operations, which
// limitMultipartBody enforces. multipartSlack is room for the boundaries
// and the other form fields on top of a single file.
const (
	multipartSlack    = 1_000_000
	maxAlbumUpload    = 1_000_000_000
	maxDocumentUpload = 200_000_000
	// maxBulkDocumentUpload is the limit for a bulk document upload: every
	// file, plus room for the form around them.
	maxBulkDocumentUpload = 256 * 1024 * 1024
)

// limitMultipartBody enforces an operation's MaxBodyBytes on multipart
// uploads: huma applies it only to bodies it reads itself, and parses
// multipart forms from the raw request with no limit at all. Every upload
// operation sets MaxBodyBytes.
func limitMultipartBody(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		op := ctx.Operation()
		limit := op.MaxBodyBytes
		if limit <= 0 || op.RequestBody == nil ||
			op.RequestBody.Content["multipart/form-data"] == nil {
			next(ctx)
			return
		}
		r, w := humago.Unwrap(ctx)
		if r.ContentLength > limit {
			_ = huma.WriteErr(api, ctx, http.StatusRequestEntityTooLarge,
				fmt.Sprintf("request body is too large (limit %d bytes)", limit))
			return
		}
		// Without a Content-Length (chunked), parsing fails once the
		// limit is passed.
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next(ctx)
	}
}

// nonNilSlices replaces every nil slice in a response body with an empty
// one, at any depth, so the client always gets [] rather than null.
func nonNilSlices(_ huma.Context, _ string, v any) (any, error) {
	if v == nil {
		return v, nil
	}
	rv := reflect.ValueOf(v)
	if !hasNilSlice(rv) {
		return v, nil
	}
	return fillSlices(rv).Interface(), nil
}

// hasNilSlice reports whether filling would change anything, so the common
// case (nothing nil) costs no copying.
func hasNilSlice(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		return !value.IsNil() && hasNilSlice(value.Elem())
	case reflect.Slice:
		if value.IsNil() {
			return value.Type().Elem().Kind() != reflect.Uint8
		}
		for i := range value.Len() {
			if hasNilSlice(value.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		for _, k := range value.MapKeys() {
			if hasNilSlice(value.MapIndex(k)) {
				return true
			}
		}
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() && hasNilSlice(value.Field(i)) {
				return true
			}
		}
	}
	return false
}

// fillSlices returns a copy of v with every nil slice replaced by an empty
// one. []byte is left alone (it's a base64 string in JSON, not an array).
func fillSlices(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type().Elem())
		out.Elem().Set(fillSlices(value.Elem()))
		return out
	case reflect.Interface:
		if value.IsNil() {
			return value
		}
		out := reflect.New(value.Type()).Elem()
		out.Set(fillSlices(value.Elem()))
		return out
	case reflect.Slice:
		if value.Type().Elem().Kind() == reflect.Uint8 {
			return value
		}
		if value.IsNil() {
			return reflect.MakeSlice(value.Type(), 0, 0)
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := range value.Len() {
			out.Index(i).Set(fillSlices(value.Index(i)))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		for _, k := range value.MapKeys() {
			out.SetMapIndex(k, fillSlices(value.MapIndex(k)))
		}
		return out
	case reflect.Struct:
		out := reflect.New(value.Type()).Elem()
		out.Set(value)
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() {
				out.Field(i).Set(fillSlices(value.Field(i)))
			}
		}
		return out
	}
	return value
}
