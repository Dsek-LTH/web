package notifications

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// SendAnnouncement sends a notification without an article (from
// /news/notify) to every member who gets announcements, or only to those
// following one of input.TagIDs. It comes from no one, so the sender gets it
// too. Needs notification:send.
func (s *Service) SendAnnouncement(ctx context.Context, input AnnouncementInput) error {
	if err := auth.Require(ctx, apinames.NotificationSend); err != nil {
		return err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return invalidf("title is required")
	}
	if !validAnnouncementLink(input.Link) {
		return invalidf("link must be a site path or an http(s) URL")
	}
	return s.Send(ctx, SendParams{
		Title:   title,
		Message: input.Message,
		Type:    TypeAnnouncement,
		Link:    input.Link,
		TagIDs:  input.TagIDs,
	})
}

// AnnouncementAudience counts who an announcement to tagIDs (everyone, when
// empty) would reach. Needs notification:send.
func (s *Service) AnnouncementAudience(
	ctx context.Context,
	tagIDs []string,
) (*AnnouncementAudience, error) {
	if err := auth.Require(ctx, apinames.NotificationSend); err != nil {
		return nil, err
	}
	var ids []pgtype.UUID
	if len(tagIDs) > 0 {
		parsed, err := dbutil.ParseUUIDs(tagIDs)
		if err != nil {
			return nil, invalidf("invalid tag id: %v", err)
		}
		ids = parsed
	}
	row, err := s.queries.CountAnnouncementAudience(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("count announcement audience: %w", err)
	}
	return &AnnouncementAudience{RecipientCount: row.RecipientCount, PushCount: row.PushCount}, nil
}

// validAnnouncementLink accepts an empty link, a site path (not a
// protocol-relative "//host"), or an http(s) URL.
func validAnnouncementLink(link string) bool {
	switch {
	case link == "":
		return true
	case strings.HasPrefix(link, "/"):
		return !strings.HasPrefix(link, "//")
	default:
		return strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://")
	}
}
