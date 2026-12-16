// Package tickets is the free-ticket releases:
// a release offers a fixed number of tickets to an event; requests made
// during the grace window after it opens go into a lottery, later ones
// get a free ticket or join the waitlist, and an offer not accepted in
// time passes to the next in line. Every change to a release runs under
// a row lock (withReleaseLock) so it can't be oversold.
//
// Queue entries and created_by hold the member's student id, not their
// member id.
package tickets

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, queries: db.New(pool)}
}

func (s *Service) CreateRelease(ctx context.Context, input CreateReleaseInput) (Release, error) {
	if err := auth.Require(ctx, apinames.WebshopCreate); err != nil {
		return Release{}, err
	}
	studentID, err := actingStudentID(ctx)
	if err != nil {
		return Release{}, err
	}
	input.CreatedBy = studentID
	// The release drops out of listings once its event is over - always
	// the real event's end, never caller-supplied.
	eventUUID, err := parseUUID(input.EventID)
	if err != nil {
		return Release{}, ErrInvalidInput
	}
	end, err := s.queries.GetTicketEventEnd(ctx, eventUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Release{}, fmt.Errorf("%w: event not found", ErrInvalidInput)
		}
		return Release{}, err
	}
	input.ExpiresAt = end.Time
	eventID, err := parseUUID(input.EventID)
	if err != nil {
		return Release{}, ErrInvalidInput
	}
	if input.Title == "" || input.Quantity <= 0 || input.CreatedBy == "" {
		return Release{}, ErrInvalidInput
	}
	if !input.ClosesAt.After(input.OpensAt) {
		return Release{}, ErrInvalidInput
	}
	if !input.ExpiresAt.After(input.ClosesAt) {
		return Release{}, ErrInvalidInput
	}

	grace := input.GraceWindowSeconds
	if grace == 0 {
		grace = 60
	}
	offer := input.OfferWindowSeconds
	if offer == 0 {
		offer = 300
	}

	created, err := s.queries.CreateRelease(ctx, db.CreateReleaseParams{
		EventID:            eventID,
		Title:              input.Title,
		Description:        input.Description,
		Location:           input.Location,
		Quantity:           int32(input.Quantity),
		OpensAt:            pgtype.Timestamptz{Time: input.OpensAt, Valid: true},
		ClosesAt:           pgtype.Timestamptz{Time: input.ClosesAt, Valid: true},
		ExpiresAt:          pgtype.Timestamptz{Time: input.ExpiresAt, Valid: true},
		GraceWindowSeconds: int32(grace),
		OfferWindowSeconds: int32(offer),
		CreatedBy:          input.CreatedBy,
	})
	if err != nil {
		return Release{}, err
	}
	return toRelease(created), nil
}

// UpdateRelease changes the editable fields of a release. If quantity
// increases and the lottery has already run, the newly freed slots are
// immediately offered to the front of the waitlist, same as a cancellation
// would.
func (s *Service) UpdateRelease(
	ctx context.Context,
	releaseID string,
	input UpdateReleaseInput,
) (Release, error) {
	if err := auth.Require(ctx, apinames.WebshopManage); err != nil {
		return Release{}, err
	}
	var result Release
	err := s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			if input.Title == "" || input.Quantity <= 0 {
				return ErrInvalidInput
			}
			if !input.ClosesAt.After(release.OpensAt.Time) {
				return ErrInvalidInput
			}
			if !release.ExpiresAt.Time.After(input.ClosesAt) {
				return ErrInvalidInput
			}

			claimed, err := q.CountGrantedOrAccepted(ctx, release.ID)
			if err != nil {
				return err
			}
			if int64(input.Quantity) < claimed {
				return ErrInvalidInput
			}

			updated, err := q.UpdateRelease(ctx, db.UpdateReleaseParams{
				ID:          release.ID,
				Title:       input.Title,
				Description: input.Description,
				Location:    input.Location,
				Quantity:    int32(input.Quantity),
				ClosesAt:    pgtype.Timestamptz{Time: input.ClosesAt, Valid: true},
			})
			if err != nil {
				return err
			}

			if release.Status == ReleaseStatusLotteryDone && updated.Quantity > release.Quantity {
				if err := s.promoteWaitlist(
					ctx,
					q,
					updated,
					int(updated.Quantity-release.Quantity),
				); err != nil {
					return err
				}
			}

			result = toRelease(updated)
			return nil
		},
	)
	if err != nil {
		return Release{}, err
	}
	return result, nil
}

