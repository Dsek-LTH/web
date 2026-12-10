package articles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/comments"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/images"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/mentions"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
	"github.com/dsek-lth/web/apps/api/internal/slug"
	"github.com/dsek-lth/web/apps/api/internal/validate"
)

// ErrNotFound is returned when an article or comment lookup by
// identifier finds nothing.
var ErrNotFound = errors.New("articles: not found")

// ErrTagNotFound is returned when no tag has the given id.
var ErrTagNotFound = errors.New("articles: tag not found")

// ErrInvalidInput is wrapped into errors caused by malformed caller input
// (e.g. a UUID that doesn't parse), so the API layer can map them to 422
// instead of 500.
var ErrInvalidInput = errors.New("articles: invalid input")

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

const defaultPageSize = 10

// MaxPageSize is the most articles one page of List holds.
const MaxPageSize = 500

type Service struct {
	dbtx      db.DBTX
	queries   *db.Queries
	sanitizer *sanitize.Policy
	notifier  integrations.Notifier
	webhooker integrations.Webhooker
	uploader  integrations.Uploader
	// announcements tracks the announcements saves started in the
	// background (see WaitForAnnouncements).
	announcements sync.WaitGroup
}

func NewService(
	dbtx db.DBTX,
	notifier integrations.Notifier,
	webhooker integrations.Webhooker,
	uploader integrations.Uploader,
) *Service {
	return &Service{
		dbtx:      dbtx,
		queries:   db.New(dbtx),
		sanitizer: sanitize.UGC(),
		notifier:  notifier,
		webhooker: webhooker,
		uploader:  uploader,
	}
}

