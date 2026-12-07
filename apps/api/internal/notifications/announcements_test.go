package notifications

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// An announcement to some tags reaches only members following one of them
// (main #1554), and one to everyone reaches every member who gets
// announcements. Runs against the dev database inside a rolled-back
// transaction; skipped without one.
func TestAnnouncementTagAudience(t *testing.T) {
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

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Only the test's members get announcements, so the counts are theirs.
	exec(`DELETE FROM subscription_settings WHERE type = 'ANNOUNCEMENT'`)
	var follower, other, tag pgtype.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO members (student_id) VALUES ('t1554a') RETURNING id`).
		Scan(&follower); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO members (student_id) VALUES ('t1554b') RETURNING id`).
		Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO tags (name_sv) VALUES ('t1554') RETURNING id`).
		Scan(&tag); err != nil {
		t.Fatal(err)
	}
	for _, m := range []pgtype.UUID{follower, other} {
		exec(`INSERT INTO subscription_settings (member_id, type, push_notification)
			VALUES ($1, 'ANNOUNCEMENT', true)`, m)
	}
	exec(`INSERT INTO _member_tag_subscriptions ("A", "B") VALUES ($1, $2)`, follower, tag)
	exec(
		`INSERT INTO expo_tokens (member_id, expo_token) VALUES ($1, 'ExponentPushToken[t1554]')`,
		follower,
	)

	q := db.New(tx)
	all, err := q.CountAnnouncementAudience(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if all.RecipientCount != 2 || all.PushCount != 1 {
		t.Errorf("audience of everyone = %+v, want 2 recipients, 1 by push", all)
	}
	tagged, err := q.CountAnnouncementAudience(ctx, []pgtype.UUID{tag})
	if err != nil {
		t.Fatal(err)
	}
	if tagged.RecipientCount != 1 || tagged.PushCount != 1 {
		t.Errorf("audience of the tag = %+v, want 1 recipient, 1 by push", tagged)
	}

	svc := &Service{queries: q, pushMock: true}
	if err := svc.Send(ctx, SendParams{
		Title: "t1554", Type: TypeAnnouncement, Link: "/news",
		TagIDs: []string{dbutil.UUIDStr(tag)},
	}); err != nil {
		t.Fatal(err)
	}
	var got []pgtype.UUID
	rows, err := tx.Query(ctx, `SELECT member_id FROM notifications WHERE title = 't1554'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id pgtype.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		got = append(got, id)
	}
	if len(got) != 1 || got[0] != follower {
		t.Errorf("tagged announcement went to %v, want only the follower %v", got, follower)
	}
}
