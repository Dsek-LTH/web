package notifications

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
)

// RealNotifier implements integrations.Notifier. Callers pass what
// happened; the notification's title and message are written here.
type RealNotifier struct {
	service *Service
}

func NewRealNotifier(service *Service) *RealNotifier {
	return &RealNotifier{service: service}
}

var _ integrations.Notifier = (*RealNotifier)(nil)

// stockholm is the time zone booking times are written in; they're stored
// and passed around in UTC.
var stockholm = mustLoadLocation("Europe/Stockholm")

func mustLoadLocation(name string) *time.Location {
	language, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return language
}

// bookingTime formats t as "DD/MM HH:mm" in Swedish time.
func bookingTime(t time.Time) string {
	return t.In(stockholm).Format("02/01 15:04")
}

// NotifyNewArticle notifies the members following the article's tags.
func (n *RealNotifier) NotifyNewArticle(
	ctx context.Context,
	article integrations.ArticleNotification,
) error {
	var tagIDs []pgtype.UUID
	var err error
	if len(article.TagIDs) > 0 {
		tagIDs, err = dbutil.ParseUUIDs(article.TagIDs)
		if err != nil {
			return invalidf("invalid tag id: %v", err)
		}
	}
	var memberIDs []string
	if len(tagIDs) > 0 {
		rows, err := n.service.queries.ListMembersSubscribedToAnyTag(ctx, tagIDs)
		if err != nil {
			return fmt.Errorf("list tag-subscribed members: %w", err)
		}
		memberIDs = make([]string, len(rows))
		for i, id := range rows {
			memberIDs[i] = dbutil.UUIDStr(id)
		}
		if len(memberIDs) == 0 {
			return nil
		}
	} else {
		return nil
	}

	message := article.NotificationText
	if message == "" {
		message = cut(plainText(article.BodySv), 254)
	}

	params := SendParams{
		Title:     article.HeaderSv,
		Message:   message,
		Type:      TypeNewArticle,
		Link:      "/news/" + article.Slug,
		MemberIDs: memberIDs,
	}
	if article.AuthorID != "" {
		params.FromAuthorID = &article.AuthorID
	}
	return n.service.Send(ctx, params)
}

// NotifyLike notifies an article's author of a like.
func (n *RealNotifier) NotifyLike(ctx context.Context, like integrations.LikeNotification) error {
	likerName, err := n.service.memberFullName(ctx, like.LikedByMemberID)
	if err != nil {
		return err
	}
	fromMemberID := like.LikedByMemberID
	return n.service.Send(ctx, SendParams{
		Title:        like.HeaderSv,
		Message:      fmt.Sprintf("%s har gillat din nyhet", likerName),
		Type:         TypeNewsLike,
		Link:         "/news/" + like.Slug,
		MemberIDs:    []string{like.ArticleAuthorMemberID},
		FromMemberID: &fromMemberID,
	})
}

// NotifyNewBookingRequest notifies the building manager (KM) of a new
// booking request. The bookable names are in the booker's language.
func (n *RealNotifier) NotifyNewBookingRequest(
	ctx context.Context,
	booking integrations.BookingRequestNotification,
) error {
	requesterName, err := n.service.memberPlainName(ctx, booking.RequesterMemberID)
	if err != nil {
		return err
	}
	return n.service.Send(ctx, SendParams{
		Title: fmt.Sprintf("New booking request: %s", booking.Event),
		Message: fmt.Sprintf(
			"%s wants to book '%s' from %s until %s.",
			requesterName, strings.Join(booking.BookableNames, ", "),
			bookingTime(booking.Start), bookingTime(booking.End),
		),
		Type:      TypeBookingRequest,
		Link:      "/bookings/admin/" + booking.BookingRequestID,
		MemberIDs: []string{booking.RecipientMemberID},
	})
}

// NotifyBookingRequestStatus tells the booker their request was accepted
// or rejected. The reviewing admin
// (RequesterMemberID here) is the sender, so they're shown as such and
// aren't notified when reviewing their own request.
func (n *RealNotifier) NotifyBookingRequestStatus(
	ctx context.Context,
	b integrations.BookingRequestNotification,
) error {
	params := SendParams{
		Title:     fmt.Sprintf("Booking request %s", b.Status),
		Message:   fmt.Sprintf("Your booking request for %s has been %s", b.Event, b.Status),
		Type:      TypeBookingRequest,
		Link:      "/bookings",
		MemberIDs: []string{b.RecipientMemberID},
	}
	if b.RequesterMemberID != "" {
		fromMemberID := b.RequesterMemberID
		params.FromMemberID = &fromMemberID
	}
	return n.service.Send(ctx, params)
}

