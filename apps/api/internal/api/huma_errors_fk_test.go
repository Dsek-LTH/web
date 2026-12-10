package api

import (
	"errors"
	"fmt"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestForeignKeyViolationsAreTheCallersMistake(t *testing.T) {
	for _, tc := range []struct {
		message string
		want    int
	}{
		{`insert or update on table "_article_tags" violates foreign key constraint "_article_tags_B_fkey"`, 422},
		{`update or delete on table "tags" violates foreign key constraint "x" on table "y"`, 409},
	} {
		err := fmt.Errorf("set tags: %w", &pgconn.PgError{Code: "23503", Message: tc.message})
		var se huma.StatusError
		if !errors.As(humaServiceError(err), &se) || se.GetStatus() != tc.want {
			t.Errorf("%q: got %v, want status %d", tc.message, humaServiceError(err), tc.want)
		}
	}
}