func (s *Service) List(ctx context.Context, params ListParams) ([]ArticleSummary, int, error) {
	page := params.Page
	if page < 1 {
		page = 1
	}
	pageSize := params.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > MaxPageSize {
		return nil, 0, invalidf("pageSize is %d, at most %d is allowed", pageSize, MaxPageSize)
	}
	offset, ok := dbutil.PageOffset(page, pageSize)
	if !ok {
		return nil, 0, invalidf("page %d is too large", page)
	}

	tagIDs, err := dbutil.ParseUUIDs(params.TagIDs)
	if err != nil {
		return nil, 0, invalidf("invalid tag id: %v", err)
	}
	committeeID, err := dbutil.ParseUUIDPtr(params.CommitteeID)
	if err != nil {
		return nil, 0, invalidf("invalid committee id: %v", err)
	}
	search := dbutil.TextOrInvalid(dbutil.EscapeLikePtr(params.Search))
	authorStudentID := dbutil.TextOrInvalid(params.AuthorStudentID)
	nollningSeasonID, err := dbutil.ParseUUIDPtr(params.NollningSeasonID)
	if err != nil {
		return nil, 0, invalidf("invalid nollning season id: %v", err)
	}

	staben := nollning.StabenViewFor(ctx)
	// The caller, for their own staben bylines (always theirs to see) and
	// their own scheduled articles.
	var viewerMemberID pgtype.UUID
	identity, _ := auth.FromContext(ctx)
	if identity != nil && identity.MemberID != "" {
		viewerMemberID, err = dbutil.ParseUUID(identity.MemberID)
		if err != nil {
			return nil, 0, fmt.Errorf("parse caller member id: %w", err)
		}
	}
	allAuthors := false
	if params.OnlyUnpublished {
		if !viewerMemberID.Valid {
			return []ArticleSummary{}, 0, nil
		}
		// The same author-or-policy rule as editing (see detail), since
		// the list exists to find the articles to edit.
		allAuthors = identity.Has(apinames.NewsArticleUpdate)
	}

	rows, err := s.queries.ListArticles(ctx, db.ListArticlesParams{
		OnlyUnpublished:  params.OnlyUnpublished,
		AllAuthors:       allAuthors,
		ViewerMemberID:   viewerMemberID,
		Search:           search,
		TagIds:           tagIDs,
		CommitteeID:      committeeID,
		AuthorStudentID:  authorStudentID,
		HideStaben:       staben.Hides(),
		NollningSeasonID: nollningSeasonID,
		IncludeNollning:  params.IncludeNollning,
		Limit:            int32(pageSize),
		Offset:           offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list articles: %w", err)
	}

	total, err := s.queries.CountArticles(ctx, db.CountArticlesParams{
		OnlyUnpublished:  params.OnlyUnpublished,
		AllAuthors:       allAuthors,
		ViewerMemberID:   viewerMemberID,
		Search:           search,
		TagIds:           tagIDs,
		CommitteeID:      committeeID,
		AuthorStudentID:  authorStudentID,
		HideStaben:       staben.Hides(),
		NollningSeasonID: nollningSeasonID,
		IncludeNollning:  params.IncludeNollning,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count articles: %w", err)
	}

	language := locale.FromContext(ctx)
	ids := make([]pgtype.UUID, len(rows))
	summaries := make([]ArticleSummary, len(rows))
	for i, row := range rows {
		summaries[i] = toArticleSummary(row, language, staben)
		ids[i] = row.ID
	}

	tagsByArticle, err := s.tagsByArticle(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range summaries {
		summaries[i].Tags = orEmptyTags(tagsByArticle[summaries[i].ID])
	}

	pageCount := int((total + int64(pageSize) - 1) / int64(pageSize))
	return summaries, pageCount, nil
}

// Get returns a published, non-removed article by slug - the public detail
// view.
func (s *Service) Get(ctx context.Context, slug string) (*ArticleDetail, error) {
	row, err := s.queries.GetArticleBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get article: %w", err)
	}
	return s.detail(ctx, db.ListArticlesRow(row))
}

// GetHidden returns an article by slug like Get, but can also return one
// Get hides: a soft-deleted one (includeDeleted) or one that isn't
// published yet (includeUnpublished) - for an author loading their own
// draft or scheduled article (e.g. the edit page). A hidden article is only
// returned to someone who may edit it.
func (s *Service) GetHidden(
	ctx context.Context, slug string, includeDeleted, includeUnpublished bool,
) (*ArticleDetail, error) {
	row, err := s.queries.GetArticleRowBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get article: %w", err)
	}
	// The database's clock, not ours: removed_at is set with its now(), and
	// the public reads filter with it too.
	dbNow, err := s.queries.DatabaseNow(ctx)
	if err != nil {
		return nil, fmt.Errorf("get database time: %w", err)
	}
	now := dbNow.Time
	deleted := row.RemovedAt.Valid && !row.RemovedAt.Time.After(now)
	unpublished := !row.PublishedDatetime.Valid || row.PublishedDatetime.Time.After(now)
	if (deleted && !includeDeleted) || (unpublished && !includeUnpublished) {
		return nil, ErrNotFound
	}
	detail, err := s.detail(ctx, db.ListArticlesRow(row))
	if err != nil {
		return nil, err
	}
	if (deleted || unpublished) && !detail.CanEdit {
		return nil, ErrNotFound
	}
	return detail, nil
}

// validateInput checks an article's fields, including the lengths of the
// VARCHAR(255) columns, which would otherwise fail with a 500.
func validateInput(in ArticleInput) error {
	if err := validate.First(
		validate.Required("headerSv", in.HeaderSv),
		validate.Length("headerSv", in.HeaderSv, validate.MaxLen),
		validate.LengthPtr("headerEn", in.HeaderEn, validate.MaxLen),
		validate.LengthPtr("notificationText", in.NotificationText, validate.MaxLen),
		validate.YouTubeURL("youtubeUrl", in.YoutubeURL),
	); err != nil {
		return invalidf("%v", err)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, input ArticleInput) (*ArticleDetail, error) {
	if err := auth.Require(ctx, apinames.NewsArticleCreate); err != nil {
		return nil, err
	}
	identity, _ := auth.FromContext(ctx) // Require above guarantees this is present
	if err := validateInput(input); err != nil {
		return nil, err
	}

	authorID, err := s.resolveAuthor(ctx, identity, input.Author, pgtype.UUID{})
	if err != nil {
		return nil, err
	}

	committeeID, err := dbutil.ParseUUIDPtr(input.CommitteeID)
	if err != nil {
		return nil, invalidf("invalid committee id: %v", err)
	}

	tagIDs, err := dbutil.ParseUUIDs(input.TagIDs)
	if err != nil {
		return nil, invalidf("invalid tag id: %v", err)
	}

	imageURL := input.ImageURL
	if (imageURL == nil || *imageURL == "") && len(input.ImageURLs) > 0 {
		imageURL = &input.ImageURLs[0]
	}

	nollningSeasonID, err := dbutil.ParseUUIDPtr(input.NollningSeasonID)
	if err != nil {
		return nil, invalidf("invalid nollning season id: %v", err)
	}
	if input.NollningSeasonID != nil {
		if err := auth.Require(ctx, apinames.NollningContentAssociate); err != nil {
			return nil, err
		}
	}

	slug, err := s.uniqueSlug(ctx, input.HeaderSv)
	if err != nil {
		return nil, err
	}

	publishedAt := input.PublishedAt
	if publishedAt == nil {
		now := time.Now()
		publishedAt = &now
	}
	input.PublishedAt = publishedAt

	// Announcing below uses the body as stored.
	input.BodySv = s.sanitizer.Sanitize(input.BodySv)

	var created db.CreateArticleRow
	err = s.inTx(ctx, func(q *db.Queries) error {
		var err error
		created, err = q.CreateArticle(ctx, db.CreateArticleParams{
			HeaderSv:               input.HeaderSv,
			HeaderEn:               dbutil.ToText(input.HeaderEn),
			BodySv:                 input.BodySv,
			BodyEn:                 dbutil.ToText(s.sanitizer.SanitizePtr(input.BodyEn)),
			ImageUrl:               dbutil.ToText(imageURL),
			ImageUrls:              input.ImageURLs,
			YoutubeUrl:             dbutil.ToText(input.YoutubeURL),
			AuthorID:               authorID,
			PublishedDatetime:      dbutil.ToTimestamptz(publishedAt),
			ShouldSendNotification: pgtype.Bool{Bool: input.ShouldSendNotification, Valid: true},
			NotificationText:       dbutil.ToText(input.NotificationText),
			CommitteeID:            committeeID,
			Slug:                   slug,
			NollningSeasonID:       nollningSeasonID,
		})
		if err != nil {
			return fmt.Errorf("create article: %w", err)
		}
		return setTags(ctx, q, created.ID, tagIDs)
	})
	if err != nil {
		return nil, err
	}

	err = s.syncNotifications(
		ctx,
		created.Slug,
		dbutil.UUIDStr(created.ID),
		identity.MemberID,
		dbutil.UUIDStr(authorID),
		input,
		previousState{},
	)
	if err != nil {
		return nil, err
	}

	detail, err := s.getBySlugUnfiltered(ctx, created.Slug)
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// Update replaces every writable field of an article (PUT semantics, not a
// partial patch) and reuses the article's slug. The acting member may
// update any article they authored themselves; anyone else needs
// apinames.NewsArticleUpdate.
func (s *Service) Update(
	ctx context.Context,
	slug string,
	input ArticleInput,
) (*ArticleDetail, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return nil, auth.ErrUnauthenticated
	}

	current, err := s.queries.GetArticleRowBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get article: %w", err)
	}

	isAuthor := identity.MemberID != "" && dbutil.UUIDStr(current.MemberID) == identity.MemberID
	if !isAuthor {
		if err := auth.Require(ctx, apinames.NewsArticleUpdate); err != nil {
			return nil, err
		}
	}
	if err := validateInput(input); err != nil {
		return nil, err
	}

	// Only the author can change the byline. Anyone else editing keeps the
	// article's current author; otherwise the editor would take the article
	// over and the author would lose the right to edit it.
	// The author may keep the article's current custom byline even if they
	// may no longer pick it for a new article.
	authorID := current.AuthorID
	if isAuthor {
		authorID, err = s.resolveAuthor(ctx, identity, input.Author, current.CustomAuthorID)
		if err != nil {
			return nil, err
		}
	}

	committeeID, err := dbutil.ParseUUIDPtr(input.CommitteeID)
	if err != nil {
		return nil, invalidf("invalid committee id: %v", err)
	}

	tagIDs, err := dbutil.ParseUUIDs(input.TagIDs)
	if err != nil {
		return nil, invalidf("invalid tag id: %v", err)
	}

	imageURL := input.ImageURL
	if (imageURL == nil || *imageURL == "") && len(input.ImageURLs) > 0 {
		imageURL = &input.ImageURLs[0]
	}

	nollningSeasonID, err := dbutil.ParseUUIDPtr(input.NollningSeasonID)
	if err != nil {
		return nil, invalidf("invalid nollning season id: %v", err)
	}
	// Every save sends every field, so only a changed nollningSeasonId
	// needs the permission.
	if nollningSeasonID != current.NollningSeasonID {
		if err := auth.Require(ctx, apinames.NollningContentAssociate); err != nil {
			return nil, err
		}
	}

	// Announcing below uses the body as stored.
	input.BodySv = s.sanitizer.Sanitize(input.BodySv)

	var updated db.UpdateArticleRow
	err = s.inTx(ctx, func(q *db.Queries) error {
		var err error
		updated, err = q.UpdateArticle(ctx, db.UpdateArticleParams{
			Slug:                   slug,
			HeaderSv:               input.HeaderSv,
			HeaderEn:               dbutil.ToText(input.HeaderEn),
			BodySv:                 input.BodySv,
			BodyEn:                 dbutil.ToText(s.sanitizer.SanitizePtr(input.BodyEn)),
			ImageUrl:               dbutil.ToText(imageURL),
			ImageUrls:              input.ImageURLs,
			YoutubeUrl:             dbutil.ToText(input.YoutubeURL),
			AuthorID:               authorID,
			PublishedDatetime:      dbutil.ToTimestamptz(input.PublishedAt),
			ShouldSendNotification: pgtype.Bool{Bool: input.ShouldSendNotification, Valid: true},
			NotificationText:       dbutil.ToText(input.NotificationText),
			CommitteeID:            committeeID,
			NollningSeasonID:       nollningSeasonID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("update article: %w", err)
		}
		return setTags(ctx, q, updated.ID, tagIDs)
	})
	if err != nil {
		return nil, err
	}

	previous := previousState{publishedAt: dbutil.TimePtr(current.PublishedDatetime)}
	err = s.syncNotifications(
		ctx,
		updated.Slug,
		dbutil.UUIDStr(updated.ID),
		identity.MemberID,
		dbutil.UUIDStr(authorID),
		input,
		previous,
	)
	if err != nil {
		return nil, err
	}

	detail, err := s.getBySlugUnfiltered(ctx, updated.Slug)
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// Delete soft-deletes an article (sets removed_at); it does not remove the
// row.
func (s *Service) Delete(ctx context.Context, slug string) error {
	if err := auth.Require(ctx, apinames.NewsArticleDelete); err != nil {
		return err
	}
	// SoftDeleteArticle's UPDATE silently affects zero rows for an unknown
	// slug, so existence is checked separately to return a proper 404.
	if _, err := s.queries.GetArticleIDBySlug(ctx, slug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find article: %w", err)
	}
	if err := s.queries.SoftDeleteArticle(ctx, slug); err != nil {
		return fmt.Errorf("delete article: %w", err)
	}
	return nil
}

func (s *Service) Like(ctx context.Context, slug string) error {
	if err := auth.Require(ctx, apinames.NewsArticleLike); err != nil {
		return err
	}
	identity, _ := auth.FromContext(ctx)

	// Only articles readers can see take likes.
	if _, err := s.queries.GetLiveArticleIDBySlug(ctx, slug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find article: %w", err)
	}
	row, err := s.queries.GetArticleRowBySlug(ctx, slug)
	if err != nil {
		return fmt.Errorf("find article: %w", err)
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}

	if err := s.queries.AddArticleLike(ctx, db.AddArticleLikeParams{
		ArticleID: row.ID,
		MemberID:  memberUUID,
	}); err != nil {
		return fmt.Errorf("like article: %w", err)
	}

	if err := s.notifier.NotifyLike(ctx, integrations.LikeNotification{
		ArticleID:             dbutil.UUIDStr(row.ID),
		Slug:                  row.Slug,
		HeaderSv:              row.HeaderSv,
		LikedByMemberID:       identity.MemberID,
		ArticleAuthorMemberID: dbutil.UUIDStr(row.MemberID),
	}); err != nil {
		return fmt.Errorf("notify like: %w", err)
	}
	return nil
}

func (s *Service) Unlike(ctx context.Context, slug string) error {
	if err := auth.Require(ctx, apinames.NewsArticleLike); err != nil {
		return err
	}
	identity, _ := auth.FromContext(ctx)

	articleID, err := s.queries.GetArticleIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find article: %w", err)
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}

	if err := s.queries.RemoveArticleLike(ctx, db.RemoveArticleLikeParams{
		ArticleID: articleID,
		MemberID:  memberUUID,
	}); err != nil {
		return fmt.Errorf("unlike article: %w", err)
	}
	return nil
}

func (s *Service) AddComment(ctx context.Context, slug, content string) (*Comment, error) {
	if err := auth.Require(ctx, apinames.NewsArticleComment); err != nil {
		return nil, err
	}
	identity, _ := auth.FromContext(ctx)

	articleID, err := s.queries.GetLiveArticleIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("find article: %w", err)
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}

	// Checked after sanitizing too: escaping & and < can push a comment
	// past the column's length, and stripping tags can leave it empty.
	sanitized, err := comments.Normalize(s.sanitizer.Sanitize(content))
	if err != nil {
		return nil, invalidf("%v", err)
	}
	created, err := s.queries.CreateArticleComment(ctx, db.CreateArticleCommentParams{
		ArticleID: articleID,
		MemberID:  memberUUID,
		Content:   pgtype.Text{String: sanitized, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}

	return &Comment{
		ID:        dbutil.UUIDStr(created.ID),
		Content:   &sanitized,
		Published: created.Published.Time,
		Member:    Member{ID: identity.MemberID},
		CanDelete: true,
	}, nil
}

// RemoveComment lets a comment's own author, or anyone holding
// apinames.NewsArticleCommentDelete, delete it (see
// internal/comments.CanDelete).
func (s *Service) RemoveComment(ctx context.Context, slug, commentID string) error {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return auth.ErrUnauthenticated
	}
	articleID, err := s.queries.GetArticleIDBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find article: %w", err)
	}
	commentUUID, err := dbutil.ParseUUID(commentID)
	if err != nil {
		return invalidf("invalid comment id: %v", err)
	}
	authorID, err := s.queries.GetArticleCommentMemberID(ctx, db.GetArticleCommentMemberIDParams{
		CommentID: commentUUID,
		ArticleID: articleID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("find comment: %w", err)
	}
	if !comments.CanDelete(identity, apinames.NewsArticleCommentDelete, dbutil.UUIDStr(authorID)) {
		return auth.ErrForbidden
	}
	if err := s.queries.DeleteArticleComment(ctx, db.DeleteArticleCommentParams{
		CommentID: commentUUID,
		ArticleID: articleID,
	}); err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}

// ListTags lists every tag with how many articles and events use it.
func (s *Service) ListTags(ctx context.Context) ([]Tag, error) {
	rows, err := s.queries.ListTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	countRows, err := s.queries.ListTagUseCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("count tag uses: %w", err)
	}
	counts := make(map[pgtype.UUID]db.ListTagUseCountsRow, len(countRows))
	for _, count := range countRows {
		counts[count.ID] = count
	}
	language := locale.FromContext(ctx)
	tags := make([]Tag, len(rows))
	for i, row := range rows {
		nameEn := dbutil.TextPtr(row.NameEn)
		articleCount := int(counts[row.ID].ArticleCount)
		eventCount := int(counts[row.ID].EventCount)
		tags[i] = Tag{
			ID:           dbutil.UUIDStr(row.ID),
			Name:         dbutil.ResolveName(row.NameSv, nameEn, language),
			NameSv:       row.NameSv,
			NameEn:       nameEn,
			Color:        dbutil.TextPtr(row.Color),
			IsDefault:    row.IsDefault.Bool,
			ArticleCount: &articleCount,
			EventCount:   &eventCount,
		}
	}
	return tags, nil
}

// DeleteTag deletes a tag, taking it off every article and event and out
// of every member's subscriptions. Needs tags:delete.
func (s *Service) DeleteTag(ctx context.Context, id string) error {
	if err := auth.Require(ctx, apinames.TagsDelete); err != nil {
		return err
	}
	tagID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid tag id: %v", err)
	}
	deleted, err := s.queries.DeleteTag(ctx, tagID)
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}
	if deleted == 0 {
		return ErrTagNotFound
	}
	return nil
}

