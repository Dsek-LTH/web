package cafe

import (
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
)

type TimeSlot string

const (
	TimeSlotDayManager TimeSlot = "DAYMANAGER"
	TimeSlotShift1     TimeSlot = "SHIFT_1"
	TimeSlotShift2     TimeSlot = "SHIFT_2"
	TimeSlotShift3     TimeSlot = "SHIFT_3"
)

func (TimeSlot) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "CafeTimeSlot", "DAYMANAGER", "SHIFT_1", "SHIFT_2", "SHIFT_3")
}

// ShiftAction is what toggling a shift did.
type ShiftAction string

const (
	ShiftSignedUp   ShiftAction = "signed_up"
	ShiftQuit       ShiftAction = "quit"
	ShiftReassigned ShiftAction = "reassigned"
)

func (ShiftAction) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "CafeShiftAction", "signed_up", "quit", "reassigned")
}

// CafeOpeningHours is one "cafe:open*" markdown page (see
// Service.ListOpeningHours), with both languages and the resolved one.
type CafeOpeningHours struct {
	Name       string  `json:"name"                 doc:"The info page's name, e.g. cafe:open:0; edit it with PUT /info-pages/{slug}."`
	Markdown   string  `json:"markdown"             doc:"markdownEn or markdownSv, resolved from Accept-Language."`
	MarkdownSv string  `json:"markdownSv"`
	MarkdownEn *string `json:"markdownEn,omitempty"`
	CanEdit    bool    `json:"canEdit"              doc:"Whether the caller may save it (markdown:update, or markdowns:<name>:update)."`
}

// CafeShift is one cafe shift, with its worker.
type CafeShift struct {
	ID       string          `json:"id"`
	Date     time.Time       `json:"date"     doc:"The day."`
	TimeSlot TimeSlot        `json:"timeSlot" doc:"DAYMANAGER is the day's manager; SHIFT_1 to SHIFT_3 are its shifts."`
	Worker   apitypes.Member `json:"worker"   doc:"Who works the shift."`
}

// Ciabatta is a ciabatta_of_the_week row.
type Ciabatta struct {
	ID   string `json:"id"`
	Year int32  `json:"year"`
	Week int32  `json:"week" doc:"ISO week number."`
	Name string `json:"name" doc:"The ciabatta."`
}

// CafeSchedule is one week's shifts and ciabatta. Year/Week are the week
// shown (the current one if the request omitted them), so a client can
// link to the next and previous week without doing week arithmetic.
type CafeSchedule struct {
	Year     int32       `json:"year"               doc:"ISO year of the week shown."`
	Week     int32       `json:"week"               doc:"ISO week shown."`
	Shifts   []CafeShift `json:"shifts"             doc:"Every filled shift that week; a missing slot is open."`
	Ciabatta *Ciabatta   `json:"ciabatta,omitempty" doc:"That week's ciabatta, if set."`
}

// CafeShiftToggleInput is POST /cafe/shifts/toggle's body (see
// Service.SetShift). StudentID defaults to the caller; anyone else's
// needs CafeEditWorkers.
type CafeShiftToggleInput struct {
	Date      string   `json:"date"                doc:"YYYY-MM-DD."`
	TimeSlot  TimeSlot `json:"timeSlot"`
	StudentID *string  `json:"studentId,omitempty" doc:"Who to put on the shift; the caller if omitted. Anyone else needs cafe:edit_workers."`
}

// CafeShiftResult is SetShift's response. Action says which of the three
// outcomes happened, for the frontend to pick its message.
type CafeShiftResult struct {
	Action ShiftAction `json:"action"          doc:"What happened."`
	Shift  *CafeShift  `json:"shift,omitempty" doc:"The shift now. Omitted after quit."`
}

// CiabattaInput is PUT /cafe/ciabattas/{year}/{week}'s body; it creates
// or replaces that week's ciabatta.
type CiabattaInput struct {
	Name string `json:"name" doc:"The ciabatta."`
}
