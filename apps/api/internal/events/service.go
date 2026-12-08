package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/comments"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/mentions"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
	"github.com/dsek-lth/web/apps/api/internal/slug"
	"github.com/dsek-lth/web/apps/api/internal/validate"
)

// ErrNotFound is returned when an event, comment, or recurring-series
// lookup by identifier finds nothing.
var ErrNotFound = errors.New("events: not found")

// ErrInvalidInput is wrapped into errors caused by malformed caller input
// (e.g. a UUID that doesn't parse), so the API layer can map them to 422
// instead of 500.
var ErrInvalidInput = errors.New("events: invalid input")

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

const defaultPageSize = 10

// MaxPageSize is the most events one page of List holds.
const MaxPageSize = 500

// Service is the events domain. It holds a *pgxpool.Pool as well as the
// queries because creating a recurring series is one transaction across
// the series row and every occurrence (see Create).
//
// Going/interested notify the organizer - see setAttendance.
type Service struct {
	pool      *pgxpool.Pool
	queries   *db.Queries
	sanitizer *sanitize.Policy
	notifier  integrations.Notifier
}

func NewService(pool *pgxpool.Pool, notifier integrations.Notifier) *Service {
	return &Service{
		pool:      pool,
		queries:   db.New(pool),
		sanitizer: sanitize.UGC(),
		notifier:  notifier,
	}
}

