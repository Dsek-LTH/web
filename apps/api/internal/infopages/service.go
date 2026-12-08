package infopages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/images"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
	"github.com/dsek-lth/web/apps/api/internal/slug"
	"github.com/dsek-lth/web/apps/api/internal/storage"
)

var (
	ErrNotFound     = errors.New("infopages: not found")
	ErrInvalidInput = errors.New("infopages: invalid input")
	// ErrVersionConflict means the page was saved by someone else after
	// the editor loaded it.
	ErrVersionConflict = errors.New(
		"infopages: the page was saved by someone else since it was loaded",
	)
	// ErrSlugTaken means a slug or alias is already used by another page.
	ErrSlugTaken = errors.New("infopages: slug or alias already used by another page")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

// MaxImageSize is the largest image UploadImage accepts.
const MaxImageSize = 15 * 1024 * 1024

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	imagePattern = regexp.MustCompile(`^(https?://|/)`)
	// reservedSlugs have routes of their own under /info.
	reservedSlugs = []string{"new", "edit", "upload"}
)

type Service struct {
	pool        *pgxpool.Pool
	queries     *db.Queries
	sanitizer   *sanitize.Policy
	store       storage.Backend
	filesBucket string
}

func NewService(pool *pgxpool.Pool, store storage.Backend, filesBucket string) *Service {
	return &Service{
		pool:        pool,
		queries:     db.New(pool),
		sanitizer:   sanitize.UGC(),
		store:       store,
		filesBucket: filesBucket,
	}
}

// UpdatePolicy is the per-page grant that lets someone edit just this page
// (its creator gets it). Named after the page's own slug, not an alias.
func UpdatePolicy(pageSlug string) string {
	return "info:page:" + pageSlug + ":update"
}

func canEdit(ctx context.Context, pageSlug string) bool {
	identity, ok := auth.FromContext(ctx)
	return ok && (identity.Has(apinames.InfoPageUpdate) || identity.Has(UpdatePolicy(pageSlug)))
}

func requireEdit(ctx context.Context, pageSlug string) error {
	if canEdit(ctx, pageSlug) {
		return nil
	}
	if identity, ok := auth.FromContext(ctx); !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	return auth.ErrForbidden
}

func validSlug(s string) bool {
	return len(s) <= 100 && slugPattern.MatchString(s) && !slices.Contains(reservedSlugs, s)
}

func (s *Service) find(ctx context.Context, q *db.Queries, pageSlug string) (db.InfoPage, error) {
	row, err := q.GetInfoPage(ctx, pageSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, fmt.Errorf("get info page: %w", err)
	}
	return row, nil
}

// Get returns the page with this slug or alias. Public.
func (s *Service) Get(ctx context.Context, pageSlug string) (*InfoSectionPage, error) {
	row, err := s.find(ctx, s.queries, pageSlug)
	if err != nil {
		return nil, err
	}
	return s.load(ctx, row)
}

func (s *Service) load(ctx context.Context, row db.InfoPage) (*InfoSectionPage, error) {
	sections, err := s.queries.ListInfoSections(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list info sections: %w", err)
	}
	language := locale.FromContext(ctx)
	page := &InfoSectionPage{
		ID:        dbutil.UUIDStr(row.ID),
		Slug:      row.Slug,
		Aliases:   row.Aliases,
		TitleSv:   row.TitleSv,
		TitleEn:   dbutil.TextPtr(row.TitleEn),
		Title:     dbutil.ResolveName(row.TitleSv, dbutil.TextPtr(row.TitleEn), language),
		Version:   row.Version,
		UpdatedAt: row.UpdatedAt.Time,
		Sections:  make([]InfoSection, len(sections)),
		CanEdit:   canEdit(ctx, row.Slug),
	}
	if page.Aliases == nil {
		page.Aliases = []string{}
	}
	if identity, ok := auth.FromContext(ctx); ok {
		page.CanDelete = identity.Has(apinames.InfoPageDelete)
	}
	for i, sec := range sections {
		page.Sections[i] = InfoSection{
			ID:         dbutil.UUIDStr(sec.ID),
			Style:      SectionStyle(sec.Style),
			HeadingSv:  dbutil.TextPtr(sec.HeadingSv),
			HeadingEn:  dbutil.TextPtr(sec.HeadingEn),
			Heading:    dbutil.ResolveNullableName(sec.HeadingSv, sec.HeadingEn, language),
			BodySv:     dbutil.TextPtr(sec.BodySv),
			BodyEn:     dbutil.TextPtr(sec.BodyEn),
			Body:       dbutil.ResolveNullableName(sec.BodySv, sec.BodyEn, language),
			Image:      dbutil.TextPtr(sec.Image),
			ImageAltSv: dbutil.TextPtr(sec.ImageAltSv),
			ImageAltEn: dbutil.TextPtr(sec.ImageAltEn),
			ImageAlt:   dbutil.ResolveNullableName(sec.ImageAltSv, sec.ImageAltEn, language),
		}
	}
	return page, nil
}