// CreateTag makes a tag. The tag admin page's create form only sends
// nameSv; nameEn and color can be set here or later with UpdateTag.
func (s *Service) CreateTag(ctx context.Context, input TagInput) (*Tag, error) {
	if err := auth.Require(ctx, apinames.TagsCreate); err != nil {
		return nil, err
	}
	input.NameSv = strings.TrimSpace(input.NameSv)
	if input.NameSv == "" {
		return nil, invalidf("tag name is required")
	}
	r, err := s.queries.CreateTag(ctx, input.NameSv)
	if err != nil {
		return nil, fmt.Errorf("create tag: %w", err)
	}
	if input.NameEn == nil && input.Color == nil {
		return toTag(r.ID, r.NameSv, r.NameEn, r.Color, r.IsDefault, locale.FromContext(ctx)), nil
	}
	u, err := s.queries.UpdateTag(ctx, db.UpdateTagParams{
		ID:     r.ID,
		NameSv: input.NameSv,
		NameEn: dbutil.ToText(input.NameEn),
		Color:  dbutil.ToText(input.Color),
	})
	if err != nil {
		return nil, fmt.Errorf("create tag: %w", err)
	}
	return toTag(u.ID, u.NameSv, u.NameEn, u.Color, u.IsDefault, locale.FromContext(ctx)), nil
}

