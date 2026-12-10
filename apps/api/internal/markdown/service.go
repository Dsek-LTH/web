// Package markdown is the named markdown pages at /info-pages/{slug}.
// markdown:create and markdown:update cover every page; whoever creates a
// page also gets that page's own update policy (pageUpdatePolicy).
// internal/committees reads its about and links texts from the same
// table directly.
package markdown

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
)

var (
	ErrNotFound     = errors.New("markdown: not found")
	ErrInvalidInput = errors.New("markdown: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

// pageUpdatePolicy is a page's own update policy,
// "markdowns:{slug}:update" (plural, unlike apinames.MarkdownUpdate).
func pageUpdatePolicy(name string) string {
	return fmt.Sprintf("markdowns:%s:update", name)
}

type Service struct {
	queries   *db.Queries
	sanitizer *sanitize.Policy
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx), sanitizer: sanitize.UGC()}
}

// Get returns a page, for anyone.
func (s *Service) Get(ctx context.Context, name string) (*InfoPage, error) {
	row, err := s.queries.GetMarkdown(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get markdown: %w", err)
	}
	page := toPage(row, locale.FromContext(ctx))
	page.CanEdit = CanEditPage(ctx, name)
	return page, nil
}

// CanEditPage runs Update's check without erroring, for Page.CanEdit
// (and the café opening hours', which are pages too).
func CanEditPage(ctx context.Context, name string) bool {
	identity, ok := auth.FromContext(ctx)
	if !ok {
		return false
	}
	return identity.Has(apinames.MarkdownUpdate) || identity.Has(pageUpdatePolicy(name))
}

// Create makes a page; it requires MarkdownCreate and fails if the page
// exists. The creator is granted the page's own update policy
// (pageUpdatePolicy) directly, not through accesspolicies.Service.Create,
// which would need a policy for managing grants the creator doesn't
// have.
func (s *Service) Create(ctx context.Context, name string, input InfoPageInput) (*InfoPage, error) {
	if err := auth.Require(ctx, apinames.MarkdownCreate); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, invalidf("name is required")
	}
	if input.MarkdownSv == "" {
		return nil, invalidf("markdownSv is required")
	}
	if _, err := s.queries.GetMarkdown(ctx, name); err == nil {
		return nil, invalidf("a page named %q already exists", name)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check existing markdown: %w", err)
	}

	row, err := s.queries.UpsertMarkdown(ctx, db.UpsertMarkdownParams{
		Name:       name,
		MarkdownSv: s.sanitizer.Sanitize(input.MarkdownSv),
		MarkdownEn: dbutil.ToText(s.sanitizer.SanitizePtr(input.MarkdownEn)),
	})
	if err != nil {
		return nil, fmt.Errorf("create markdown: %w", err)
	}

	identity, _ := auth.FromContext(ctx) // Require above guarantees this is present
	if identity.StudentID != "" {
		if _, err := s.queries.CreateAccessPolicy(ctx, db.CreateAccessPolicyParams{
			ApiName:   pageUpdatePolicy(name),
			StudentID: dbutil.ToText(&identity.StudentID),
		}); err != nil {
			return nil, fmt.Errorf("grant page-scoped update policy: %w", err)
		}
	}

	page := toPage(row, locale.FromContext(ctx))
	page.CanEdit = true // just passed the exact check that gates it
	return page, nil
}

// Update requires MarkdownUpdate or the page's own update policy.
func (s *Service) Update(ctx context.Context, name string, input InfoPageInput) (*InfoPage, error) {
	if err := auth.Require(ctx, apinames.MarkdownUpdate); err != nil {
		identity, ok := auth.FromContext(ctx)
		if !ok || !identity.Has(pageUpdatePolicy(name)) {
			return nil, err
		}
	}
	if input.MarkdownSv == "" {
		return nil, invalidf("markdownSv is required")
	}
	if _, err := s.queries.GetMarkdown(ctx, name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get markdown: %w", err)
	}

	row, err := s.queries.UpsertMarkdown(ctx, db.UpsertMarkdownParams{
		Name:       name,
		MarkdownSv: s.sanitizer.Sanitize(input.MarkdownSv),
		MarkdownEn: dbutil.ToText(s.sanitizer.SanitizePtr(input.MarkdownEn)),
	})
	if err != nil {
		return nil, fmt.Errorf("update markdown: %w", err)
	}
	page := toPage(row, locale.FromContext(ctx))
	page.CanEdit = true // just passed the exact check that gates it
	return page, nil
}

func toPage(row db.Markdown, language string) *InfoPage {
	return &InfoPage{
		Name:       row.Name,
		Markdown:   dbutil.ResolveName(row.MarkdownSv, dbutil.TextPtr(row.MarkdownEn), language),
		MarkdownSv: row.MarkdownSv,
		MarkdownEn: dbutil.TextPtr(row.MarkdownEn),
	}
}