// optionalText stores blank text as none.
func optionalText(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (s *Service) sanitized(text pgtype.Text) pgtype.Text {
	if text.Valid {
		text.String = s.sanitizer.Sanitize(text.String)
	}
	return text
}

func actingMemberID(ctx context.Context) pgtype.UUID {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return pgtype.UUID{}
	}
	id, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return pgtype.UUID{}
	}
	return id
}

func validateSections(sections []InfoSectionInput) error {
	seen := make(map[string]bool, len(sections))
	for i, sec := range sections {
		if _, err := uuid.Parse(sec.ID); err != nil {
			return invalidf("section %d: invalid id", i)
		}
		if seen[sec.ID] {
			return invalidf("duplicate section id %s", sec.ID)
		}
		seen[sec.ID] = true
		if !slices.Contains(sectionStyles, string(sec.Style)) {
			return invalidf("section %d: unknown style %q", i, sec.Style)
		}
		if sec.Style == "hero" && i != 0 {
			return invalidf("a hero must be the first section")
		}
		if sec.Style == "footer" && i != len(sections)-1 {
			return invalidf("a footer must be the last section")
		}
		if sec.Image != nil && *sec.Image != "" && !imagePattern.MatchString(*sec.Image) {
			return invalidf("section %d: an image must be an http(s) URL or a site path", i)
		}
	}
	return nil
}