// UpdateTag replaces a tag's names and color.
func (s *Service) UpdateTag(ctx context.Context, id string, input TagInput) (*Tag, error) {
	if err := auth.Require(ctx, apinames.TagsUpdate); err != nil {
		return nil, err
	}
	tagID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid tag id: %v", err)
	}
	input.NameSv = strings.TrimSpace(input.NameSv)
	if input.NameSv == "" {
		return nil, invalidf("tag name is required")
	}
	updated, err := s.queries.UpdateTag(ctx, db.UpdateTagParams{
		ID:     tagID,
		NameSv: input.NameSv,
		NameEn: dbutil.ToText(input.NameEn),
		Color:  dbutil.ToText(input.Color),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrTagNotFound
		}
		return nil, fmt.Errorf("update tag: %w", err)
	}
	return toTag(
		updated.ID,
		updated.NameSv,
		updated.NameEn,
		updated.Color,
		updated.IsDefault,
		locale.FromContext(ctx),
	), nil
}

func toTag(
	id pgtype.UUID,
	nameSv string,
	nameEnT, color pgtype.Text,
	isDefault pgtype.Bool,
	language string,
) *Tag {
	nameEn := dbutil.TextPtr(nameEnT)
	return &Tag{
		ID:        dbutil.UUIDStr(id),
		Name:      dbutil.ResolveName(nameSv, nameEn, language),
		NameSv:    nameSv,
		NameEn:    nameEn,
		Color:     dbutil.TextPtr(color),
		IsDefault: isDefault.Bool,
	}
}

