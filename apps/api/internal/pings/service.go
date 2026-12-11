// Package pings lets one member "ping" another: a counter per pair of
// members plus a notification to the receiver. On someone's birthday,
// members can also send them a birthday wish, which is only a
// notification.
package pings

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
	"github.com/dsek-lth/web/apps/api/internal/integrations"
	"github.com/dsek-lth/web/apps/api/internal/members"
)

var (
	ErrNotFound     = errors.New("pings: not found")
	ErrInvalidInput = errors.New("pings: invalid input")
)

type Service struct {
	dbtx     db.DBTX
	queries  *db.Queries
	notifier integrations.Notifier
}

func NewService(dbtx db.DBTX, notifier integrations.Notifier) *Service {
	return &Service{dbtx: dbtx, queries: db.New(dbtx), notifier: notifier}
}

// Ping records a ping from the acting member to the member with studentID
// and notifies them. The pair shares one row, which keeps the direction of
// the first ping between them.
func (s *Service) Ping(ctx context.Context, studentID string) error {
	if err := auth.Require(ctx, apinames.MemberPing); err != nil {
		return err
	}
	identity, _ := auth.FromContext(ctx)
	if identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	fromID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return fmt.Errorf("invalid acting member id: %w", err)
	}
	receiver, err := s.queries.GetMemberByStudentID(
		ctx,
		pgtype.Text{String: studentID, Valid: true},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get receiver: %w", err)
	}
	if receiver.ID == fromID {
		return fmt.Errorf("%w: you can't ping yourself", ErrInvalidInput)
	}

	previous, err := s.queries.FindPingBetween(ctx, db.FindPingBetweenParams{
		MemberA: fromID,
		MemberB: receiver.ID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = s.queries.CreatePing(ctx, db.CreatePingParams{
			FromMember: fromID,
			ToMember:   receiver.ID,
		})
	case err == nil:
		err = s.queries.RecordPing(ctx, db.RecordPingParams{
			ID:               previous.ID,
			SentByFromMember: previous.FromMember == fromID,
		})
	}
	if err != nil {
		return fmt.Errorf("record ping: %w", err)
	}

	return s.notifier.NotifyPing(ctx, integrations.PingNotification{
		FromMemberID:  identity.MemberID,
		FromStudentID: identity.StudentID,
		ToMemberID:    dbutil.UUIDStr(receiver.ID),
	})
}

// SendBirthdayWish notifies the member with studentID that the acting
// member wishes them a happy birthday. members.CheckBirthdayWish decides
// who may: only on the receiver's birthday (Swedish time) and never to
// yourself. A sender wishes a receiver at most once a year, recorded in
// birthday_wishes rather than read from the notification, which the
// receiver can delete; a repeat notifies nobody and returns Sent false.
func (s *Service) SendBirthdayWish(
	ctx context.Context,
	studentID string,
) (*BirthdayWishResult, error) {
	if err := auth.Require(ctx, apinames.MemberPing); err != nil {
		return nil, err
	}
	identity, _ := auth.FromContext(ctx)
	if identity.MemberID == "" {
		return nil, auth.ErrUnauthenticated
	}
	senderID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, fmt.Errorf("pings: parse acting member id: %w", err)
	}
	receiver, err := s.queries.GetMemberProfile(
		ctx,
		pgtype.Text{String: studentID, Valid: true},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("pings: get birthday wish receiver %s: %w", studentID, err)
	}
	receiverID := dbutil.UUIDStr(receiver.ID)
	now := time.Now()
	err = members.CheckBirthdayWish(identity, receiverID, receiver.BirthDate, now)
	if err != nil {
		return nil, err
	}

	year := members.BirthdayYear(now)
	sent := false
	// The wish is only kept if the notification went out, so a failed send
	// can be retried the same year.
	err = s.inTx(ctx, func(q *db.Queries) error {
		created, err := q.CreateBirthdayWish(ctx, db.CreateBirthdayWishParams{
			SenderMemberID:   senderID,
			ReceiverMemberID: receiver.ID,
			Year:             int32(year), //nolint:gosec // a calendar year fits in int32
		})
		if err != nil {
			return fmt.Errorf("pings: record birthday wish to %s: %w", studentID, err)
		}
		if created == 0 {
			return nil
		}
		sent = true
		return s.notifier.NotifyBirthdayWish(ctx, integrations.BirthdayWishNotification{
			FromMemberID: identity.MemberID,
			ToMemberID:   receiverID,
			ToStudentID:  studentID,
			Year:         year,
		})
	})
	if err != nil {
		return nil, err
	}
	return &BirthdayWishResult{Sent: sent}, nil
}

// inTx runs fn in a transaction when the service has a pool (or is itself
// in one, which nests as a savepoint).
func (s *Service) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	beginner, ok := s.dbtx.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	})
	if !ok {
		return fn(s.queries)
	}
	return pgx.BeginFunc(ctx, beginner, func(tx pgx.Tx) error {
		return fn(s.queries.WithTx(tx))
	})
}