func (s *Service) List(ctx context.Context, params ListParams) ([]EventSummary, int, error) {
	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > MaxPageSize {
		return nil, 0, invalidf("pageSize is %d, at most %d is allowed", pageSize, MaxPageSize)
	}
	offset, ok := dbutil.PageOffset(page, pageSize)
	if !ok {
		return nil, 0, invalidf("page %d is too large", page)
	}

	tagIDs, err := dbutil.ParseUUIDs(params.TagIDs)
	if err != nil {
		return nil, 0, invalidf("invalid tag id: %v", err)
	}
	search := dbutil.TextOrInvalid(dbutil.EscapeLikePtr(params.Search))
	nollningSeasonID, err := dbutil.ParseUUIDPtr(params.NollningSeasonID)
	if err != nil {
		return nil, 0, invalidf("invalid nollning season id: %v", err)
	}

	if params.IncludeRemoved {
		if err := auth.Require(ctx, apinames.EventUpdate); err != nil {
			return nil, 0, err
		}
	}
	after, before, descending, err := params.window(time.Now())
	if err != nil {
		return nil, 0, err
	}

	rows, err := s.queries.ListEvents(ctx, db.ListEventsParams{
		IncludeRemoved:   params.IncludeRemoved,
		After:            after,
		Before:           before,
		Descending:       descending,
		Search:           search,
		TagIds:           tagIDs,
		NollningSeasonID: nollningSeasonID,
		IncludeNollning:  params.IncludeNollning,
		Limit:            int32(pageSize),
		Offset:           offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list events: %w", err)
	}

	total, err := s.queries.CountEvents(ctx, db.CountEventsParams{
		IncludeRemoved:   params.IncludeRemoved,
		After:            after,
		Before:           before,
		Search:           search,
		TagIds:           tagIDs,
		NollningSeasonID: nollningSeasonID,
		IncludeNollning:  params.IncludeNollning,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count events: %w", err)
	}

	language := locale.FromContext(ctx)
	ids := make([]pgtype.UUID, len(rows))
	summaries := make([]EventSummary, len(rows))
	for i, row := range rows {
		summaries[i] = toEventSummary(row, language)
		ids[i] = row.ID
	}

	tagsByEvent, err := s.tagsByEvent(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range summaries {
		summaries[i].Tags = orEmptyTags(tagsByEvent[summaries[i].ID])
	}

	pageCount := int((total + int64(pageSize) - 1) / int64(pageSize))
	return summaries, pageCount, nil
}

// Get returns a non-removed event by slug - the public detail view.
func (s *Service) Get(ctx context.Context, slug string) (*EventDetail, error) {
	row, err := s.queries.GetEventBySlug(ctx, dbutil.ToText(&slug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get event: %w", err)
	}
	return s.detail(ctx, db.ListEventsRow(row))
}

// GetDeleted returns an event by slug like Get, but also when it is
// soft-deleted - for an editor loading an event they might need to manage.
// A deleted event is only returned to someone who may edit or delete it,
// with RemovedAt set.
func (s *Service) GetDeleted(ctx context.Context, eventSlug string) (*EventDetail, error) {
	row, err := s.queries.GetEventRowBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get event: %w", err)
	}
	detail, err := s.detail(ctx, db.ListEventsRow(row))
	if err != nil {
		return nil, err
	}
	// The database's clock, not ours: removed_at is set with its now(), and
	// the public reads filter with it too.
	now, err := s.queries.DatabaseNow(ctx)
	if err != nil {
		return nil, fmt.Errorf("get database time: %w", err)
	}
	if row.RemovedAt.Valid && !row.RemovedAt.Time.After(now.Time) {
		if !detail.CanEdit && !detail.CanDelete {
			return nil, ErrNotFound
		}
		detail.RemovedAt = &row.RemovedAt.Time
	}
	return detail, nil
}

// validateInput checks an event's fields, including the lengths of the
// VARCHAR(255) columns, which would otherwise fail with a 500.
func validateInput(input EventInput) error {
	err := validate.First(
		validate.Required("titleSv", input.TitleSv),
		validate.Length("titleSv", input.TitleSv, validate.MaxLen),
		validate.LengthPtr("titleEn", input.TitleEn, validate.MaxLen),
		validate.LengthPtr("shortDescriptionSv", input.ShortDescriptionSv, validate.MaxLen),
		validate.LengthPtr("shortDescriptionEn", input.ShortDescriptionEn, validate.MaxLen),
		validate.LengthPtr("link", input.Link, validate.MaxLen),
		validate.LengthPtr("location", input.Location, validate.MaxLen),
		validate.Length("organizer", input.Organizer, validate.MaxLen),
	)
	switch {
	case err != nil:
		return invalidf("%v", err)
	case !input.EndAt.After(input.StartAt):
		return invalidf("endAt must be after startAt")
	case input.Recurring != nil && !input.Recurring.EndAt.After(input.StartAt):
		return invalidf("recurring.endAt must be after startAt")
	}
	return nil
}

// Create makes a single event, or - when input.Recurring is set - a whole
// series: one RecurringEvent row plus one Event row per computed
// occurrence (see expandOccurrences), every occurrence sharing the same
// content but its own start/end datetime and its own sequentially-suffixed
// slug ("my-event", "my-event-2", ...). Everything is written in one
// transaction, so an event or series is never left half made.
func (s *Service) Create(ctx context.Context, input EventInput) (*EventDetail, error) {
	if err := auth.Require(ctx, apinames.EventCreate); err != nil {
		return nil, err
	}
	identity, _ := auth.FromContext(ctx) // Require above guarantees this is present
	if err := validateInput(input); err != nil {
		return nil, err
	}

	authorID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}
	tagIDs, err := dbutil.ParseUUIDs(input.TagIDs)
	if err != nil {
		return nil, invalidf("invalid tag id: %v", err)
	}
	nollningSeasonID, err := dbutil.ParseUUIDPtr(input.NollningSeasonID)
	if err != nil {
		return nil, invalidf("invalid nollning season id: %v", err)
	}
	if input.NollningSeasonID != nil {
		if err := auth.Require(ctx, apinames.NollningContentAssociate); err != nil {
			return nil, err
		}
	}

	committeeID, err := s.resolveCommittee(ctx, &input)
	if err != nil {
		return nil, err
	}

	base := slug.Slugify(input.TitleSv)
	slugCount, err := s.queries.CountEventSlugsWithPrefix(
		ctx,
		pgtype.Text{String: dbutil.EscapeLike(base), Valid: true},
	)
	if err != nil {
		return nil, fmt.Errorf("count slugs: %w", err)
	}

	if input.Recurring == nil {
		firstSlug := slug.SlugWithCount(base, int(slugCount))
		var createdSlug string
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.queries.WithTx(tx)
			created, err := q.CreateEvent(
				ctx,
				s.createParams(
					input,
					authorID,
					firstSlug,
					pgtype.UUID{},
					nollningSeasonID,
					committeeID,
				),
			)
			if err != nil {
				return fmt.Errorf("create event: %w", err)
			}
			createdSlug = created.Slug.String
			return setTags(ctx, q, created.ID, tagIDs)
		})
		if err != nil {
			return nil, err
		}
		return s.getBySlugUnfiltered(ctx, createdSlug)
	}

	occurrences, err := expandOccurrences(
		input.StartAt, input.EndAt, input.Recurring.EndAt,
		input.Recurring.SeparationCount, string(input.Recurring.Type),
	)
	if err != nil {
		return nil, err
	}
	if len(occurrences) == 0 {
		return nil, invalidf("recurring series produced no occurrences")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
	q := s.queries.WithTx(tx)

	recurringID, err := q.CreateRecurringEvent(ctx, db.CreateRecurringEventParams{
		SeparationCount: int32(input.Recurring.SeparationCount),
		RecurringType:   db.RecurringType(input.Recurring.Type),
		AuthorID:        authorID,
		StartDatetime:   dbutil.ToTimestamptz(&input.StartAt),
		EndDatetime:     dbutil.ToTimestamptz(&input.Recurring.EndAt),
	})
	if err != nil {
		return nil, fmt.Errorf("create recurring event: %w", err)
	}

	var firstSlug string
	for i, occurrence := range occurrences {
		occSlug := slug.SlugWithCount(base, int(slugCount)+i)
		if i == 0 {
			firstSlug = occSlug
		}
		occurrenceInput := input
		occurrenceInput.StartAt = occurrence.Start
		occurrenceInput.EndAt = occurrence.End
		created, err := q.CreateEvent(
			ctx,
			s.createParams(
				occurrenceInput,
				authorID,
				occSlug,
				recurringID,
				nollningSeasonID,
				committeeID,
			),
		)
		if err != nil {
			return nil, fmt.Errorf("create occurrence %d: %w", i, err)
		}
		if len(tagIDs) > 0 {
			if err := q.AddEventTags(ctx, db.AddEventTagsParams{
				EventID: created.ID,
				TagIds:  tagIDs,
			}); err != nil {
				return nil, fmt.Errorf("set occurrence %d tags: %w", i, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit tx: %w", err)
	}
	return s.getBySlugUnfiltered(ctx, firstSlug)
}

func (s *Service) createParams(
	input EventInput,
	authorID pgtype.UUID,
	eventSlug string,
	recurringParentID pgtype.UUID,
	nollningSeasonID pgtype.UUID,
	committeeID pgtype.UUID,
) db.CreateEventParams {
	return db.CreateEventParams{
		TitleSv:            input.TitleSv,
		TitleEn:            dbutil.ToText(input.TitleEn),
		DescriptionSv:      s.sanitizer.Sanitize(input.DescriptionSv),
		DescriptionEn:      dbutil.ToText(s.sanitizer.SanitizePtr(input.DescriptionEn)),
		Link:               dbutil.ToText(input.Link),
		Location:           dbutil.ToText(input.Location),
		Organizer:          input.Organizer,
		AuthorID:           authorID,
		ShortDescriptionSv: dbutil.ToText(input.ShortDescriptionSv),
		ShortDescriptionEn: dbutil.ToText(input.ShortDescriptionEn),
		StartDatetime:      dbutil.ToTimestamptz(&input.StartAt),
		EndDatetime:        dbutil.ToTimestamptz(&input.EndAt),
		Slug:               pgtype.Text{String: eventSlug, Valid: true},
		ImageUrl:           dbutil.ToText(input.ImageURL),
		AlarmActive:        pgtype.Bool{Bool: input.AlarmActive, Valid: true},
		IsCancelled:        pgtype.Bool{Bool: input.IsCancelled, Valid: true},
		RecurringParentID:  recurringParentID,
		NollningSeasonID:   nollningSeasonID,
		CommitteeID:        committeeID,
	}
}

// resolveCommittee validates input.CommitteeID (the organizing committee
// picked in the event form) and, when set, overwrites input.Organizer with
// the committee's Swedish name: the free-text organizer is what the ICS
// feed and older clients read. Without a committee the caller's free-text
// organizer is kept.
func (s *Service) resolveCommittee(ctx context.Context, input *EventInput) (pgtype.UUID, error) {
	committeeID, err := dbutil.ParseUUIDPtr(input.CommitteeID)
	if err != nil {
		return pgtype.UUID{}, invalidf("invalid committee id: %v", err)
	}
	if !committeeID.Valid {
		return committeeID, nil
	}
	name, err := s.queries.GetCommitteeNameSv(ctx, committeeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, invalidf("committee not found")
		}
		return pgtype.UUID{}, fmt.Errorf("get committee: %w", err)
	}
	input.Organizer = name
	return committeeID, nil
}

// Update replaces every writable field of an event. scope controls how a
// recurring occurrence's siblings are affected:
//   - This (default, and the only meaningful value for a non-recurring
//     event): only this occurrence is touched.
//   - Future/All: every sibling in the series (from this occurrence
//     onward, or all of them) gets the same new content, but each keeps
//     its own original date - only the submitted start/end time-of-day
//     shifts, reconstructed in Europe/Stockholm per sibling.
//
// Editing never changes author_id: it decides who may edit the event
// besides event:update holders, so the original author keeps that right.
func (s *Service) Update(
	ctx context.Context,
	eventSlug string,
	input EventInput,
	scope EditScope,
) (*EventDetail, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}

	current, err := s.queries.GetEventRowBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get event: %w", err)
	}

	if identity.MemberID == "" || dbutil.UUIDStr(current.AuthorMemberID) != identity.MemberID {
		if err := auth.Require(ctx, apinames.EventUpdate); err != nil {
			return nil, err
		}
	}
	if err := validateInput(input); err != nil {
		return nil, err
	}

	tagIDs, err := dbutil.ParseUUIDs(input.TagIDs)
	if err != nil {
		return nil, invalidf("invalid tag id: %v", err)
	}
	nollningSeasonID, err := dbutil.ParseUUIDPtr(input.NollningSeasonID)
	if err != nil {
		return nil, invalidf("invalid nollning season id: %v", err)
	}
	// Every save sends every field, so only a changed nollningSeasonId
	// needs the permission.
	if nollningSeasonID != current.NollningSeasonID {
		if err := auth.Require(ctx, apinames.NollningContentAssociate); err != nil {
			return nil, err
		}
	}

	committeeID, err := s.resolveCommittee(ctx, &input)
	if err != nil {
		return nil, err
	}

	targets := []db.ListEventSiblingsRow{{
		ID:            current.ID,
		Slug:          current.Slug,
		StartDatetime: current.StartDatetime,
		EndDatetime:   current.EndDatetime,
	}}
	seriesEdit := current.RecurringParentID.Valid && scope != EditScopeThis
	if seriesEdit {
		minStart := pgtype.Timestamptz{}
		if scope == EditScopeFuture {
			minStart = current.StartDatetime
		}
		siblings, err := s.queries.ListEventSiblings(ctx, db.ListEventSiblingsParams{
			RecurringParentID: current.RecurringParentID,
			MinStartDatetime:  minStart,
		})
		if err != nil {
			return nil, fmt.Errorf("list siblings: %w", err)
		}
		if len(siblings) > 0 {
			targets = siblings
		}
	}

	// A series is updated in one transaction, so it's never left half
	// edited.
	var updatedSlug string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		return s.updateTargets(ctx, q, targets, current.ID, input, seriesEdit, tagIDs,
			nollningSeasonID, committeeID, &updatedSlug)
	})
	if err != nil {
		return nil, err
	}
	return s.getBySlugUnfiltered(ctx, updatedSlug)
}