// ListActiveMandatesForMember lists the mandates a member may post as:
// those that haven't ended, future (electus) ones included - used for the
// "post as" author picker. Staben mandates are left out for callers
// who may not see staben (nollning.StabenView), unless they're the member's.
func (s *Service) ListActiveMandatesForMember(
	ctx context.Context,
	studentID string,
) ([]Mandate, error) {
	rows, err := s.queries.ListActiveMandatesForMember(ctx, dbutil.ToText(&studentID))
	if err != nil {
		return nil, fmt.Errorf("list mandates: %w", err)
	}
	language := locale.FromContext(ctx)
	staben := nollning.StabenViewFor(ctx)
	mandates := make([]Mandate, 0, len(rows))
	for _, row := range rows {
		if staben.HidesMandate(row.PositionID, dbutil.UUIDStr(row.MemberID)) {
			continue
		}
		nameEn := dbutil.TextPtr(row.PositionNameEn)
		mandates = append(mandates, Mandate{
			ID:        dbutil.UUIDStr(row.ID),
			StartDate: dbutil.DatePtr(row.StartDate),
			EndDate:   dbutil.DatePtr(row.EndDate),
			Position: &Position{
				ID:     row.PositionID,
				Name:   dbutil.ResolveName(row.PositionNameSv, nameEn, language),
				NameSv: row.PositionNameSv,
				NameEn: nameEn,
			},
		})
	}
	return mandates, nil
}

