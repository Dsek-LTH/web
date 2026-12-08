package events

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// Shared DTOs, aliased from internal/apitypes (see its doc comment for
// why).
type (
	Member    = apitypes.Member
	Tag       = apitypes.Tag
	Comment   = apitypes.Comment
	Committee = apitypes.Committee
)

// EventSummary is the list-view shape: going/interested/comments are
// counts only; EventDetail adds the full lists.
type EventSummary struct {
	ID                 string    `json:"id"`
	Slug               string    `json:"slug"                         doc:"URL key."`
	Title              string    `json:"title"                        doc:"titleEn or titleSv, resolved from Accept-Language."`
	TitleSv            string    `json:"titleSv"`
	TitleEn            *string   `json:"titleEn,omitempty"`
	Description        string    `json:"description"                  doc:"descriptionEn or descriptionSv, resolved from Accept-Language. Markdown."`
	DescriptionSv      string    `json:"descriptionSv"`
	DescriptionEn      *string   `json:"descriptionEn,omitempty"`
	ShortDescription   *string   `json:"shortDescription,omitempty"   doc:"shortDescriptionEn or shortDescriptionSv, resolved from Accept-Language."`
	ShortDescriptionSv *string   `json:"shortDescriptionSv,omitempty"`
	ShortDescriptionEn *string   `json:"shortDescriptionEn,omitempty"`
	Link               *string   `json:"link,omitempty"               doc:"External link, e.g. a sign-up form."`
	Location           *string   `json:"location,omitempty"`
	Organizer          string    `json:"organizer"                    doc:"Free text; the committee's Swedish name when committeeId is set."`
	ImageURL           *string   `json:"imageUrl,omitempty"`
	StartAt            time.Time `json:"startAt"`
	EndAt              time.Time `json:"endAt"`
	AlarmActive        bool      `json:"alarmActive"                  doc:"Sets off the alarm (GET /alarm) while the event runs."`
	IsCancelled        bool      `json:"isCancelled"`
	RecurringParentID  *string   `json:"recurringParentId,omitempty"  doc:"The recurring series this event is an occurrence of."`
	Author             Member    `json:"author"                       doc:"Who created the event."`
	Tags               []Tag     `json:"tags"`
	// CommitteeID/Committee are the organizing committee picked in the
	// event form; Organizer carries its Swedish name as text too (see
	// Service.resolveCommittee). Committee has only id, name, shortName
	// and symbolUrl, and is nil without one.
	CommitteeID     *string    `json:"committeeId,omitempty" doc:"The organizing committee."`
	Committee       *Committee `json:"committee,omitempty"   doc:"The organizing committee: id, name, shortName and symbolUrl only."`
	CommentCount    int        `json:"commentCount"`
	GoingCount      int        `json:"goingCount"`
	InterestedCount int        `json:"interestedCount"`
	// NollningSeasonID associates this event with a nollning season - see
	// articles.ArticleSummary's identical field.
	NollningSeasonID *string `json:"nollningSeasonId,omitempty" doc:"The nollning season the event belongs to."`
}

type EventDetail struct {
	EventSummary
	Comments []Comment `json:"comments" doc:"Newest first."`
	// TaggedMembers are the members @mentioned in Comments (by the
	// "[@Name](/members/<studentId>)" markdown the comment form inserts),
	// so the frontend can render each mention with the member's current
	// name.
	TaggedMembers []Member `json:"taggedMembers" doc:"Members @mentioned in the comments, with their current names."`
	Going         []Member `json:"going"`
	Interested    []Member `json:"interested"`
	// CanEdit/CanDelete are whether the caller may edit (author or
	// EventUpdate) or delete (EventDelete) this event, from the same checks
	// Update and Delete make. The frontend reads these rather than deciding
	// itself.
	CanEdit   bool `json:"canEdit"   doc:"Whether the caller may edit the event (its author, or event:update)."`
	CanDelete bool `json:"canDelete" doc:"Whether the caller may delete the event (event:delete)."`
	// Recurring is the series this event belongs to (its type, separation
	// and last day), nil for a one-off event - so the edit form can show
	// the series' own settings instead of form defaults.
	Recurring *Recurrence `json:"recurring,omitempty" doc:"The series this event belongs to. Omitted for a one-off event."`
	// RemovedAt is only ever set by GetDeleted (includeDeleted=true), the
	// one read that returns a removed event, so the page can say so.
	RemovedAt *time.Time `json:"removedAt,omitempty" doc:"When the event was removed. Omitted for an event that isn't removed."`
}