// updateTargets writes in to every event in targets (see Update).
func (s *Service) updateTargets(
	ctx context.Context,
	q *db.Queries,
	targets []db.ListEventSiblingsRow,
	currentID pgtype.UUID,
	input EventInput,
	seriesEdit bool,
	tagIDs []pgtype.UUID,
	nollningSeasonID, committeeID pgtype.UUID,
	updatedSlug *string,
) error {
	for i, target := range targets {
		startAt, endAt := input.StartAt, input.EndAt
		if seriesEdit {
			// Series edit (every target, including the occurrence being
			// edited): keep this occurrence's own date, apply only the
			// submitted time-of-day (see Update). A plain
			// This-scope edit instead takes the submitted start/end
			// exactly as given, free to change the date too.
			var err error
			startAt, endAt, err = retimeOccurrence(
				target.StartDatetime.Time,
				input.StartAt,
				input.EndAt,
			)
			if err != nil {
				return err
			}
		}
		occurrenceInput := input
		occurrenceInput.StartAt, occurrenceInput.EndAt = startAt, endAt

		updated, err := q.UpdateEvent(ctx, db.UpdateEventParams{
			ID:            target.ID,
			TitleSv:       occurrenceInput.TitleSv,
			TitleEn:       dbutil.ToText(occurrenceInput.TitleEn),
			DescriptionSv: s.sanitizer.Sanitize(occurrenceInput.DescriptionSv),
			DescriptionEn: dbutil.ToText(
				s.sanitizer.SanitizePtr(occurrenceInput.DescriptionEn),
			),
			Link:               dbutil.ToText(occurrenceInput.Link),
			Location:           dbutil.ToText(occurrenceInput.Location),
			Organizer:          occurrenceInput.Organizer,
			ShortDescriptionSv: dbutil.ToText(occurrenceInput.ShortDescriptionSv),
			ShortDescriptionEn: dbutil.ToText(occurrenceInput.ShortDescriptionEn),
			StartDatetime:      dbutil.ToTimestamptz(&occurrenceInput.StartAt),
			EndDatetime:        dbutil.ToTimestamptz(&occurrenceInput.EndAt),
			ImageUrl:           dbutil.ToText(occurrenceInput.ImageURL),
			AlarmActive:        pgtype.Bool{Bool: occurrenceInput.AlarmActive, Valid: true},
			IsCancelled:        pgtype.Bool{Bool: occurrenceInput.IsCancelled, Valid: true},
			NollningSeasonID:   nollningSeasonID,
			CommitteeID:        committeeID,
		})
		if err != nil {
			return fmt.Errorf("update occurrence %d: %w", i, err)
		}
		if err := setTags(ctx, q, updated.ID, tagIDs); err != nil {
			return err
		}
		if target.ID == currentID {
			*updatedSlug = updated.Slug.String
		}
	}
	return nil
}