// ListCustomAuthors lists the custom bylines (e.g. "Styrelsen") the caller
// may post as, for the "post as" author picker: those granted to one of
// their roles (custom_author_roles, see customAuthorRoles), or every one
// for someone who may post as any of them (see mayUseAnyCustomAuthor).
func (s *Service) ListCustomAuthors(ctx context.Context) ([]CustomAuthor, error) {
	var rows []db.ListCustomAuthorsRow
	identity, _ := auth.FromContext(ctx)
	if mayUseAnyCustomAuthor(identity) {
		var err error
		rows, err = s.queries.ListCustomAuthors(ctx)
		if err != nil {
			return nil, fmt.Errorf("list custom authors: %w", err)
		}
	} else {
		roles, err := s.customAuthorRoles(ctx, identity)
		if err != nil {
			return nil, err
		}
		forRoles, err := s.queries.ListCustomAuthorsForRoles(ctx, roles)
		if err != nil {
			return nil, fmt.Errorf("list custom authors: %w", err)
		}
		rows = make([]db.ListCustomAuthorsRow, len(forRoles))
		for i, r := range forRoles {
			rows[i] = db.ListCustomAuthorsRow(r)
		}
	}
	language := locale.FromContext(ctx)
	customAuthors := make([]CustomAuthor, len(rows))
	for i, r := range rows {
		nameEn := dbutil.TextPtr(r.NameEn)
		customAuthors[i] = CustomAuthor{
			ID:       dbutil.UUIDStr(r.ID),
			Name:     dbutil.ResolveName(r.NameSv, nameEn, language),
			NameSv:   r.NameSv,
			NameEn:   nameEn,
			ImageURL: dbutil.TextPtr(r.ImageUrl),
		}
	}
	return customAuthors, nil
}

// MaxImageSize is the largest file UploadImage accepts.
const MaxImageSize = 25_000_000

// UploadImage stores an image for an article or an event and returns its
// URL. Only JPEG, PNG, WebP and GIF are accepted; the picture is turned
// upright, scaled down to images.MaxWidth and re-encoded (see
// internal/images), so the stored file is a .jpg or .png whatever the
// upload's name. Anyone who may write either can upload: someone who may
// create events but not articles must still be able to give an event a
// header image.
func (s *Service) UploadImage(
	ctx context.Context,
	filename string,
	data io.Reader,
) (string, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return "", auth.ErrUnauthenticated
	}
	if !identity.Has(apinames.NewsArticleCreate) && !identity.Has(apinames.EventCreate) &&
		!identity.Has(apinames.EventUpdate) {
		return "", auth.ErrForbidden
	}
	img, err := images.Read(ctx, data, MaxImageSize, images.MaxWidth)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filename, path.Ext(filename)) + "." + img.Ext
	url, err := s.uploader.Upload(ctx, name, bytes.NewReader(img.Data))
	if err != nil {
		return "", fmt.Errorf("upload image: %w", err)
	}
	return url, nil
}

