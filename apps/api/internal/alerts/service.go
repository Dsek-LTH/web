// Package alerts is the site-wide banner messages, managed at
// /admin/alerts, which members can dismiss for themselves.
package alerts

import (
	"context"
	"errors"
	"fmt"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
)

var (
	ErrNotFound     = errors.New("alerts: not found")
	ErrInvalidInput = errors.New("alerts: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

// validSeverities are the severities Alert.svelte has an icon for; it has
// no fallback for anything else.
var validSeverities = map[string]bool{
	"info": true, "success": true, "warning": true, "error": true,
}

type Service struct {
	queries *db.Queries
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx)}
}

// List lists the alerts that aren't removed, for anyone. ClosedByMe is
// whether the acting member dismissed it (always false when anonymous).
func (s *Service) List(ctx context.Context) ([]Alert, error) {
	rows, err := s.queries.ListActiveAlerts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list alerts: %w", err)
	}

	closed := map[string]bool{}
	if identity, ok := auth.FromContext(ctx); ok && identity.MemberID != "" {
		memberID, err := dbutil.ParseUUID(identity.MemberID)
		if err == nil {
			ids, err := s.queries.ListClosedAlertIDsForMember(ctx, memberID)
			if err != nil {
				return nil, fmt.Errorf("list closed alerts: %w", err)
			}
			for _, id := range ids {
				closed[dbutil.UUIDStr(id)] = true
			}
		}
	}

	language := locale.FromContext(ctx)
	out := make([]Alert, len(rows))
	for i, row := range rows {
		id := dbutil.UUIDStr(row.ID)
		out[i] = Alert{
			ID:         id,
			Severity:   Severity(row.Severity),
			Message:    dbutil.ResolveName(row.MessageSv, &row.MessageEn, language),
			MessageSv:  row.MessageSv,
			MessageEn:  row.MessageEn,
			CreatedAt:  row.CreatedAt.Time,
			ClosedByMe: closed[id],
		}
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, input AlertInput) (*Alert, error) {
	if err := auth.Require(ctx, apinames.AlertManage); err != nil {
		return nil, err
	}
	if !validSeverities[string(input.Severity)] {
		return nil, invalidf("invalid severity %q", input.Severity)
	}
	if input.MessageSv == "" || input.MessageEn == "" {
		return nil, invalidf("messageSv and messageEn are required")
	}

	row, err := s.queries.CreateAlert(ctx, db.CreateAlertParams{
		Severity:  string(input.Severity),
		MessageSv: input.MessageSv,
		MessageEn: input.MessageEn,
	})
	if err != nil {
		return nil, fmt.Errorf("create alert: %w", err)
	}

	language := locale.FromContext(ctx)
	return &Alert{
		ID:        dbutil.UUIDStr(row.ID),
		Severity:  Severity(row.Severity),
		Message:   dbutil.ResolveName(row.MessageSv, &row.MessageEn, language),
		MessageSv: row.MessageSv,
		MessageEn: row.MessageEn,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

func (s *Service) Delete(ctx context.Context, id string) error {
	if err := auth.Require(ctx, apinames.AlertManage); err != nil {
		return err
	}
	alertID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid id: %v", err)
	}
	deleted, err := s.queries.SoftDeleteAlert(ctx, alertID)
	if err != nil {
		return fmt.Errorf("delete alert: %w", err)
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

// Close dismisses an alert for the acting member. Any signed-in member
// may dismiss any alert for themselves; it needs no policy.
func (s *Service) Close(ctx context.Context, id string) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	alertID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid id: %v", err)
	}
	memberID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return fmt.Errorf("parse member id: %w", err)
	}
	closed, err := s.queries.CloseAlertForMember(ctx, db.CloseAlertForMemberParams{
		AlertID:  alertID,
		MemberID: memberID,
	})
	if err != nil {
		return fmt.Errorf("close alert: %w", err)
	}
	if closed == 0 {
		// Either already closed (fine, closing is idempotent) or no such
		// alert.
		exists, err := s.queries.AlertExists(ctx, alertID)
		if err != nil {
			return fmt.Errorf("find alert: %w", err)
		}
		if !exists {
			return ErrNotFound
		}
	}
	return nil
}
