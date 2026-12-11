package members

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
)

var stockholm = mustLoadLocation("Europe/Stockholm")

func mustLoadLocation(name string) *time.Location {
	language, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return language
}

// BirthdayOn reports whether someone born on birthDate has their birthday
// on now's date in Swedish time. A 29 February birthday falls on 1 March
// in other years.
func BirthdayOn(birthDate pgtype.Date, now time.Time) bool {
	if !birthDate.Valid {
		return false
	}
	today := now.In(stockholm)
	b := birthDate.Time
	birthday := time.Date(today.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return birthday.Month() == today.Month() && birthday.Day() == today.Day()
}

// CheckBirthdayWish returns nil when identity may send the member
// receiverID, born on birthDate, a birthday wish at now: a signed-in
// member with core:member:ping, not the receiver, on the receiver's
// birthday. pings.Service.SendBirthdayWish runs it before sending and
// Profile turns it into canSendBirthdayWish, so the button and the write
// can't disagree.
func CheckBirthdayWish(
	identity *auth.Identity,
	receiverID string,
	birthDate pgtype.Date,
	now time.Time,
) error {
	if identity == nil || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	if !identity.Has(apinames.MemberPing) {
		return auth.ErrForbidden
	}
	if identity.MemberID == receiverID {
		return invalidf("you can't send yourself a birthday wish")
	}
	if !BirthdayOn(birthDate, now) {
		return invalidf("it isn't the member's birthday today")
	}
	return nil
}

// BirthdayYear is the year of now in Swedish time, which a birthday wish
// sent at now belongs to.
func BirthdayYear(now time.Time) int {
	return now.In(stockholm).Year()
}