// customAuthorRoles is the roles custom_author_roles is matched against:
// the ids of the positions the member holds a mandate for that hasn't
// ended (electus included), each expanded to its dot-separated prefixes,
// plus "*" and "_". The identity's own roles (from its Authentik groups,
// refreshed only with the session) are added too, so neither source can
// take a custom author away. An anonymous identity gets its roles only.
func (s *Service) customAuthorRoles(
	ctx context.Context,
	identity *auth.Identity,
) ([]string, error) {
	if identity == nil {
		return []string{"*"}, nil
	}
	roles := slices.Clone(identity.Roles)
	if identity.MemberID == "" {
		return roles, nil
	}
	memberID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}
	positionIDs, err := s.queries.ListActivePositionIDsForMember(ctx, memberID)
	if err != nil {
		return nil, fmt.Errorf("list active positions: %w", err)
	}
	roles = append(roles, "*", "_")
	for _, id := range positionIDs {
		parts := strings.Split(id, ".")
		for i := range parts {
			roles = append(roles, strings.Join(parts[:i+1], "."))
		}
	}
	slices.Sort(roles)
	return slices.Compact(roles), nil
}

// mayUseAnyCustomAuthor reports whether the identity may post as every
// custom author, not only those granted to one of its roles: article
// managers and editors.
func mayUseAnyCustomAuthor(identity *auth.Identity) bool {
	return identity != nil &&
		(identity.Has(apinames.NewsArticleManage) || identity.Has(apinames.NewsArticleUpdate))
}

// resolveAuthor finds the existing (member, mandate, custom) author triple
// for the acting member or creates one - authors are reused across
// articles. The member is always the authenticated acting identity, never
// client input (see Create/Update). If input.MandateID is set, it's verified
// to actually belong to that member; if input.CustomID is set, the identity
// must be allowed to post as it (one of its customAuthorRoles is in
// custom_author_roles, or mayUseAnyCustomAuthor), unless it is keepCustomID
// - the custom author the article being edited already has.
func (s *Service) resolveAuthor(
	ctx context.Context,
	identity *auth.Identity,
	input AuthorInput,
	keepCustomID pgtype.UUID,
) (pgtype.UUID, error) {
	memberID := identity.MemberID
	memberUUID, err := dbutil.ParseUUID(memberID)
	if err != nil {
		return pgtype.UUID{}, invalidf("invalid member id: %v", err)
	}
	mandateID, err := dbutil.ParseUUIDPtr(input.MandateID)
	if err != nil {
		return pgtype.UUID{}, invalidf("invalid mandate id: %v", err)
	}
	customID, err := dbutil.ParseUUIDPtr(input.CustomID)
	if err != nil {
		return pgtype.UUID{}, invalidf("invalid custom author id: %v", err)
	}

	if mandateID.Valid {
		owner, err := s.queries.GetMandateMemberID(ctx, mandateID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return pgtype.UUID{}, invalidf("mandate not found")
			}
			return pgtype.UUID{}, fmt.Errorf("check mandate ownership: %w", err)
		}
		if dbutil.UUIDStr(owner) != memberID {
			return pgtype.UUID{}, auth.ErrForbidden
		}
	}

	if customID.Valid && customID != keepCustomID && !mayUseAnyCustomAuthor(identity) {
		roles, err := s.customAuthorRoles(ctx, identity)
		if err != nil {
			return pgtype.UUID{}, err
		}
		allowed, err := s.queries.CustomAuthorAllowedForRoles(
			ctx,
			db.CustomAuthorAllowedForRolesParams{CustomAuthorID: customID, Roles: roles},
		)
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("check custom author roles: %w", err)
		}
		if !allowed {
			return pgtype.UUID{}, auth.ErrForbidden
		}
	}

	existing, err := s.queries.FindAuthor(ctx, db.FindAuthorParams{
		MemberID:  memberUUID,
		MandateID: mandateID,
		CustomID:  customID,
	})
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, fmt.Errorf("find author: %w", err)
	}

	created, err := s.queries.CreateAuthor(ctx, db.CreateAuthorParams{
		MemberID:  memberUUID,
		MandateID: mandateID,
		CustomID:  customID,
	})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("create author: %w", err)
	}
	return created, nil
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

// setTags replaces an article's tags. An unknown tag id fails on the
// foreign key, which the API answers with 422.
func setTags(
	ctx context.Context,
	q *db.Queries,
	articleID pgtype.UUID,
	tagIDs []pgtype.UUID,
) error {
	if err := q.ClearArticleTags(ctx, articleID); err != nil {
		return fmt.Errorf("clear tags: %w", err)
	}
	if len(tagIDs) == 0 {
		return nil
	}
	if err := q.AddArticleTags(ctx, db.AddArticleTagsParams{
		ArticleID: articleID,
		TagIds:    tagIDs,
	}); err != nil {
		return fmt.Errorf("set tags: %w", err)
	}
	return nil
}