// NotifyEventGoing tells an event's author someone is going.
func (n *RealNotifier) NotifyEventGoing(
	ctx context.Context,
	e integrations.EventNotification,
) error {
	return n.notifyEventRSVP(ctx, e, TypeEventGoing, "kommer på ditt event.")
}

// NotifyEventInterested tells an event's author someone is interested.
func (n *RealNotifier) NotifyEventInterested(
	ctx context.Context,
	e integrations.EventNotification,
) error {
	return n.notifyEventRSVP(ctx, e, TypeEventInterested, "är intresserad av ditt event.")
}

// NotifyPing tells a member they were pinged.
func (n *RealNotifier) NotifyPing(ctx context.Context, ping integrations.PingNotification) error {
	senderName, err := n.service.memberFullName(ctx, ping.FromMemberID)
	if err != nil {
		return err
	}
	fromMemberID := ping.FromMemberID
	return n.service.Send(ctx, SendParams{
		Title:        "PING!",
		Message:      senderName + " har pingat dig!",
		Type:         TypePing,
		Link:         "/members/" + ping.FromStudentID,
		MemberIDs:    []string{ping.ToMemberID},
		FromMemberID: &fromMemberID,
	})
}

// NotifyBirthdayWish tells a member someone wished them a happy birthday.
// pings.Service.SendBirthdayWish keeps it to once per sender and year
// (birthday_wishes). The link carries the birthday's year because
// notifications dedupe on (type, link, sender) while the row exists: a
// wish the receiver never deleted mustn't swallow next year's.
func (n *RealNotifier) NotifyBirthdayWish(
	ctx context.Context,
	wish integrations.BirthdayWishNotification,
) error {
	senderName, err := n.service.memberFullName(ctx, wish.FromMemberID)
	if err != nil {
		return err
	}
	fromMemberID := wish.FromMemberID
	return n.service.Send(ctx, SendParams{
		Title:        "Födelsedagshälsning",
		Message:      senderName + " har skickat en födelsedagshälsning till dig! 🎂",
		Type:         TypeBirthdayWish,
		Link:         fmt.Sprintf("/members/%s?birthday=%d", wish.ToStudentID, wish.Year),
		MemberIDs:    []string{wish.ToMemberID},
		FromMemberID: &fromMemberID,
	})
}

func (n *RealNotifier) notifyEventRSVP(
	ctx context.Context,
	event integrations.EventNotification,
	notifType NotificationType,
	suffix string,
) error {
	actorName, err := n.service.memberFullName(ctx, event.ActingMemberID)
	if err != nil {
		return err
	}
	fromMemberID := event.ActingMemberID
	return n.service.Send(ctx, SendParams{
		Title:        event.TitleSv,
		Message:      fmt.Sprintf("%s %s", actorName, suffix),
		Type:         notifType,
		Link:         "/events/" + event.Slug,
		MemberIDs:    []string{event.OrganizerMemberID},
		FromMemberID: &fromMemberID,
	})
}

// memberFullName is a member's name (see fullName) for message text.
func (s *Service) memberFullName(ctx context.Context, memberID string) (string, error) {
	uuid, err := dbutil.ParseUUID(memberID)
	if err != nil {
		return "", invalidf("invalid member id: %v", err)
	}
	row, err := s.queries.GetMemberNameForNotification(ctx, uuid)
	if err != nil {
		return "", fmt.Errorf("get member name: %w", err)
	}
	return fullName(
		dbutil.TextPtr(row.FirstName),
		dbutil.TextPtr(row.Nickname),
		dbutil.TextPtr(row.LastName),
	), nil
}

// memberPlainName is a member's first and last name, without the
// nickname, for the booking-request message.
func (s *Service) memberPlainName(ctx context.Context, memberID string) (string, error) {
	uuid, err := dbutil.ParseUUID(memberID)
	if err != nil {
		return "", invalidf("invalid member id: %v", err)
	}
	row, err := s.queries.GetMemberNameForNotification(ctx, uuid)
	if err != nil {
		return "", fmt.Errorf("get member name: %w", err)
	}
	first, last := "", ""
	if row.FirstName.Valid {
		first = row.FirstName.String
	}
	if row.LastName.Valid {
		last = row.LastName.String
	}
	return strings.TrimSpace(fmt.Sprintf("%s %s", first, last)), nil
}