func (s *Service) GetRelease(ctx context.Context, releaseID string) (Release, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return Release{}, ErrInvalidInput
	}
	r, err := s.queries.GetRelease(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Release{}, ErrNotFound
		}
		return Release{}, err
	}
	return toRelease(r), nil
}

// ListReleases returns releases, newest opens_at first. By default, releases
// whose linked event is over are excluded (the public browsing view);
// includeExpired lifts that for admin use, so past events stay reviewable.
func (s *Service) ListReleases(ctx context.Context, includeExpired bool) ([]Release, error) {
	if includeExpired {
		if err := auth.Require(ctx, apinames.WebshopCreate); err != nil {
			return nil, err
		}
	}
	var rows []db.TicketRelease
	var err error
	if includeExpired {
		rows, err = s.queries.ListAllReleases(ctx)
	} else {
		rows, err = s.queries.ListReleases(ctx)
	}
	if err != nil {
		return nil, err
	}
	out := make([]Release, len(rows))
	for i, r := range rows {
		out[i] = toRelease(r)
	}
	return out, nil
}

// ListEntriesForMember returns every queue entry a member has ever had,
// across all releases, newest first - their "my tickets" view.
func (s *Service) ListEntriesForMember(
	ctx context.Context,
	memberID string,
) ([]MemberEntry, error) {
	rows, err := s.queries.ListEntriesForMember(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]MemberEntry, len(rows))
	for i, row := range rows {
		out[i] = MemberEntry{
			QueueEntry: toQueueEntry(db.TicketQueueEntry{
				ID:             row.ID,
				ReleaseID:      row.ReleaseID,
				MemberID:       row.MemberID,
				Status:         row.Status,
				QueuePosition:  row.QueuePosition,
				OfferExpiresAt: row.OfferExpiresAt,
				RequestedAt:    row.RequestedAt,
				UpdatedAt:      row.UpdatedAt,
			}),
			ReleaseTitle: row.ReleaseTitle,
		}
	}
	return out, nil
}

// ListAcceptedEntriesForRelease returns everyone with a confirmed ticket for
// one release, oldest first - the admin roster.
func (s *Service) ListAcceptedEntriesForRelease(
	ctx context.Context,
	releaseID string,
) ([]QueueEntry, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	rows, err := s.queries.ListAcceptedEntriesForRelease(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]QueueEntry, len(rows))
	for i, r := range rows {
		out[i] = toQueueEntry(r)
	}
	return out, nil
}

func (s *Service) GetCounts(ctx context.Context, releaseID string) (Counts, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return Counts{}, ErrInvalidInput
	}
	row, err := s.queries.GetReleaseCounts(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Counts{}, ErrNotFound
		}
		return Counts{}, err
	}
	return Counts{
		Quantity:   int(row.Quantity),
		Claimed:    int(row.Claimed),
		Accepted:   int(row.Accepted),
		Waitlisted: int(row.Waitlisted),
	}, nil
}

// GetCountsForReleases is GetCounts for many releases in one query, keyed by
// release ID.
func (s *Service) GetCountsForReleases(
	ctx context.Context,
	releaseIDs []string,
) (map[string]Counts, error) {
	ids := make([]pgtype.UUID, len(releaseIDs))
	for i, releaseID := range releaseIDs {
		id, err := parseUUID(releaseID)
		if err != nil {
			return nil, ErrInvalidInput
		}
		ids[i] = id
	}
	rows, err := s.queries.ListReleaseCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Counts, len(rows))
	for _, row := range rows {
		out[row.ID.String()] = Counts{
			Quantity:   int(row.Quantity),
			Claimed:    int(row.Claimed),
			Accepted:   int(row.Accepted),
			Waitlisted: int(row.Waitlisted),
		}
	}
	return out, nil
}

