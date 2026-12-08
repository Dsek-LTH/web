// Package elections is the committees' election announcements at
// /elections. Voting happens elsewhere: Election.link points to an
// external form. Nominations (/yrka) aren't here either; SvelteKit sends
// them as an email.
package elections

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
)

var (
	ErrNotFound     = errors.New("elections: not found")
	ErrInvalidInput = errors.New("elections: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

type Service struct {
	queries *db.Queries
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx)}
}

// List lists the elections that haven't closed yet, soonest-closing
// first, for anyone. A closed election isn't listed anywhere.
func (s *Service) List(ctx context.Context) ([]Election, error) {
	rows, err := s.queries.ListOpenElections(ctx)
	if err != nil {
		return nil, fmt.Errorf("list elections: %w", err)
	}
	language := locale.FromContext(ctx)
	out := make([]Election, len(rows))
	for i, row := range rows {
		out[i] = toElection(electionRow(row), language)
	}
	return out, nil
}

// Get returns an election, closed or not, for anyone (the edit page uses
// it).
func (s *Service) Get(ctx context.Context, id string) (*Election, error) {
	electionID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid id: %v", err)
	}
	row, err := s.queries.GetElectionByID(ctx, electionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get election: %w", err)
	}
	language := locale.FromContext(ctx)
	e := toElection(electionRow(row), language)
	return &e, nil
}

// Create requires ElectionCreate.
func (s *Service) Create(ctx context.Context, input ElectionInput) (*Election, error) {
	if err := auth.Require(ctx, apinames.ElectionCreate); err != nil {
		return nil, err
	}
	if err := validate(input); err != nil {
		return nil, err
	}
	committeeID, err := dbutil.ParseUUID(input.CommitteeID)
	if err != nil {
		return nil, invalidf("invalid committeeId: %v", err)
	}
	row, err := s.queries.CreateElection(ctx, db.CreateElectionParams{
		CommitteeID: committeeID,
		MarkdownSv:  input.MarkdownSv,
		MarkdownEn:  dbutil.ToText(input.MarkdownEn),
		Link:        input.Link,
		ExpiresAt:   dbutil.ToTimestamptz(&input.ExpiresAt),
	})
	if err != nil {
		return nil, fmt.Errorf("create election: %w", err)
	}
	return s.Get(ctx, dbutil.UUIDStr(row.ID))
}

// Update replaces every field of an election. Requires ElectionUpdate.
func (s *Service) Update(ctx context.Context, id string, input ElectionInput) (*Election, error) {
	if err := auth.Require(ctx, apinames.ElectionUpdate); err != nil {
		return nil, err
	}
	if err := validate(input); err != nil {
		return nil, err
	}
	electionID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid id: %v", err)
	}
	committeeID, err := dbutil.ParseUUID(input.CommitteeID)
	if err != nil {
		return nil, invalidf("invalid committeeId: %v", err)
	}
	if _, err := s.queries.UpdateElection(ctx, db.UpdateElectionParams{
		ID:          electionID,
		CommitteeID: committeeID,
		MarkdownSv:  input.MarkdownSv,
		MarkdownEn:  dbutil.ToText(input.MarkdownEn),
		Link:        input.Link,
		ExpiresAt:   dbutil.ToTimestamptz(&input.ExpiresAt),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update election: %w", err)
	}
	return s.Get(ctx, id)
}

// Delete removes an election for good (there's no removed_at). Requires
// ElectionDelete.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := auth.Require(ctx, apinames.ElectionDelete); err != nil {
		return err
	}
	electionID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid id: %v", err)
	}
	n, err := s.queries.DeleteElection(ctx, electionID)
	if err != nil {
		return fmt.Errorf("delete election: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func validate(in ElectionInput) error {
	if in.CommitteeID == "" {
		return invalidf("committeeId is required")
	}
	if in.MarkdownSv == "" {
		return invalidf("markdownSv is required")
	}
	if in.Link == "" {
		return invalidf("link is required")
	}
	if in.ExpiresAt.IsZero() {
		return invalidf("expiresAt is required")
	}
	return nil
}
