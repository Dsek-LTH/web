// Package adminsettings is the generic key/value store behind
// /admin/settings (admin_settings). Other domains read their own keys
// from it, such as internal/notifications' Discord webhook config.
package adminsettings

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
)

var (
	ErrNotFound     = errors.New("adminsettings: not found")
	ErrInvalidInput = errors.New("adminsettings: invalid input")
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

func toSetting(row db.AdminSetting) AdminSetting {
	return AdminSetting{
		Key:       row.Key,
		Value:     row.Value.String,
		CreatedAt: row.CreatedAt.Time,
		UpdatedAt: row.UpdatedAt.Time,
	}
}

// List lists every setting. Requires AdminSettingsRead.
func (s *Service) List(ctx context.Context) ([]AdminSetting, error) {
	if err := auth.Require(ctx, apinames.AdminSettingsRead); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListAdminSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("list admin settings: %w", err)
	}
	out := make([]AdminSetting, len(rows))
	for i, row := range rows {
		out[i] = toSetting(row)
	}
	return out, nil
}

// Upsert creates or updates one setting. Requires AdminSettingsUpdate.
func (s *Service) Upsert(ctx context.Context, key, value string) (*AdminSetting, error) {
	if err := auth.Require(ctx, apinames.AdminSettingsUpdate); err != nil {
		return nil, err
	}
	if key == "" {
		return nil, invalidf("key is required")
	}
	row, err := s.queries.UpsertAdminSetting(ctx, db.UpsertAdminSettingParams{
		Key:   key,
		Value: pgtype.Text{String: value, Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("upsert admin setting: %w", err)
	}
	out := toSetting(row)
	return &out, nil
}

// Delete removes one setting. Requires AdminSettingsDelete.
func (s *Service) Delete(ctx context.Context, key string) error {
	if err := auth.Require(ctx, apinames.AdminSettingsDelete); err != nil {
		return err
	}
	n, err := s.queries.DeleteAdminSetting(ctx, key)
	if err != nil {
		return fmt.Errorf("delete admin setting: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