func (s *Service) Status(ctx context.Context, releaseID, memberID string) (QueueEntry, error) {
	id, err := parseUUID(releaseID)
	if err != nil {
		return QueueEntry{}, ErrInvalidInput
	}
	e, err := s.queries.GetQueueEntry(
		ctx,
		db.GetQueueEntryParams{ReleaseID: id, MemberID: memberID},
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QueueEntry{}, ErrEntryNotFound
		}
		return QueueEntry{}, err
	}
	return toQueueEntry(e), nil
}

// RequestTicket joins the grace-window pool if the lottery for this release
// hasn't run yet, or - once it has - immediately grants a ticket if one is
// free, otherwise appends to the tail of the waitlist. Calling it again for
// the same member is a no-op that just returns their existing entry, unless
// that entry was cancelled or expired - then it's treated as a fresh request.
func (s *Service) RequestTicket(
	ctx context.Context,
	releaseID, memberID string,
) (QueueEntry, error) {
	var result db.TicketQueueEntry
	err := s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			if time.Now().Before(release.OpensAt.Time) {
				return ErrNotOpenYet
			}
			if time.Now().After(release.ClosesAt.Time) {
				return ErrClosed
			}
			// A removed event's release takes no more requests.
			if _, err := q.GetTicketEventEnd(ctx, release.EventID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrClosed
				}
				return fmt.Errorf("get release event: %w", err)
			}

			if release.Status != ReleaseStatusLotteryDone {
				e, err := q.InsertQueueEntry(
					ctx,
					db.InsertQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
				)
				if err != nil {
					return err
				}
				result = e
				return nil
			}

			existing, err := q.GetQueueEntry(
				ctx,
				db.GetQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err == nil && existing.Status != EntryStatusCancelled &&
				existing.Status != EntryStatusExpired {
				result = existing
				return nil
			}
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			entry, err := q.InsertQueueEntry(
				ctx,
				db.InsertQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				return err
			}

			claimed, err := q.CountGrantedOrAccepted(ctx, release.ID)
			if err != nil {
				return err
			}

			if int32(claimed) < release.Quantity {
				offerExpiresAt := offerDeadline(release)
				if err := q.GrantEntry(
					ctx,
					db.GrantEntryParams{
						ID:             entry.ID,
						ReleaseID:      release.ID,
						OfferExpiresAt: offerExpiresAt,
					},
				); err != nil {
					return err
				}
				entry.Status = EntryStatusGranted
				entry.OfferExpiresAt = offerExpiresAt
			} else {
				waitlisted, err := q.CountWaitlisted(ctx, release.ID)
				if err != nil {
					return err
				}
				position := pgtype.Int4{Int32: int32(waitlisted), Valid: true}
				if err := q.WaitlistEntry(
					ctx,
					db.WaitlistEntryParams{
						ID:            entry.ID,
						ReleaseID:     release.ID,
						QueuePosition: position,
					},
				); err != nil {
					return err
				}
				entry.Status = EntryStatusWaitlisted
				entry.QueuePosition = position
			}
			result = entry
			return nil
		},
	)
	if err != nil {
		return QueueEntry{}, err
	}
	return toQueueEntry(result), nil
}

func (s *Service) Accept(ctx context.Context, releaseID, memberID string) error {
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			rows, err := q.AcceptEntry(
				ctx,
				db.AcceptEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				return err
			}
			if rows == 0 {
				return ErrOfferNotActive
			}
			return nil
		},
	)
}