// EventList is one page of events.
type EventList struct {
	Events    []EventSummary `json:"events"`
	PageCount int            `json:"pageCount" doc:"Number of pages at this pageSize."`
}

// EditScope selects how an edit or delete of one occurrence of a
// recurring series affects the others. For an event that isn't part of a
// series it is always This.
type EditScope string

const (
	EditScopeThis   EditScope = "THIS"
	EditScopeFuture EditScope = "FUTURE"
	EditScopeAll    EditScope = "ALL"
)

func (EditScope) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "EventEditScope", "THIS", "FUTURE", "ALL")
}

// RecurringType is how often a series repeats (the recurring_type enum).
type RecurringType string

func (RecurringType) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "RecurringType", "DAILY", "WEEKLY", "MONTHLY", "YEARLY")
}

// Recurrence describes a recurring series: on Create (when non-nil) the
// series to make, on EventDetail the series an event belongs to.
type Recurrence struct {
	Type            RecurringType `json:"type"`
	SeparationCount int           `json:"separationCount" doc:"Repeat every separationCount+1 periods; 0 is every period."`
	EndAt           time.Time     `json:"endAt"           doc:"The series' last day (inclusive)."`
}

// EventInput is an event's writable fields, for create and update (which
// replaces every field). Recurring is only used on create; Update and
// Delete take EditScope instead.
type EventInput struct {
	TitleSv            string      `json:"titleSv"`
	TitleEn            *string     `json:"titleEn"`
	DescriptionSv      string      `json:"descriptionSv"       doc:"Markdown."`
	DescriptionEn      *string     `json:"descriptionEn"       doc:"Markdown."`
	ShortDescriptionSv *string     `json:"shortDescriptionSv"`
	ShortDescriptionEn *string     `json:"shortDescriptionEn"`
	Link               *string     `json:"link"`
	Location           *string     `json:"location"`
	Organizer          string      `json:"organizer"           doc:"Overwritten with the committee's Swedish name when committeeId is set."`
	ImageURL           *string     `json:"imageUrl"`
	StartAt            time.Time   `json:"startAt"`
	EndAt              time.Time   `json:"endAt"`
	AlarmActive        bool        `json:"alarmActive"`
	IsCancelled        bool        `json:"isCancelled"`
	TagIDs             []string    `json:"tagIds"`
	CommitteeID        *string     `json:"committeeId"`
	Recurring          *Recurrence `json:"recurring,omitempty" doc:"Create only: make a whole series, one event per occurrence."`
	NollningSeasonID   *string     `json:"nollningSeasonId"    doc:"Setting or changing it needs nollning:content:associate."`
}

// AttendanceStatus is the signed-in member's RSVP to an event.
type AttendanceStatus string

func (AttendanceStatus) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "EventAttendanceStatus", "going", "interested", "none")
}

// AttendanceInput sets the signed-in member's RSVP.
type AttendanceInput struct {
	Status AttendanceStatus `json:"status" doc:"going and interested are mutually exclusive; none clears both."`
}

// Span selects which time window ListParams covers: upcoming (ends after
// now, soonest first), past (starts before now, most recent first), or an
// explicit From/To range (overlapping [From, To), soonest first - the
// events page's week/month views).
type Span string

const (
	SpanUpcoming Span = "upcoming"
	SpanPast     Span = "past"
	SpanRange    Span = "range"
)

func (Span) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "EventSpan", "upcoming", "past", "range")
}

type ListParams struct {
	Search           *string
	TagIDs           []string
	Span             Span
	From, To         *time.Time
	NollningSeasonID *string
	// IncludeNollning lists nollning season content too, which is left out
	// unless NollningSeasonID picks a season.
	IncludeNollning bool
	// IncludeRemoved lists soft-removed events too - the admin
	// all-events page; requires apinames.EventUpdate.
	IncludeRemoved bool
	Page           int
	PageSize       int
}

func (p ListParams) window(
	now time.Time,
) (after, before pgtype.Timestamptz, descending bool, err error) {
	switch p.Span {
	case SpanUpcoming, "":
		return dbutil.ToTimestamptz(&now), pgtype.Timestamptz{}, false, nil
	case SpanPast:
		return pgtype.Timestamptz{}, dbutil.ToTimestamptz(&now), true, nil
	case SpanRange:
		if p.From == nil || p.To == nil {
			return after, before, false, invalidf("range span needs both from and to")
		}
		return dbutil.ToTimestamptz(p.From), dbutil.ToTimestamptz(p.To), false, nil
	default:
		return after, before, false, invalidf("unknown span %q", p.Span)
	}
}
