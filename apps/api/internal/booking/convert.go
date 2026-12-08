package booking

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

func toBookableCategory(row db.BookableCategory) BookableCategory {
	return BookableCategory{
		ID:     dbutil.UUIDStr(row.ID),
		Name:   row.NameSv,
		NameSv: row.NameSv,
		NameEn: dbutil.TextPtr(row.NameEn),
	}
}

// bookableRow is the shape of the sqlc rows that join a bookable with its
// category (ListBookablesRow, GetBookableByIDRow). Both queries select the
// same columns in the same order, so each converts with a plain type
// conversion.
type bookableRow struct {
	ID               pgtype.UUID
	NameSv           string
	NameEn           pgtype.Text
	IsDisabled       bool
	Door             pgtype.Text
	CategoryID       pgtype.UUID
	CategoryIDJoined pgtype.UUID
	CategoryNameSv   pgtype.Text
	CategoryNameEn   pgtype.Text
}

func toBookable(row bookableRow) Bookable {
	bookable := Bookable{
		ID:         dbutil.UUIDStr(row.ID),
		Name:       row.NameSv,
		NameSv:     row.NameSv,
		NameEn:     dbutil.TextPtr(row.NameEn),
		IsDisabled: row.IsDisabled,
		Door:       dbutil.TextPtr(row.Door),
		CategoryID: dbutil.UUIDStrPtr(row.CategoryID),
	}
	if row.CategoryIDJoined.Valid {
		bookable.Category = &BookableCategory{
			ID:     dbutil.UUIDStr(row.CategoryIDJoined),
			Name:   row.CategoryNameSv.String,
			NameSv: row.CategoryNameSv.String,
			NameEn: dbutil.TextPtr(row.CategoryNameEn),
		}
	}
	return bookable
}

// bookableNoCategoryRow is a bookable row without its category, as
// Create/Update return it and the booking-request join selects it.
type bookableNoCategoryRow struct {
	ID         pgtype.UUID
	NameSv     string
	NameEn     pgtype.Text
	IsDisabled bool
	Door       pgtype.Text
	CategoryID pgtype.UUID
}

func toBookableNoCategory(row bookableNoCategoryRow) Bookable {
	return Bookable{
		ID:         dbutil.UUIDStr(row.ID),
		Name:       row.NameSv,
		NameSv:     row.NameSv,
		NameEn:     dbutil.TextPtr(row.NameEn),
		IsDisabled: row.IsDisabled,
		Door:       dbutil.TextPtr(row.Door),
		CategoryID: dbutil.UUIDStrPtr(row.CategoryID),
	}
}

// bookerRow is the booker's columns in every joined booking-request row
// (Get/List/ListConflicting). They're all NULL when there's no booker
// (a LEFT JOIN), which converts to a nil member.
type bookerRow struct {
	BookerMemberID    pgtype.UUID
	BookerStudentID   pgtype.Text
	BookerFirstName   pgtype.Text
	BookerLastName    pgtype.Text
	BookerNickname    pgtype.Text
	BookerPicturePath pgtype.Text
}

func toBooker(row bookerRow) *apitypes.Member {
	if !row.BookerMemberID.Valid {
		return nil
	}
	return &apitypes.Member{
		ID:          dbutil.UUIDStr(row.BookerMemberID),
		StudentID:   dbutil.TextPtr(row.BookerStudentID),
		FirstName:   dbutil.TextPtr(row.BookerFirstName),
		LastName:    dbutil.TextPtr(row.BookerLastName),
		Nickname:    dbutil.TextPtr(row.BookerNickname),
		PicturePath: dbutil.TextPtr(row.BookerPicturePath),
	}
}

// bookingRequestRow adapts the shared booking_requests-plus-booker column
// shape (GetBookingRequestByIDRow, ListUpcomingBookingRequestsRow,
// ListConflictingBookingRequestsRow all share it structurally).
type bookingRequestRow struct {
	ID       pgtype.UUID
	BookerID pgtype.UUID
	Start    pgtype.Timestamptz
	End      pgtype.Timestamptz
	Created  pgtype.Timestamptz
	Event    pgtype.Text
	Status   db.BookingRequestStatus
	bookerRow
}

func toBookingRequest(row bookingRequestRow) BookingRequest {
	return BookingRequest{
		ID:        dbutil.UUIDStr(row.ID),
		Event:     dbutil.TextPtr(row.Event),
		Start:     dbutil.TimePtr(row.Start),
		End:       dbutil.TimePtr(row.End),
		Created:   dbutil.TimePtr(row.Created),
		Status:    BookingRequestStatus(row.Status),
		Booker:    toBooker(row.bookerRow),
		Bookables: []Bookable{},
	}
}

func orEmptyBookables(bookables []Bookable) []Bookable {
	if bookables == nil {
		return []Bookable{}
	}
	return bookables
}