// Cancel withdraws a member's request, offer, or waitlist spot. If they held
// an active granted-but-unaccepted offer, the freed slot is immediately
// offered to whoever is at the front of the waitlist; if they held a
// waitlist spot, everyone behind them moves up one.
func (s *Service) Cancel(ctx context.Context, releaseID, memberID string) error {
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			entry, err := q.GetQueueEntry(
				ctx,
				db.GetQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrEntryNotFound
				}
				return err
			}

			rows, err := q.CancelEntry(
				ctx,
				db.CancelEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				return err
			}
			if rows == 0 {
				return ErrEntryNotFound
			}

			if entry.Status == EntryStatusGranted && release.Status == ReleaseStatusLotteryDone {
				return s.promoteWaitlist(ctx, q, release, 1)
			}
			if entry.Status == EntryStatusWaitlisted && entry.QueuePosition.Valid {
				return q.CloseWaitlistGap(
					ctx,
					db.CloseWaitlistGapParams{
						ReleaseID:     release.ID,
						QueuePosition: entry.QueuePosition,
					},
				)
			}
			return nil
		},
	)
}

// CheckIn marks a member's accepted ticket as used, recording the acting
// member as who did it. Needs webshop:manage. Idempotent: checking in
// someone who is already checked in succeeds without changing anything,
// so two staff members admitting the same person at once see no error.
func (s *Service) CheckIn(ctx context.Context, releaseID, memberID string) error {
	if err := auth.Require(ctx, apinames.WebshopManage); err != nil {
		return err
	}
	checkedInBy, err := actingStudentID(ctx)
	if err != nil {
		return err
	}
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			entry, err := q.GetQueueEntry(
				ctx,
				db.GetQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrEntryNotFound
				}
				return fmt.Errorf("tickets: check in %s: %w", memberID, err)
			}
			if entry.Status != EntryStatusAccepted {
				return ErrNotAccepted
			}
			if entry.CheckedInAt.Valid {
				return nil
			}
			_, err = q.CheckInEntry(ctx, db.CheckInEntryParams{
				ReleaseID:   release.ID,
				MemberID:    memberID,
				CheckedInBy: pgtype.Text{String: checkedInBy, Valid: true},
			})
			if err != nil {
				return fmt.Errorf("tickets: check in %s: %w", memberID, err)
			}
			return nil
		},
	)
}

// UndoCheckIn reverts a check-in, e.g. after a mis-tap. Needs
// webshop:manage. Idempotent: undoing someone who isn't checked in
// succeeds without changing anything.
func (s *Service) UndoCheckIn(ctx context.Context, releaseID, memberID string) error {
	if err := auth.Require(ctx, apinames.WebshopManage); err != nil {
		return err
	}
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			_, err := q.GetQueueEntry(
				ctx,
				db.GetQueueEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrEntryNotFound
				}
				return fmt.Errorf("tickets: undo check-in %s: %w", memberID, err)
			}
			_, err = q.UndoCheckInEntry(
				ctx,
				db.UndoCheckInEntryParams{ReleaseID: release.ID, MemberID: memberID},
			)
			if err != nil {
				return fmt.Errorf("tickets: undo check-in %s: %w", memberID, err)
			}
			return nil
		},
	)
}

// RunLottery performs the grace-window lottery for a release: pending
// entries are shuffled, the first `quantity` are granted a ticket, the rest
// become an ordered waitlist. Safe to call more than once - a no-op once the
// release has already moved past the "scheduled" phase.
func (s *Service) RunLottery(ctx context.Context, releaseID string) error {
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			if release.Status != ReleaseStatusScheduled {
				return nil
			}

			pending, err := q.ListPendingForUpdate(ctx, release.ID)
			if err != nil {
				return err
			}

			granted, waitlisted := runLottery(
				rand.New(rand.NewSource(time.Now().UnixNano())),
				pending,
				int(release.Quantity),
			)

			offerExpiresAt := offerDeadline(release)
			for _, e := range granted {
				if err := q.GrantEntry(
					ctx,
					db.GrantEntryParams{
						ID:             e.ID,
						ReleaseID:      release.ID,
						OfferExpiresAt: offerExpiresAt,
					},
				); err != nil {
					return err
				}
			}
			for i, e := range waitlisted {
				position := pgtype.Int4{Int32: int32(i), Valid: true}
				if err := q.WaitlistEntry(
					ctx,
					db.WaitlistEntryParams{
						ID:            e.ID,
						ReleaseID:     release.ID,
						QueuePosition: position,
					},
				); err != nil {
					return err
				}
			}

			return q.SetReleaseStatus(
				ctx,
				db.SetReleaseStatusParams{ID: release.ID, Status: ReleaseStatusLotteryDone},
			)
		},
	)
}

