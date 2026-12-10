// Package governingdocs is the governing documents (styrdokument) at
// /documents/governing.
package governingdocs

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

var (
	ErrNotFound     = errors.New("governingdocs: not found")
	ErrInvalidInput = errors.New("governingdocs: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

// writableTypes are the types documents can be created or edited with.
// The enum has more (MEETING, OTHER, PLAN_OF_OPERATIONS, ...), which
// nothing creates.
var writableTypes = map[string]bool{"POLICY": true, "GUIDELINE": true}

type Service struct {
	queries *db.Queries
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx)}
}

// List lists the governing documents. Requires GoverningDocumentRead:
// unlike most content they aren't public.
func (s *Service) List(ctx context.Context) ([]GoverningDocument, error) {
	if err := auth.Require(ctx, apinames.GoverningDocumentRead); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListGoverningDocuments(ctx)
	if err != nil {
		return nil, fmt.Errorf("list governing documents: %w", err)
	}
	docs := make([]GoverningDocument, len(rows))
	for i, row := range rows {
		docs[i] = toDocument(row)
	}
	return docs, nil
}

func (s *Service) Get(ctx context.Context, id string) (*GoverningDocument, error) {
	if err := auth.Require(ctx, apinames.GoverningDocumentRead); err != nil {
		return nil, err
	}
	docID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid id: %v", err)
	}
	row, err := s.queries.GetGoverningDocumentByID(ctx, docID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get governing document: %w", err)
	}
	doc := toDocument(row)
	return &doc, nil
}

// Create requires GoverningDocumentWrite.
func (s *Service) Create(
	ctx context.Context,
	input GoverningDocumentInput,
) (*GoverningDocument, error) {
	if err := auth.Require(ctx, apinames.GoverningDocumentWrite); err != nil {
		return nil, err
	}
	if !writableTypes[string(input.Type)] {
		return nil, invalidf("type must be POLICY or GUIDELINE, got %q", input.Type)
	}
	if input.Title == "" || input.URL == "" {
		return nil, invalidf("title and url are required")
	}

	row, err := s.queries.CreateGoverningDocument(ctx, db.CreateGoverningDocumentParams{
		Title: input.Title,
		Url:   input.URL,
		Type:  db.DocumentType(input.Type),
	})
	if err != nil {
		return nil, fmt.Errorf("create governing document: %w", err)
	}
	doc := toDocument(row)
	return &doc, nil
}

// Update requires GoverningDocumentWrite.
func (s *Service) Update(
	ctx context.Context,
	id string,
	input GoverningDocumentInput,
) (*GoverningDocument, error) {
	if err := auth.Require(ctx, apinames.GoverningDocumentWrite); err != nil {
		return nil, err
	}
	if !writableTypes[string(input.Type)] {
		return nil, invalidf("type must be POLICY or GUIDELINE, got %q", input.Type)
	}
	if input.Title == "" || input.URL == "" {
		return nil, invalidf("title and url are required")
	}
	docID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid id: %v", err)
	}
	if _, err := s.queries.GetGoverningDocumentByID(ctx, docID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get governing document: %w", err)
	}

	row, err := s.queries.UpdateGoverningDocument(ctx, db.UpdateGoverningDocumentParams{
		ID:    docID,
		Title: input.Title,
		Url:   input.URL,
		Type:  db.DocumentType(input.Type),
	})
	if err != nil {
		return nil, fmt.Errorf("update governing document: %w", err)
	}
	doc := toDocument(row)
	return &doc, nil
}

// Delete soft-deletes a document (sets deleted_at), like songs, articles
// and events.
func (s *Service) Delete(ctx context.Context, id string) error {
	if err := auth.Require(ctx, apinames.GoverningDocumentWrite); err != nil {
		return err
	}
	docID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid id: %v", err)
	}
	// Any type, unlike Get/Update: the list page can delete any
	// document.
	if _, err := s.queries.GetAnyGoverningDocumentByID(ctx, docID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("get governing document: %w", err)
	}
	if err := s.queries.SoftDeleteGoverningDocument(ctx, docID); err != nil {
		return fmt.Errorf("delete governing document: %w", err)
	}
	return nil
}

func toDocument(row db.Document) GoverningDocument {
	return GoverningDocument{
		ID:        dbutil.UUIDStr(row.ID),
		Title:     row.Title,
		URL:       row.Url,
		Type:      DocumentType(row.Type),
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
}