// Delete soft-deletes an event (sets removed_at). It needs
// apinames.EventDelete; being the author isn't enough. scope works like
// Update's.
func (s *Service) Delete(ctx context.Context, eventSlug string, scope EditScope) error {
	if err := auth.Require(ctx, apinames.EventDelete); err != nil {
		return err
	}

	current, err := s.queries.GetEventRowBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("get event: %w", err)
	}

	if !current.RecurringParentID.Valid || scope == EditScopeThis {
		if err := s.queries.SoftDeleteEvent(ctx, current.ID); err != nil {
			return fmt.Errorf("delete event: %w", err)
		}
		return nil
	}

	minStart := pgtype.Timestamptz{}
	if scope == EditScopeFuture {
		minStart = current.StartDatetime
	}
	if err := s.queries.SoftDeleteEventSeries(ctx, db.SoftDeleteEventSeriesParams{
		RecurringParentID: current.RecurringParentID,
		MinStartDatetime:  minStart,
	}); err != nil {
		return fmt.Errorf("delete event series: %w", err)
	}
	return nil
}

// SetGoing marks the acting member as going, clearing any "interested"
// mark: a member is one or the other (see
// internal/db/queries/event_attendance.sql).
func (s *Service) SetGoing(ctx context.Context, eventSlug string) error {
	return s.setAttendance(ctx, eventSlug, true, false)
}