// SweepExpiredOffers expires any granted-but-unaccepted offers past their
// deadline and promotes the same number of entries from the front of the
// waitlist into fresh offers. Called periodically by Scheduler.RunSweepLoop
// for every release that currently has an active offer.
func (s *Service) SweepExpiredOffers(ctx context.Context, releaseID string) error {
	return s.withReleaseLock(
		ctx,
		releaseID,
		func(ctx context.Context, q *db.Queries, release db.TicketRelease) error {
			expired, err := q.ListExpiredGrantedForUpdate(ctx, release.ID)
			if err != nil {
				return err
			}
			for _, e := range expired {
				if err := q.ExpireEntry(ctx, e.ID); err != nil {
					return err
				}
			}
			if len(expired) == 0 {
				return nil
			}
			return s.promoteWaitlist(ctx, q, release, len(expired))
		},
	)
}

// ListScheduledReleases returns releases whose lottery hasn't run yet -
// used at startup to re-arm in-process timers that don't survive a restart.
func (s *Service) ListScheduledReleases(ctx context.Context) ([]Release, error) {
	rows, err := s.queries.ListScheduledReleases(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Release, len(rows))
	for i, r := range rows {
		out[i] = toRelease(r)
	}
	return out, nil
}

// ListReleaseIDsWithActiveOffers returns releases that currently have at
// least one granted-but-unaccepted offer, i.e. that need an expiry sweep.
func (s *Service) ListReleaseIDsWithActiveOffers(ctx context.Context) ([]string, error) {
	rows, err := s.queries.ListReleasesWithActiveOffers(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID.String()
	}
	return ids, nil
}

func (s *Service) promoteWaitlist(
	ctx context.Context,
	q *db.Queries,
	release db.TicketRelease,
	n int,
) error {
	// Past expires_at the release is hidden from every listing, so a fresh
	// offer could never be seen or accepted - stop advancing the waitlist.
	if time.Now().After(release.ExpiresAt.Time) {
		return nil
	}
	front, err := q.ListWaitlistFrontForUpdate(
		ctx,
		db.ListWaitlistFrontForUpdateParams{ReleaseID: release.ID, Limit: int32(n)},
	)
	if err != nil {
		return err
	}
	if len(front) == 0 {
		return nil
	}
	offerExpiresAt := offerDeadline(release)
	for _, e := range front {
		if err := q.GrantEntry(
			ctx,
			db.GrantEntryParams{ID: e.ID, ReleaseID: release.ID, OfferExpiresAt: offerExpiresAt},
		); err != nil {
			return err
		}
	}
	return q.DecrementWaitlistPositions(ctx, db.DecrementWaitlistPositionsParams{
		ReleaseID:     release.ID,
		QueuePosition: pgtype.Int4{Int32: int32(len(front)), Valid: true},
	})
}