// uniqueSlug slugifies the header, then adds a count if that slug is
// already in use.
func (s *Service) uniqueSlug(ctx context.Context, headerSv string) (string, error) {
	base := slug.Slugify(headerSv)
	count, err := s.queries.CountArticleSlugsWithPrefix(
		ctx,
		pgtype.Text{String: dbutil.EscapeLike(base), Valid: true},
	)
	if err != nil {
		return "", fmt.Errorf("count slugs: %w", err)
	}
	return slug.SlugWithCount(base, int(count)), nil
}

func (s *Service) getBySlugUnfiltered(ctx context.Context, slug string) (*ArticleDetail, error) {
	row, err := s.queries.GetArticleRowBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get article: %w", err)
	}
	return s.detail(ctx, db.ListArticlesRow(row))
}

func (s *Service) detail(ctx context.Context, row db.ListArticlesRow) (*ArticleDetail, error) {
	summary := toArticleSummary(row, locale.FromContext(ctx), nollning.StabenViewFor(ctx))

	tagsByArticle, err := s.tagsByArticle(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return nil, err
	}
	summary.Tags = orEmptyTags(tagsByArticle[summary.ID])

	commentRows, err := s.queries.ListArticleComments(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	identity, _ := auth.FromContext(ctx)
	articleComments := make([]Comment, len(commentRows))
	for i, comment := range commentRows {
		articleComments[i] = Comment{
			CanDelete: comments.CanDelete(
				identity, apinames.NewsArticleCommentDelete, dbutil.UUIDStr(comment.MemberID),
			),
			ID:        dbutil.UUIDStr(comment.ID),
			Content:   dbutil.TextPtr(comment.Content),
			Published: comment.Published.Time,
			Member: Member{
				ID:          dbutil.UUIDStr(comment.MemberID),
				StudentID:   dbutil.TextPtr(comment.MemberStudentID),
				FirstName:   dbutil.TextPtr(comment.MemberFirstName),
				LastName:    dbutil.TextPtr(comment.MemberLastName),
				Nickname:    dbutil.TextPtr(comment.MemberNickname),
				PicturePath: dbutil.TextPtr(comment.MemberPicturePath),
			},
		}
	}

	contents := make([]string, len(articleComments))
	for i, c := range articleComments {
		contents[i] = dbutil.StringOr(c.Content, "")
	}
	taggedMembers, err := mentions.Resolve(ctx, s.queries, contents)
	if err != nil {
		return nil, err
	}

	likerRows, err := s.queries.ListArticleLikers(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list likers: %w", err)
	}
	likers := make([]Member, len(likerRows))
	for i, m := range likerRows {
		likers[i] = Member{
			ID:          dbutil.UUIDStr(m.ID),
			StudentID:   dbutil.TextPtr(m.StudentID),
			FirstName:   dbutil.TextPtr(m.FirstName),
			LastName:    dbutil.TextPtr(m.LastName),
			Nickname:    dbutil.TextPtr(m.Nickname),
			PicturePath: dbutil.TextPtr(m.PicturePath),
		}
	}

	canEdit, canDelete := false, false
	if identity != nil {
		// The same checks Update (author or policy) and Delete (policy
		// only) make.
		canEdit = (identity.MemberID != "" && dbutil.UUIDStr(row.MemberID) == identity.MemberID) ||
			identity.Has(apinames.NewsArticleUpdate)
		canDelete = identity.Has(apinames.NewsArticleDelete)
	}

	return &ArticleDetail{
		ArticleSummary: summary,
		Comments:       articleComments,
		TaggedMembers:  taggedMembers,
		Likers:         likers,
		CanEdit:        canEdit,
		CanDelete:      canDelete,
	}, nil
}

func (s *Service) tagsByArticle(ctx context.Context, ids []pgtype.UUID) (map[string][]Tag, error) {
	result := make(map[string][]Tag, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := s.queries.ListTagsForArticles(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list article tags: %w", err)
	}
	language := locale.FromContext(ctx)
	for _, r := range rows {
		articleID := dbutil.UUIDStr(r.ArticleID)
		nameEn := dbutil.TextPtr(r.NameEn)
		result[articleID] = append(result[articleID], Tag{
			ID:        dbutil.UUIDStr(r.ID),
			Name:      dbutil.ResolveName(r.NameSv, nameEn, language),
			NameSv:    r.NameSv,
			NameEn:    nameEn,
			Color:     dbutil.TextPtr(r.Color),
			IsDefault: r.IsDefault.Bool,
		})
	}
	return result, nil
}

// orEmptyTags normalizes a nil tags slice (an article with no tags never
// gets a map entry in tagsByArticle) to an empty one, so the JSON response
// has "tags": [] rather than "tags": null.
func orEmptyTags(tags []Tag) []Tag {
	if tags == nil {
		return []Tag{}
	}
	return tags
}
