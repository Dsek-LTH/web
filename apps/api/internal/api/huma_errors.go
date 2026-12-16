package api

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dsek-lth/web/apps/api/internal/accesspolicies"
	"github.com/dsek-lth/web/apps/api/internal/adminsettings"
	"github.com/dsek-lth/web/apps/api/internal/alerts"
	"github.com/dsek-lth/web/apps/api/internal/articles"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/booking"
	"github.com/dsek-lth/web/apps/api/internal/cafe"
	"github.com/dsek-lth/web/apps/api/internal/comments"
	"github.com/dsek-lth/web/apps/api/internal/committees"
	"github.com/dsek-lth/web/apps/api/internal/documents"
	"github.com/dsek-lth/web/apps/api/internal/doors"
	"github.com/dsek-lth/web/apps/api/internal/elections"
	"github.com/dsek-lth/web/apps/api/internal/events"
	"github.com/dsek-lth/web/apps/api/internal/gallery"
	"github.com/dsek-lth/web/apps/api/internal/governingdocs"
	"github.com/dsek-lth/web/apps/api/internal/images"
	"github.com/dsek-lth/web/apps/api/internal/infopages"
	"github.com/dsek-lth/web/apps/api/internal/links"
	"github.com/dsek-lth/web/apps/api/internal/markdown"
	"github.com/dsek-lth/web/apps/api/internal/medals"
	"github.com/dsek-lth/web/apps/api/internal/members"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
	"github.com/dsek-lth/web/apps/api/internal/notifications"
	"github.com/dsek-lth/web/apps/api/internal/pings"
	"github.com/dsek-lth/web/apps/api/internal/readme"
	"github.com/dsek-lth/web/apps/api/internal/search"
	"github.com/dsek-lth/web/apps/api/internal/songs"
	"github.com/dsek-lth/web/apps/api/internal/tickets"
)

// notFound names what each domain's ErrNotFound means, for the 404 detail.
var notFound = []struct {
	err  error
	what string
}{
	{articles.ErrNotFound, "article"},
	{articles.ErrTagNotFound, "tag"},
	{events.ErrNotFound, "event"},
	{members.ErrNotFound, "member"},
	{committees.ErrNotFound, "committee, position or mandate"},
	{nollning.ErrNotFound, "nollning season or phadder group"},
	{songs.ErrNotFound, "song or songbook entry"},
	{alerts.ErrNotFound, "alert"},
	{markdown.ErrNotFound, "info page"},
	{infopages.ErrNotFound, "page"},
	{governingdocs.ErrNotFound, "governing document"},
	{booking.ErrNotFound, "booking request, bookable or category"},
	{elections.ErrNotFound, "election"},
	{cafe.ErrNotFound, "cafe shift"},
	{notifications.ErrNotFound, "notification"},
	{doors.ErrNotFound, "door or door access policy"},
	{adminsettings.ErrNotFound, "admin setting"},
	{links.ErrNotFound, "link"},
	{pings.ErrNotFound, "member"},
	{medals.ErrNotFound, "member"},
	{documents.ErrNotFound, "file"},
	{gallery.ErrNotFound, "album"},
	{readme.ErrNotFound, "readme issue"},
	{accesspolicies.ErrNotFound, "access policy"},
	{tickets.ErrNotFound, "ticket release"},
	{tickets.ErrEntryNotFound, "ticket request"},
}

// invalidInput is every domain's "the request is well-formed but breaks a
// rule" error. They answer 422, like huma's own validation errors.
var invalidInput = []error{
	articles.ErrInvalidInput,
	events.ErrInvalidInput,
	members.ErrInvalidInput,
	committees.ErrInvalidInput,
	accesspolicies.ErrInvalidInput,
	nollning.ErrInvalidInput,
	songs.ErrInvalidInput,
	alerts.ErrInvalidInput,
	markdown.ErrInvalidInput,
	infopages.ErrInvalidInput,
	governingdocs.ErrInvalidInput,
	booking.ErrInvalidInput,
	elections.ErrInvalidInput,
	cafe.ErrInvalidInput,
	notifications.ErrInvalidInput,
	doors.ErrInvalidInput,
	adminsettings.ErrInvalidInput,
	links.ErrInvalidInput,
	pings.ErrInvalidInput,
	documents.ErrInvalidInput,
	gallery.ErrInvalidInput,
	medals.ErrInvalidInput,
	tickets.ErrInvalidInput,
	search.ErrInvalidInput,
	comments.ErrInvalidContent,
	images.ErrInvalidImage,
}

// conflict is every error meaning "not possible in the current state".
var conflict = []error{
	songs.ErrPositionTaken,
	songs.ErrAlreadyInSongBook,
	tickets.ErrNotOpenYet,
	tickets.ErrOfferNotActive,
	tickets.ErrClosed,
	tickets.ErrNotAccepted,
	search.ErrSyncRunning,
	documents.ErrFileExists,
	nollning.ErrYearTaken,
	infopages.ErrVersionConflict,
	infopages.ErrSlugTaken,
}

// humaServiceError maps a domain-package error to a huma.StatusError (an
// RFC 9457 problem): 404 naming what wasn't found, 422 for invalid input
// (with the domain's own message), 409 for a state conflict, 401/403 from
// internal/auth, 503 when search isn't configured, else a logged 500.
func humaServiceError(err error) error {
	for _, nf := range notFound {
		if errors.Is(err, nf.err) {
			return huma.Error404NotFound(nf.what + " not found")
		}
	}
	for _, e := range invalidInput {
		if errors.Is(err, e) {
			return huma.Error422UnprocessableEntity(err.Error())
		}
	}
	for _, e := range conflict {
		if errors.Is(err, e) {
			return huma.Error409Conflict(err.Error())
		}
	}
	if fkErr := foreignKeyError(err); fkErr != nil {
		return fkErr
	}
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return huma.Error401Unauthorized("unauthenticated")
	case errors.Is(err, auth.ErrForbidden):
		return huma.Error403Forbidden("forbidden")
	case errors.Is(err, search.ErrUnavailable):
		return huma.Error503ServiceUnavailable("search is not configured")
	default:
		slog.Error("api: internal error", "err", err)
		return huma.Error500InternalServerError("internal error")
	}
}

// foreignKeyError answers a foreign-key violation the services didn't
// check for themselves: a write naming an id that doesn't exist is the
// caller's mistake (422), and so is removing a row others still refer to
// (409).
func foreignKeyError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" { // foreign_key_violation
		return nil
	}
	slog.Info("api: foreign key violation", "constraint", pgErr.ConstraintName, "err", err)
	if strings.HasPrefix(pgErr.Message, "update or delete on table") {
		return huma.Error409Conflict("it is still referred to by something else")
	}
	return huma.Error422UnprocessableEntity("it refers to something that doesn't exist")
}
