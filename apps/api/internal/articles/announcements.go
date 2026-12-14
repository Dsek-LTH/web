package articles

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
)

// An article's go-live announcement (in-app/push notification and Discord
// post) is sent once, when it goes live, tracked by articles.announced_at.
// A save that publishes right away starts announcing in the background,
// since the sends take seconds; a future-dated article is announced by
// AnnounceDue, which RunAnnouncementLoop calls every minute.

// announceTimeout bounds one announcement, so a hanging webhook can't keep
// a background send (and the shutdown waiting for it) going.
const announceTimeout = 2 * time.Minute

// announceRetryWindow is how long after going live a failed announcement
// keeps being retried. Past it the article is marked as handled, so a
// broken webhook can't make the sweep retry forever.
const announceRetryWindow = time.Hour

// previousState is what an article looked like before an update - zero
// for a newly created one.
type previousState struct {
	publishedAt *time.Time
}

// syncNotifications announces a saved article if the save makes it live:
//   - an article that was already live never announces again, whatever the
//     edit (including moving it to a future time);
//   - with notifications wanted, a publish now announces right away -
//     including publishing a scheduled article early;
//   - a future publish waits for AnnounceDue.
//
// Announcing never fails the save: the article exists by then, and an
// error would only make the author submit again. The save doesn't wait
// for the announcement either; a failed one is retried by AnnounceDue.
func (s *Service) syncNotifications(
	ctx context.Context,
	slug, articleID, authorMemberID, authorID string,
	input ArticleInput,
	previous previousState,
) error {
	id, err := dbutil.ParseUUID(articleID)
	if err != nil {
		return fmt.Errorf("parse article id: %w", err)
	}

	now := time.Now()
	wasAlreadyLive := previous.publishedAt != nil && !previous.publishedAt.After(now)
	// No publish time (on update) leaves it a draft.
	publishesNow := input.PublishedAt != nil && !input.PublishedAt.After(now)

	if wasAlreadyLive || (publishesNow && !input.ShouldSendNotification) {
		// Its moment to be announced has passed (or it doesn't want one);
		// make sure the sweep never picks it up later.
		if _, err := s.queries.ClaimArticleAnnouncement(ctx, id); err != nil {
			return fmt.Errorf("mark article announced: %w", err)
		}
		return nil
	}
	if !publishesNow {
		return nil
	}

	notification := integrations.ArticleNotification{
		ArticleID:      articleID,
		Slug:           slug,
		HeaderSv:       input.HeaderSv,
		BodySv:         input.BodySv,
		AuthorMemberID: authorMemberID,
		AuthorID:       authorID,
		TagIDs:         input.TagIDs,
		Nollning:       input.NollningSeasonID != nil,
	}
	if input.NotificationText != nil {
		notification.NotificationText = *input.NotificationText
	}
	s.announceInBackground(ctx, id, notification)
	return nil
}

// announceInBackground announces an article without making the request
// wait. The context keeps the request's values (its trace) but not its
// cancellation, which comes as soon as the response is sent.
func (s *Service) announceInBackground(
	ctx context.Context,
	id pgtype.UUID,
	notification integrations.ArticleNotification,
) {
	ctx = context.WithoutCancel(ctx)
	s.announcements.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, announceTimeout)
		defer cancel()
		s.announce(ctx, id, notification)
	})
}

// WaitForAnnouncements waits for the announcements saves have started, or
// until ctx is done. cmd/api calls it on shutdown, after the last request:
// an announcement cut off between claiming the article and releasing a
// failed claim would never be retried.
func (s *Service) WaitForAnnouncements(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.announcements.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("articles: wait for announcements: %w", ctx.Err())
	}
}

// announce sends an article's announcement if nobody has yet: it claims
// announced_at first, so the sweep and a save racing for the same article
// announce it once. The notification and the Discord post are sent at the
// same time and independently; if either fails the claim is released so
// the sweep retries (the in-app send skips members who already have it,
// and Discord has its own once-only claim). Reports false only on a
// failed send.
func (s *Service) announce(
	ctx context.Context,
	id pgtype.UUID,
	notification integrations.ArticleNotification,
) bool {
	claimed, err := s.queries.ClaimArticleAnnouncement(ctx, id)
	if err != nil {
		slog.Error("articles: claim announcement", "slug", notification.Slug, "err", err)
		return false
	}
	if claimed == 0 {
		return true
	}

	var notifyErr, postErr error
	var sends sync.WaitGroup
	sends.Go(func() { notifyErr = s.notifier.NotifyNewArticle(ctx, notification) })
	sends.Go(func() { postErr = s.webhooker.NotifyNewArticle(ctx, notification) })
	sends.Wait()
	if notifyErr != nil {
		slog.Error("articles: notify subscribers", "slug", notification.Slug, "err", notifyErr)
	}
	if postErr != nil {
		slog.Error("articles: post to Discord", "slug", notification.Slug, "err", postErr)
	}
	ok := notifyErr == nil && postErr == nil
	if !ok {
		if err := s.queries.ReleaseArticleAnnouncement(context.WithoutCancel(ctx), id); err != nil {
			slog.Error(
				"articles: release announcement claim",
				"slug",
				notification.Slug,
				"err",
				err,
			)
		}
	}
	return ok
}

// AnnounceDue announces every article that has gone live since it was
// saved without being announced - typically a future-dated one whose time
// has come. Articles that don't want a notification, or that have kept
// failing past announceRetryWindow, are marked as handled without one.
func (s *Service) AnnounceDue(ctx context.Context) error {
	rows, err := s.queries.ListDueArticleAnnouncements(ctx)
	if err != nil {
		return fmt.Errorf("list due announcements: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}

	ids := make([]pgtype.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	tagRows, err := s.queries.ListTagsForArticles(ctx, ids)
	if err != nil {
		return fmt.Errorf("list tags: %w", err)
	}
	tagIDs := map[string][]string{}
	for _, t := range tagRows {
		articleID := dbutil.UUIDStr(t.ArticleID)
		tagIDs[articleID] = append(tagIDs[articleID], dbutil.UUIDStr(t.ID))
	}

	cutoff := time.Now().Add(-announceRetryWindow)
	for _, row := range rows {
		articleID := dbutil.UUIDStr(row.ID)
		if !row.ShouldSendNotification.Bool || row.PublishedDatetime.Time.Before(cutoff) {
			if row.ShouldSendNotification.Bool {
				slog.Warn("articles: giving up on announcing",
					"slug", row.Slug, "live_since", row.PublishedDatetime.Time)
			}
			if _, err := s.queries.ClaimArticleAnnouncement(ctx, row.ID); err != nil {
				return fmt.Errorf("mark %s announced: %w", row.Slug, err)
			}
			continue
		}
		s.announce(ctx, row.ID, integrations.ArticleNotification{
			ArticleID:        articleID,
			Slug:             row.Slug,
			HeaderSv:         row.HeaderSv,
			BodySv:           row.BodySv,
			NotificationText: row.NotificationText.String,
			AuthorMemberID:   dbutil.UUIDStr(row.AuthorMemberID),
			AuthorID:         dbutil.UUIDStr(row.AuthorID),
			TagIDs:           tagIDs[articleID],
			Nollning:         row.NollningSeasonID.Valid,
		})
	}
	return nil
}

// RunAnnouncementLoop calls AnnounceDue now and then every interval until
// ctx is done - started from cmd/api, like the ticket offer sweep.
func (s *Service) RunAnnouncementLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.AnnounceDue(ctx); err != nil {
			slog.Error("articles: announcement sweep", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
