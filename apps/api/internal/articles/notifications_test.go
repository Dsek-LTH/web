package articles

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
)

// These tests run against the dev database (POSTGRES_URL, falling back to
// the repo's .env), inside a transaction that is rolled back, and are
// skipped when no database is reachable.

type fakeAnnouncer struct {
	calls int
	err   error
}

func (f *fakeAnnouncer) NotifyNewArticle(context.Context, integrations.ArticleNotification) error {
	f.calls++
	return f.err
}

// fakeNotifier only implements what announcing calls.
type fakeNotifier struct {
	integrations.Notifier
	fakeAnnouncer
}

func (f *fakeNotifier) NotifyNewArticle(
	ctx context.Context,
	n integrations.ArticleNotification,
) error {
	return f.fakeAnnouncer.NotifyNewArticle(ctx, n)
}

type harness struct {
	t         *testing.T
	tx        pgx.Tx
	service   *Service
	notifier  *fakeNotifier
	webhooker *fakeAnnouncer
	authorID  pgtype.UUID
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		t.Skip("POSTGRES_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })

	h := &harness{t: t, tx: tx, notifier: &fakeNotifier{}, webhooker: &fakeAnnouncer{}}
	h.service = &Service{queries: db.New(tx), notifier: h.notifier, webhooker: h.webhooker}
	if err := tx.QueryRow(ctx, "SELECT id FROM authors LIMIT 1").Scan(&h.authorID); err != nil {
		t.Skipf("no author to attach test articles to: %v", err)
	}
	return h
}

// article inserts an article with announced_at NULL, as a save leaves it.
func (h *harness) article(publishedAt time.Time, wantsNotification bool) pgtype.UUID {
	h.t.Helper()
	var id pgtype.UUID
	err := h.tx.QueryRow(context.Background(), `
		INSERT INTO articles (header_sv, body_sv, author_id, published_datetime,
		                      should_send_notification, slug)
		VALUES ('Test', 'Body', $1, $2, $3, 'announce-test-' || gen_random_uuid())
		RETURNING id`, h.authorID, publishedAt, wantsNotification).Scan(&id)
	if err != nil {
		h.t.Fatal(err)
	}
	return id
}

func (h *harness) announced(id pgtype.UUID) bool {
	h.t.Helper()
	var at pgtype.Timestamptz
	err := h.tx.QueryRow(context.Background(),
		"SELECT announced_at FROM articles WHERE id = $1", id).Scan(&at)
	if err != nil {
		h.t.Fatal(err)
	}
	return at.Valid
}

// sync saves as Create/Update do, and waits for the announcement the save
// starts in the background.
func (h *harness) sync(id pgtype.UUID, in ArticleInput, previous previousState) {
	h.t.Helper()
	ctx := context.Background()
	err := h.service.syncNotifications(ctx, "test", dbutil.UUIDStr(id), "", "", in, previous)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.service.WaitForAnnouncements(ctx); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) sweep() {
	h.t.Helper()
	if err := h.service.AnnounceDue(context.Background()); err != nil {
		h.t.Fatal(err)
	}
}

func ptr(t time.Time) *time.Time { return &t }

func TestPublishingNowAnnouncesOnce(t *testing.T) {
	env := newHarness(t)
	now := time.Now()
	id := env.article(now.Add(-time.Second), true)
	env.sync(id, ArticleInput{ShouldSendNotification: true, PublishedAt: ptr(now)}, previousState{})
	if !env.announced(id) {
		t.Error("the article should be marked announced")
	}
	env.sweep()
	if env.notifier.calls != 1 || env.webhooker.calls != 1 {
		t.Errorf("notifier=%d webhooker=%d, want 1 each", env.notifier.calls, env.webhooker.calls)
	}
}

func TestFutureArticleIsAnnouncedByTheSweep(t *testing.T) {
	env := newHarness(t)
	future := time.Now().Add(time.Hour)
	id := env.article(future, true)
	env.sync(id, ArticleInput{ShouldSendNotification: true, PublishedAt: &future}, previousState{})
	env.sweep()
	if env.notifier.calls != 0 || env.announced(id) {
		t.Fatal("a future article must not be announced before it goes live")
	}

	// Its time comes.
	if _, err := env.tx.Exec(context.Background(),
		"UPDATE articles SET published_datetime = now() - interval '1 minute' WHERE id = $1", id,
	); err != nil {
		t.Fatal(err)
	}
	env.sweep()
	env.sweep()
	if env.notifier.calls != 1 || env.webhooker.calls != 1 || !env.announced(id) {
		t.Errorf("notifier=%d webhooker=%d announced=%v, want one announcement",
			env.notifier.calls, env.webhooker.calls, env.announced(id))
	}
}

func TestEditingALiveArticleNeverAnnounces(t *testing.T) {
	env := newHarness(t)
	past := time.Now().Add(-10 * time.Minute)
	id := env.article(past, false)
	previous := previousState{publishedAt: &past}
	for _, publishAt := range []time.Time{past, time.Now().Add(time.Hour)} {
		env.sync(
			id,
			ArticleInput{ShouldSendNotification: true, PublishedAt: ptr(publishAt)},
			previous,
		)
	}
	env.sweep()
	if env.notifier.calls+env.webhooker.calls != 0 || !env.announced(id) {
		t.Errorf("notifier=%d webhooker=%d announced=%v, want marked and silent",
			env.notifier.calls, env.webhooker.calls, env.announced(id))
	}
}

func TestFailedAnnouncementIsRetriedThenGivenUp(t *testing.T) {
	env := newHarness(t)
	env.notifier.err = errors.New("push down")
	now := time.Now()
	id := env.article(now.Add(-time.Second), true)
	env.sync(id, ArticleInput{ShouldSendNotification: true, PublishedAt: ptr(now)}, previousState{})
	if env.notifier.calls != 1 {
		t.Errorf("notifier=%d, want 1", env.notifier.calls)
	}
	if env.webhooker.calls != 1 {
		t.Error("the Discord post should still be attempted")
	}
	if env.announced(id) {
		t.Fatal("a failed announcement should be released for a retry")
	}

	env.sweep()
	if env.notifier.calls != 2 {
		t.Errorf("notifier=%d, want the sweep to retry", env.notifier.calls)
	}

	// Still failing past the retry window: marked without another attempt.
	if _, err := env.tx.Exec(context.Background(),
		"UPDATE articles SET published_datetime = now() - interval '2 hours' WHERE id = $1", id,
	); err != nil {
		t.Fatal(err)
	}
	env.sweep()
	if env.notifier.calls != 2 || !env.announced(id) {
		t.Errorf("notifier=%d announced=%v, want given up", env.notifier.calls, env.announced(id))
	}
}

func TestUnpublishingNeverAnnounces(t *testing.T) {
	env := newHarness(t)
	id := env.article(time.Now().Add(time.Hour), true)
	// An update without publishedAt makes it a draft.
	env.sync(id, ArticleInput{ShouldSendNotification: true}, previousState{})
	env.sync(id, ArticleInput{}, previousState{})
	if env.notifier.calls+env.webhooker.calls != 0 {
		t.Errorf("notifier=%d webhooker=%d, want no announcement for a draft",
			env.notifier.calls, env.webhooker.calls)
	}
	if env.announced(id) {
		t.Error("a draft must stay announceable for when it is published")
	}
}