// withReleaseLock runs fn inside a transaction with the release row locked
// via SELECT ... FOR UPDATE, serializing every state change for one release
// through Postgres so overselling is impossible even under a simultaneous
// burst of requests.
func (s *Service) withReleaseLock(
	ctx context.Context,
	releaseID string,
	fn func(ctx context.Context, q *db.Queries, release db.TicketRelease) error,
) error {
	id, err := parseUUID(releaseID)
	if err != nil {
		return ErrInvalidInput
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := s.queries.WithTx(tx)
	release, err := q.LockRelease(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if err := fn(ctx, q, release); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func offerDeadline(release db.TicketRelease) pgtype.Timestamptz {
	return pgtype.Timestamptz{
		Time:  time.Now().Add(time.Duration(release.OfferWindowSeconds) * time.Second),
		Valid: true,
	}
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return pgtype.UUID{}, err
	}
	return u, nil
}

func toRelease(release db.TicketRelease) Release {
	return Release{
		ID:                 release.ID.String(),
		EventID:            release.EventID.String(),
		Title:              release.Title,
		Description:        release.Description,
		Location:           release.Location,
		Quantity:           int(release.Quantity),
		OpensAt:            release.OpensAt.Time,
		ClosesAt:           release.ClosesAt.Time,
		ExpiresAt:          release.ExpiresAt.Time,
		GraceWindowSeconds: int(release.GraceWindowSeconds),
		OfferWindowSeconds: int(release.OfferWindowSeconds),
		Status:             release.Status,
		CreatedBy:          release.CreatedBy,
		CreatedAt:          release.CreatedAt.Time,
	}
}

func toQueueEntry(entry db.TicketQueueEntry) QueueEntry {
	out := QueueEntry{
		ID:          entry.ID.String(),
		ReleaseID:   entry.ReleaseID.String(),
		MemberID:    entry.MemberID,
		Status:      entry.Status,
		RequestedAt: entry.RequestedAt.Time,
		UpdatedAt:   entry.UpdatedAt.Time,
	}
	if entry.QueuePosition.Valid {
		pos := int(entry.QueuePosition.Int32)
		out.QueuePosition = &pos
	}
	if entry.OfferExpiresAt.Valid {
		t := entry.OfferExpiresAt.Time
		out.OfferExpiresAt = &t
	}
	out.CheckedInAt = dbutil.TimePtr(entry.CheckedInAt)
	out.CheckedInBy = dbutil.TextPtr(entry.CheckedInBy)
	return out
}

// actingStudentID is the acting member's student id - what queue entries
// are keyed by.
func actingStudentID(ctx context.Context) (string, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.StudentID == "" {
		return "", auth.ErrUnauthenticated
	}
	return identity.StudentID, nil
}

// ActingStudentID exposes actingStudentID to the API layer, which passes
// it to the member actions (RequestTicket, Accept, Cancel, Status,
// ListEntriesForMember).
func ActingStudentID(ctx context.Context) (string, error) { return actingStudentID(ctx) }

// RosterEntry is one confirmed ticket with the member holding it, for the
// admin roster (and its CSV export).
type RosterEntry struct {
	StudentID      string
	FirstName      *string
	LastName       *string
	Nickname       *string
	PicturePath    *string
	FoodPreference *string
	RequestedAt    time.Time
	UpdatedAt      time.Time
	CheckedInAt    *time.Time
	IsMember       bool
}

// ListRoster lists a release's confirmed tickets, in request order. Requires
// webshop:manage - the same policy that gates reading members' food
// preferences, which the roster shows.
func (s *Service) ListRoster(ctx context.Context, releaseID string) ([]RosterEntry, error) {
	if err := auth.Require(ctx, apinames.WebshopManage); err != nil {
		return nil, err
	}
	id, err := parseUUID(releaseID)
	if err != nil {
		return nil, ErrInvalidInput
	}
	if _, err := s.queries.GetRelease(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	rows, err := s.queries.ListTicketRoster(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]RosterEntry, len(rows))
	for i, row := range rows {
		out[i] = RosterEntry{
			StudentID:      row.MemberID,
			FirstName:      dbutil.TextPtr(row.FirstName),
			LastName:       dbutil.TextPtr(row.LastName),
			Nickname:       dbutil.TextPtr(row.Nickname),
			PicturePath:    dbutil.TextPtr(row.PicturePath),
			FoodPreference: dbutil.TextPtr(row.FoodPreference),
			RequestedAt:    row.RequestedAt.Time,
			UpdatedAt:      row.UpdatedAt.Time,
			CheckedInAt:    dbutil.TimePtr(row.CheckedInAt),
			IsMember:       row.IsMember,
		}
	}
	return out, nil
}