// Replace saves the whole page in one transaction: its title and aliases,
// then every section (sections left out are deleted). It fails with
// ErrVersionConflict if the page was saved after input.Version was loaded.
// Needs info:page:update, or this page's own grant.
func (s *Service) Replace(
	ctx context.Context,
	pageSlug string,
	input InfoSectionPageInput,
) (*InfoSectionPage, error) {
	row, err := s.find(ctx, s.queries, pageSlug)
	if err != nil {
		return nil, err
	}
	// Checked against the page's own slug even when reached through an
	// alias, since the grants are named after it.
	if err := requireEdit(ctx, row.Slug); err != nil {
		return nil, err
	}

	titleSv := strings.TrimSpace(input.TitleSv)
	if titleSv == "" {
		return nil, invalidf("titleSv is required")
	}
	// A page's own slug needn't be an alias.
	aliases := make([]string, 0, len(input.Aliases))
	for _, alias := range input.Aliases {
		if alias == row.Slug || slices.Contains(aliases, alias) {
			continue
		}
		if !validSlug(alias) {
			return nil, invalidf("invalid alias %q", alias)
		}
		aliases = append(aliases, alias)
	}
	if err := validateSections(input.Sections); err != nil {
		return nil, err
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if len(aliases) > 0 {
			taken, err := q.InfoSlugsTaken(ctx, db.InfoSlugsTakenParams{
				ExceptID: row.ID,
				Slugs:    aliases,
			})
			if err != nil {
				return fmt.Errorf("check aliases: %w", err)
			}
			if taken {
				return ErrSlugTaken
			}
		}
		rowsAffected, err := q.UpdateInfoPageIfVersion(ctx, db.UpdateInfoPageIfVersionParams{
			ID:        row.ID,
			Version:   input.Version,
			TitleSv:   titleSv,
			TitleEn:   optionalText(input.TitleEn),
			Aliases:   aliases,
			UpdatedBy: actingMemberID(ctx),
		})
		if err != nil {
			return fmt.Errorf("update info page: %w", err)
		}
		if rowsAffected == 0 {
			return ErrVersionConflict
		}

		keep := make([]pgtype.UUID, len(input.Sections))
		for i, sec := range input.Sections {
			keep[i], _ = dbutil.ParseUUID(sec.ID) // validated above
		}
		if err := q.DeleteInfoSectionsExcept(ctx, db.DeleteInfoSectionsExceptParams{
			PageID:  row.ID,
			KeepIds: keep,
		}); err != nil {
			return fmt.Errorf("delete removed sections: %w", err)
		}
		for i, sec := range input.Sections {
			upserted, err := q.UpsertInfoSection(ctx, db.UpsertInfoSectionParams{
				ID:         keep[i],
				PageID:     row.ID,
				Position:   int32(i), //nolint:gosec // at most 100 sections
				Style:      db.InfoSectionStyle(sec.Style),
				HeadingSv:  optionalText(sec.HeadingSv),
				HeadingEn:  optionalText(sec.HeadingEn),
				BodySv:     s.sanitized(optionalText(sec.BodySv)),
				BodyEn:     s.sanitized(optionalText(sec.BodyEn)),
				Image:      optionalText(sec.Image),
				ImageAltSv: optionalText(sec.ImageAltSv),
				ImageAltEn: optionalText(sec.ImageAltEn),
			})
			if err != nil {
				return fmt.Errorf("save section %d: %w", i, err)
			}
			if upserted == 0 {
				return invalidf("section %s belongs to another page", sec.ID)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	saved, err := s.find(ctx, s.queries, row.Slug)
	if err != nil {
		return nil, err
	}
	return s.load(ctx, saved)
}

// Create makes a page, slugged from input.Name, with an empty hero, and grants
// its creator the page's own update policy. Needs info:page:create.
func (s *Service) Create(
	ctx context.Context,
	input InfoSectionPageCreateInput,
) (*InfoSectionPage, error) {
	if err := auth.Require(ctx, apinames.InfoPageCreate); err != nil {
		return nil, err
	}
	pageSlug := slug.Slugify(input.Name)
	if !validSlug(pageSlug) {
		return nil, invalidf("%q doesn't make a usable page address", input.Name)
	}
	titleSv := strings.TrimSpace(input.TitleSv)
	if titleSv == "" {
		return nil, invalidf("titleSv is required")
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		taken, err := q.InfoSlugsTaken(ctx, db.InfoSlugsTakenParams{Slugs: []string{pageSlug}})
		if err != nil {
			return fmt.Errorf("check slug: %w", err)
		}
		if taken {
			return ErrSlugTaken
		}
		id, err := q.CreateInfoPage(ctx, db.CreateInfoPageParams{
			Slug:      pageSlug,
			TitleSv:   titleSv,
			TitleEn:   optionalText(input.TitleEn),
			UpdatedBy: actingMemberID(ctx),
		})
		if err != nil {
			return fmt.Errorf("create info page: %w", err)
		}
		if _, err := q.UpsertInfoSection(ctx, db.UpsertInfoSectionParams{
			ID:     pgtype.UUID{Bytes: uuid.New(), Valid: true},
			PageID: id,
			Style:  db.InfoSectionStyleHero,
		}); err != nil {
			return fmt.Errorf("create hero: %w", err)
		}
		// A side effect of creating the page, not access-policy management,
		// so it skips accesspolicies.Service (see internal/markdown.Create).
		identity, _ := auth.FromContext(ctx)
		if identity.StudentID != "" {
			if _, err := q.CreateAccessPolicy(ctx, db.CreateAccessPolicyParams{
				ApiName:   UpdatePolicy(pageSlug),
				StudentID: dbutil.ToText(&identity.StudentID),
			}); err != nil {
				return fmt.Errorf("grant page update policy: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	row, err := s.find(ctx, s.queries, pageSlug)
	if err != nil {
		return nil, err
	}
	page, err := s.load(ctx, row)
	if err != nil {
		return nil, err
	}
	// The grant above isn't in this request's identity yet.
	page.CanEdit = true
	return page, nil
}

// Delete removes a page, its sections and the grants of its update
// policy, so a page later made with the same slug starts without them.
// Needs info:page:delete.
func (s *Service) Delete(ctx context.Context, pageSlug string) error {
	if err := auth.Require(ctx, apinames.InfoPageDelete); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		row, err := s.find(ctx, q, pageSlug)
		if err != nil {
			return err
		}
		if err := q.DeleteInfoPage(ctx, row.ID); err != nil {
			return fmt.Errorf("delete info page: %w", err)
		}
		if err := q.DeleteAccessPoliciesByAPIName(ctx, UpdatePolicy(row.Slug)); err != nil {
			return fmt.Errorf("delete page update grants: %w", err)
		}
		return nil
	})
}

// UploadImage stores an image for a page's sections under public/info in
// the files bucket and returns its URL. It's turned upright, scaled down
// to images.MaxWidth and re-encoded, like other uploaded images. Needs the
// same as saving the page.
func (s *Service) UploadImage(
	ctx context.Context,
	pageSlug string,
	data io.Reader,
) (string, error) {
	row, err := s.find(ctx, s.queries, pageSlug)
	if err != nil {
		return "", err
	}
	if err := requireEdit(ctx, row.Slug); err != nil {
		return "", err
	}
	img, err := images.Read(ctx, data, MaxImageSize, images.MaxWidth)
	if err != nil {
		return "", err
	}
	key := "public/info/" + uuid.NewString() + "." + img.Ext
	url, err := s.store.Put(
		ctx,
		s.filesBucket,
		key,
		bytes.NewReader(img.Data),
		int64(len(img.Data)),
	)
	if err != nil {
		return "", fmt.Errorf("upload info page image: %w", err)
	}
	return url, nil
}