func (s *Service) SetInterested(ctx context.Context, eventSlug string) error {
	return s.setAttendance(ctx, eventSlug, false, true)
}

func (s *Service) ClearAttendance(ctx context.Context, eventSlug string) error {
	return s.setAttendance(ctx, eventSlug, false, false)
}

func (s *Service) setAttendance(
	ctx context.Context,
	eventSlug string,
	going, interested bool,
) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	eventRow, err := s.queries.GetEventForAttendance(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find event: %w", err)
	}
	eventID := eventRow.ID
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
	q := s.queries.WithTx(tx)

	if going {
		if err := q.AddEventGoing(
			ctx,
			db.AddEventGoingParams{EventID: eventID, MemberID: memberUUID},
		); err != nil {
			return fmt.Errorf("set going: %w", err)
		}
	} else if err := q.RemoveEventGoing(ctx, db.RemoveEventGoingParams{EventID: eventID, MemberID: memberUUID}); err != nil {
		return fmt.Errorf("clear going: %w", err)
	}
	if interested {
		if err := q.AddEventInterested(
			ctx,
			db.AddEventInterestedParams{EventID: eventID, MemberID: memberUUID},
		); err != nil {
			return fmt.Errorf("set interested: %w", err)
		}
	} else if err := q.RemoveEventInterested(ctx, db.RemoveEventInterestedParams{EventID: eventID, MemberID: memberUUID}); err != nil {
		return fmt.Errorf("clear interested: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	// Notify the organizer when going/interested is set, not cleared.
	// Best-effort: a failure is logged and doesn't fail the RSVP. Send
	// leaves out the sender, so RSVPing to your own event notifies nobody.
	notification := integrations.EventNotification{
		EventID:           dbutil.UUIDStr(eventID),
		Slug:              eventSlug,
		TitleSv:           eventRow.TitleSv,
		OrganizerMemberID: dbutil.UUIDStr(eventRow.AuthorID),
		ActingMemberID:    identity.MemberID,
	}
	if going {
		if err := s.notifier.NotifyEventGoing(ctx, notification); err != nil {
			slog.Error("events: notify organizer about going", "err", err)
		}
	} else if interested {
		if err := s.notifier.NotifyEventInterested(ctx, notification); err != nil {
			slog.Error("events: notify organizer about interest", "err", err)
		}
	}

	return nil
}

// AddComment adds a comment to an event. Requires apinames.EventComment.
func (s *Service) AddComment(ctx context.Context, eventSlug, content string) (*Comment, error) {
	if err := auth.Require(ctx, apinames.EventComment); err != nil {
		return nil, err
	}
	identity, _ := auth.FromContext(ctx)

	eventID, err := s.queries.GetLiveEventIDBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find event: %w", err)
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}

	// Checked after sanitizing too: escaping & and < can push a comment
	// past the column's length, and stripping tags can leave it empty.
	sanitized, err := comments.Normalize(s.sanitizer.Sanitize(content))
	if err != nil {
		return nil, invalidf("%v", err)
	}
	created, err := s.queries.CreateEventComment(ctx, db.CreateEventCommentParams{
		EventID:  eventID,
		MemberID: memberUUID,
		Content:  pgtype.Text{String: sanitized, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}

	return &Comment{
		ID:        dbutil.UUIDStr(created.ID),
		Content:   &sanitized,
		Published: created.Published.Time,
		Member:    Member{ID: identity.MemberID},
		CanDelete: true,
	}, nil
}

// RemoveComment lets a comment's own author, or anyone holding
// apinames.EventCommentDelete, delete it (see internal/comments.CanDelete).
func (s *Service) RemoveComment(ctx context.Context, eventSlug, commentID string) error {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return auth.ErrUnauthenticated
	}
	eventID, err := s.queries.GetEventIDBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find event: %w", err)
	}
	commentUUID, err := dbutil.ParseUUID(commentID)
	if err != nil {
		return invalidf("invalid comment id: %v", err)
	}
	authorID, err := s.queries.GetEventCommentMemberID(ctx, db.GetEventCommentMemberIDParams{
		CommentID: commentUUID,
		EventID:   eventID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find comment: %w", err)
	}
	if !comments.CanDelete(identity, apinames.EventCommentDelete, dbutil.UUIDStr(authorID)) {
		return auth.ErrForbidden
	}
	if err := s.queries.DeleteEventComment(ctx, db.DeleteEventCommentParams{
		CommentID: commentUUID,
		EventID:   eventID,
	}); err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}

// setTags replaces an event's tags. An unknown tag id fails on the
// foreign key, which the API answers with 422.
func setTags(ctx context.Context, q *db.Queries, eventID pgtype.UUID, tagIDs []pgtype.UUID) error {
	if err := q.ClearEventTags(ctx, eventID); err != nil {
		return fmt.Errorf("clear tags: %w", err)
	}
	if len(tagIDs) == 0 {
		return nil
	}
	if err := q.AddEventTags(ctx, db.AddEventTagsParams{
		EventID: eventID,
		TagIds:  tagIDs,
	}); err != nil {
		return fmt.Errorf("set tags: %w", err)
	}
	return nil
}

func (s *Service) getBySlugUnfiltered(ctx context.Context, eventSlug string) (*EventDetail, error) {
	row, err := s.queries.GetEventRowBySlug(ctx, dbutil.ToText(&eventSlug))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get event: %w", err)
	}
	return s.detail(ctx, db.ListEventsRow(row))
}

