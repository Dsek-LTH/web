// Package cafe is the café committee's own features behind /cafe/*: shift
// scheduling, the ciabatta of the week and the opening hours. The
// committee page itself comes from internal/committees.
package cafe

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/markdown"
)

var (
	ErrNotFound     = errors.New("cafe: not found")
	ErrInvalidInput = errors.New("cafe: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

type Service struct {
	queries *db.Queries
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx)}
}

// ListOpeningHours lists every markdown page named "cafe:open*", by name,
// for anyone. They're edited like any markdown page, through
// PUT /info-pages/{slug}.
func (s *Service) ListOpeningHours(ctx context.Context) ([]CafeOpeningHours, error) {
	rows, err := s.queries.ListMarkdownsByPrefix(ctx, "cafe:open%")
	if err != nil {
		return nil, fmt.Errorf("list opening hours: %w", err)
	}
	language := locale.FromContext(ctx)
	out := make([]CafeOpeningHours, len(rows))
	for i, row := range rows {
		out[i] = toOpeningHour(row, language)
		out[i].CanEdit = markdown.CanEditPage(ctx, row.Name)
	}
	return out, nil
}

// GetSchedule returns the shifts and the ciabatta of the week for one ISO
// week (Monday to Sunday), the current one when year/week are omitted.
// Without CafeSeeAllWeeks a caller may only view the current week through
// two weeks ahead; other weeks answer 403.
func (s *Service) GetSchedule(ctx context.Context, year, week *int32) (*CafeSchedule, error) {
	targetYear, targetWeek, err := resolveTargetWeek(ctx, year, week)
	if err != nil {
		return nil, err
	}

	weekStart := mondayOfISOWeek(int(targetYear), int(targetWeek))
	weekEnd := weekStart.AddDate(0, 0, 6)

	rows, err := s.queries.ListCafeShiftsInRange(ctx, db.ListCafeShiftsInRangeParams{
		StartDate: pgtype.Timestamp{Time: weekStart, Valid: true},
		EndDate:   pgtype.Timestamp{Time: weekEnd, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list shifts: %w", err)
	}
	shifts := make([]CafeShift, len(rows))
	for i, row := range rows {
		shifts[i] = toShift(shiftRow(row))
	}

	var ciabatta *Ciabatta
	ciabattaRow, err := s.queries.GetCiabattaByYearWeek(ctx, db.GetCiabattaByYearWeekParams{
		Year: targetYear,
		Week: targetWeek,
	})
	if err == nil {
		c := toCiabatta(ciabattaRow)
		ciabatta = &c
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get ciabatta: %w", err)
	}

	return &CafeSchedule{
		Year:     targetYear,
		Week:     targetWeek,
		Shifts:   shifts,
		Ciabatta: ciabatta,
	}, nil
}

// resolveTargetWeek defaults year/week to the current ISO week and enforces
// the CafeSeeAllWeeks window described on GetSchedule.
func resolveTargetWeek(ctx context.Context, year, week *int32) (int32, int32, error) {
	curYear, curWeek := swedishNow().ISOWeek()

	targetYear := int32(curYear)
	if year != nil {
		targetYear = *year
	}
	targetWeek := int32(curWeek)
	if week != nil {
		targetWeek = *week
	}
	if targetWeek < 1 || targetWeek > 53 {
		return 0, 0, invalidf("week must be between 1 and 53")
	}

	hasSeeAll := false
	if identity, ok := auth.FromContext(ctx); ok {
		hasSeeAll = identity.Has(apinames.CafeSeeAllWeeks)
	}
	if !hasSeeAll {
		curMonday := mondayOfISOWeek(curYear, curWeek)
		targetMonday := mondayOfISOWeek(int(targetYear), int(targetWeek))
		diffWeeks := int(targetMonday.Sub(curMonday).Hours() / (24 * 7))
		if diffWeeks < 0 || diffWeeks > 2 {
			return 0, 0, auth.ErrForbidden
		}
	}
	return targetYear, targetWeek, nil
}

// mondayOfISOWeek returns the Monday (00:00 UTC) of the given ISO-8601
// week.
func mondayOfISOWeek(year, week int) time.Time {
	// Jan 4th always falls in ISO week 1.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	daysSinceMonday := (int(jan4.Weekday()) + 6) % 7
	week1Monday := jan4.AddDate(0, 0, -daysSinceMonday)
	return week1Monday.AddDate(0, 0, (week-1)*7)
}

// now is the clock; tests replace it.
var now = time.Now

var stockholm = func() *time.Location {
	language, err := time.LoadLocation("Europe/Stockholm")
	if err != nil {
		panic(err)
	}
	return language
}()

// swedishNow is the current time in Sweden. The cafe's weeks and days are
// Swedish ones: in UTC, Monday 00:00-01:00 (02:00 in summer) is still the
// previous Sunday, so "this week" and "today" would be a day behind.
func swedishNow() time.Time {
	return now().In(stockholm)
}

// today is today's date in Sweden, as midnight UTC - the form shift dates
// are parsed into.
func today() time.Time {
	t := swedishNow()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func validTimeSlot(t TimeSlot) bool {
	switch t {
	case TimeSlotDayManager, TimeSlotShift1, TimeSlotShift2, TimeSlotShift3:
		return true
	}
	return false
}

// SetShift toggles a shift for the caller, or with CafeEditWorkers for
// another member: it signs them up for a free shift, takes them off their
// own, or (admins only) hands someone else's to them. The caller knows
// from the schedule it shows which of these a click means. Requires a
// signed-in member.
func (s *Service) SetShift(
	ctx context.Context,
	input CafeShiftToggleInput,
) (*CafeShiftResult, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return nil, auth.ErrUnauthenticated
	}
	isAdmin := identity.Has(apinames.CafeEditWorkers)

	targetStudentID := identity.StudentID
	if input.StudentID != nil && *input.StudentID != "" {
		targetStudentID = *input.StudentID
	}
	if targetStudentID != identity.StudentID && !isAdmin {
		return nil, auth.ErrForbidden
	}
	if !validTimeSlot(input.TimeSlot) {
		return nil, invalidf("invalid timeSlot %q", input.TimeSlot)
	}

	date, err := time.ParseInLocation("2006-01-02", input.Date, time.UTC)
	if err != nil {
		return nil, invalidf("invalid date %q, expected YYYY-MM-DD", input.Date)
	}

	targetMember, err := s.queries.GetMemberByStudentID(ctx, dbutil.ToText(&targetStudentID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, invalidf("member %q does not exist", targetStudentID)
		}
		return nil, fmt.Errorf("look up member: %w", err)
	}

	dayShifts, err := s.queries.ListCafeShiftsInRange(ctx, db.ListCafeShiftsInRangeParams{
		StartDate: pgtype.Timestamp{Time: date, Valid: true},
		EndDate:   pgtype.Timestamp{Time: date, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("list day shifts: %w", err)
	}

	var existing *db.ListCafeShiftsInRangeRow
	for i := range dayShifts {
		if dayShifts[i].TimeSlot == db.TimeSlots(input.TimeSlot) {
			existing = &dayShifts[i]
			break
		}
	}

	if existing == nil {
		return s.createShift(ctx, identity, isAdmin, date, input.TimeSlot, targetMember, dayShifts)
	}
	return s.resolveExistingShift(ctx, isAdmin, targetStudentID, targetMember, date, *existing)
}

func (s *Service) createShift(
	ctx context.Context,
	identity *auth.Identity,
	isAdmin bool,
	date time.Time,
	slot TimeSlot,
	targetMember db.GetMemberByStudentIDRow,
	dayShifts []db.ListCafeShiftsInRangeRow,
) (*CafeShiftResult, error) {
	if slot == TimeSlotDayManager && !identity.Has(apinames.CafeDayManager) && !isAdmin {
		return nil, auth.ErrForbidden
	}
	if !isAdmin && date.Before(today()) {
		return nil, invalidf("cannot sign up for a shift in the past")
	}
	if !isAdmin {
		// One shift per day. Only non-admins get here, and they can only
		// sign themselves up, so the caller's shifts are the target's.
		for _, d := range dayShifts {
			if d.TimeSlot != db.TimeSlots(slot) &&
				d.WorkerStudentID.Valid && d.WorkerStudentID.String == identity.StudentID {
				return nil, invalidf("you already have a shift this day")
			}
		}
	}

	row, err := s.queries.CreateCafeShift(ctx, db.CreateCafeShiftParams{
		Date:     pgtype.Timestamp{Time: date, Valid: true},
		WorkerID: targetMember.ID,
		TimeSlot: db.TimeSlots(slot),
	})
	if err != nil {
		return nil, fmt.Errorf("create shift: %w", err)
	}
	shift, err := s.reloadShift(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	return &CafeShiftResult{Action: ShiftSignedUp, Shift: shift}, nil
}

func (s *Service) resolveExistingShift(
	ctx context.Context,
	isAdmin bool,
	targetStudentID string,
	targetMember db.GetMemberByStudentIDRow,
	date time.Time,
	existing db.ListCafeShiftsInRangeRow,
) (*CafeShiftResult, error) {
	if existing.WorkerStudentID.Valid && existing.WorkerStudentID.String == targetStudentID {
		// Quitting one's own shift (or, for an admin, anyone's). Non-admins
		// must quit more than a day before the shift's date.
		if !isAdmin && !date.After(today().AddDate(0, 0, 1)) {
			return nil, invalidf("too close to the shift date to cancel")
		}
		n, err := s.queries.DeleteCafeShift(ctx, existing.ID)
		if err != nil {
			return nil, fmt.Errorf("delete shift: %w", err)
		}
		if n == 0 {
			return nil, ErrNotFound
		}
		return &CafeShiftResult{Action: ShiftQuit}, nil
	}

	// Someone else already has this shift - only an admin may reassign it.
	if !isAdmin {
		return nil, auth.ErrForbidden
	}
	row, err := s.queries.UpdateCafeShiftWorker(ctx, db.UpdateCafeShiftWorkerParams{
		ID:       existing.ID,
		WorkerID: targetMember.ID,
	})
	if err != nil {
		return nil, fmt.Errorf("reassign shift: %w", err)
	}
	shift, err := s.reloadShift(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	return &CafeShiftResult{Action: ShiftReassigned, Shift: shift}, nil
}

func (s *Service) reloadShift(ctx context.Context, id pgtype.UUID) (*CafeShift, error) {
	row, err := s.queries.GetCafeShiftByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("reload shift: %w", err)
	}
	shift := toShift(shiftRow(row))
	return &shift, nil
}

// SetCiabatta sets the ciabatta of the week for a given year and week.
func (s *Service) SetCiabatta(
	ctx context.Context,
	year, week int32,
	input CiabattaInput,
) (*Ciabatta, error) {
	if err := auth.Require(ctx, apinames.CafeEditCiabattas); err != nil {
		return nil, err
	}
	if input.Name == "" {
		return nil, invalidf("name is required")
	}
	if week < 1 || week > 53 {
		return nil, invalidf("week must be between 1 and 53")
	}
	row, err := s.queries.UpsertCiabatta(ctx, db.UpsertCiabattaParams{
		Year: year,
		Week: week,
		Name: input.Name,
	})
	if err != nil {
		return nil, fmt.Errorf("upsert ciabatta: %w", err)
	}
	c := toCiabatta(row)
	return &c, nil
}
