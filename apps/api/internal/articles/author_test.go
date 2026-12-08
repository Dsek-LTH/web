package articles

import (
	"context"
	"testing"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/sanitize"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// An editor who isn't the author keeps the article's byline, so the
// author doesn't lose the right to edit it.
func TestEditingSomeoneElsesArticleKeepsTheAuthor(t *testing.T) {
	env := newHarness(t)
	env.service.sanitizer = sanitize.UGC()
	ctx := context.Background()

	var authorMemberID, editorID pgtype.UUID
	if err := env.tx.QueryRow(
		ctx,
		"SELECT member_id FROM authors WHERE id = $1",
		env.authorID,
	).Scan(&authorMemberID); err != nil {
		t.Fatal(err)
	}
	if err := env.tx.QueryRow(
		ctx,
		"SELECT id FROM members WHERE id <> $1 LIMIT 1",
		authorMemberID,
	).Scan(&editorID); err != nil {
		t.Skipf("no second member: %v", err)
	}

	id := env.article(time.Now().Add(-time.Hour), false)
	var slug string
	if err := env.tx.QueryRow(ctx, "SELECT slug FROM articles WHERE id = $1", id).
		Scan(&slug); err != nil {
		t.Fatal(err)
	}

	editorCtx := auth.ContextWithIdentity(ctx, &auth.Identity{
		MemberID: dbutil.UUIDStr(editorID),
		Policies: []string{apinames.NewsArticleUpdate},
	})
	published := time.Now().Add(-time.Hour)
	if _, err := env.service.Update(editorCtx, slug, ArticleInput{
		HeaderSv:    "Edited",
		BodySv:      "Body",
		PublishedAt: &published,
	}); err != nil {
		t.Fatal(err)
	}

	var authorID pgtype.UUID
	if err := env.tx.QueryRow(ctx,
		"SELECT author_id FROM articles WHERE id = $1", id).Scan(&authorID); err != nil {
		t.Fatal(err)
	}
	if authorID != env.authorID {
		t.Errorf(
			"author changed to %s, want %s",
			dbutil.UUIDStr(authorID),
			dbutil.UUIDStr(env.authorID),
		)
	}
}