func (s *Service) detail(ctx context.Context, row db.ListEventsRow) (*EventDetail, error) {
	summary := toEventSummary(row, locale.FromContext(ctx))

	tagsByEvent, err := s.tagsByEvent(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	summary.Tags = orEmptyTags(tagsByEvent[summary.ID])

	commentRows, err := s.queries.ListEventComments(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	identity, _ := auth.FromContext(ctx)
	eventComments := make([]Comment, len(commentRows))
	for i, comment := range commentRows {
		eventComments[i] = Comment{
			CanDelete: comments.CanDelete(
				identity, apinames.EventCommentDelete, dbutil.UUIDStr(comment.MemberID),
			),
			ID:        dbutil.UUIDStr(comment.ID),
			Content:   dbutil.TextPtr(comment.Content),
			Published: comment.Published.Time,
			Member: Member{
				ID:          dbutil.UUIDStr(comment.MemberID),
				StudentID:   dbutil.TextPtr(comment.MemberStudentID),
				FirstName:   dbutil.TextPtr(comment.MemberFirstName),
				LastName:    dbutil.TextPtr(comment.MemberLastName),
				Nickname:    dbutil.TextPtr(comment.MemberNickname),
				PicturePath: dbutil.TextPtr(comment.MemberPicturePath),
			},
		}
	}

	contents := make([]string, len(eventComments))
	for i, c := range eventComments {
		contents[i] = dbutil.StringOr(c.Content, "")
	}
	taggedMembers, err := mentions.Resolve(ctx, s.queries, contents)
	if err != nil {
		return nil, err
	}

	going, err := s.queries.ListEventGoing(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list going: %w", err)
	}
	interested, err := s.queries.ListEventInterested(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list interested: %w", err)
	}

	goingMembers := make([]Member, len(going))
	for i, m := range going {
		goingMembers[i] = Member{
			ID:          dbutil.UUIDStr(m.ID),
			StudentID:   dbutil.TextPtr(m.StudentID),
			FirstName:   dbutil.TextPtr(m.FirstName),
			LastName:    dbutil.TextPtr(m.LastName),
			Nickname:    dbutil.TextPtr(m.Nickname),
			PicturePath: dbutil.TextPtr(m.PicturePath),
		}
	}
	interestedMembers := make([]Member, len(interested))
	for i, m := range interested {
		interestedMembers[i] = Member{
			ID:          dbutil.UUIDStr(m.ID),
			StudentID:   dbutil.TextPtr(m.StudentID),
			FirstName:   dbutil.TextPtr(m.FirstName),
			LastName:    dbutil.TextPtr(m.LastName),
			Nickname:    dbutil.TextPtr(m.Nickname),
			PicturePath: dbutil.TextPtr(m.PicturePath),
		}
	}

	var recurring *Recurrence
	if row.RecurringParentID.Valid {
		series, err := s.queries.GetRecurringEvent(ctx, row.RecurringParentID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("get recurring series: %w", err)
		}
		if err == nil {
			recurring = &Recurrence{
				Type:            RecurringType(series.RecurringType),
				SeparationCount: int(series.SeparationCount),
				EndAt:           series.EndDatetime.Time,
			}
		}
	}

	canEdit, canDelete := false, false
	if identity, ok := auth.FromContext(ctx); ok {
		// The same checks Update (author or EventUpdate) and Delete
		// (EventDelete only) make.
		canEdit = (identity.MemberID != "" && dbutil.UUIDStr(row.AuthorMemberID) == identity.MemberID) ||
			identity.Has(apinames.EventUpdate)
		canDelete = identity.Has(apinames.EventDelete)
	}

	return &EventDetail{
		EventSummary:  summary,
		Comments:      eventComments,
		TaggedMembers: taggedMembers,
		Going:         orEmptyMembers(goingMembers),
		Interested:    orEmptyMembers(interestedMembers),
		CanEdit:       canEdit,
		CanDelete:     canDelete,
		Recurring:     recurring,
	}, nil
}

func (s *Service) tagsByEvent(ctx context.Context, ids []pgtype.UUID) (map[string][]Tag, error) {
	result := make(map[string][]Tag, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := s.queries.ListTagsForEvents(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list event tags: %w", err)
	}
	language := locale.FromContext(ctx)
	for _, r := range rows {
		eventID := dbutil.UUIDStr(r.EventID)
		nameEn := dbutil.TextPtr(r.NameEn)
		result[eventID] = append(result[eventID], Tag{
			ID:        dbutil.UUIDStr(r.ID),
			Name:      dbutil.ResolveName(r.NameSv, nameEn, language),
			NameSv:    r.NameSv,
			NameEn:    nameEn,
			Color:     dbutil.TextPtr(r.Color),
			IsDefault: r.IsDefault.Bool,
		})
	}
	return result, nil
}
