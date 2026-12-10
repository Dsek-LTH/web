package doors

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// TestSaltoRolePrefixMatching runs against the dev database (POSTGRES_URL,
// falling back to the repo's .env) inside a rolled-back transaction, and
// skips without one. It pins how a door policy's role is matched against
// position ids: literally as a prefix (a "_" in the role is not a LIKE
// wildcard), except the role "_", which matches every position.
func TestSaltoRolePrefixMatching(t *testing.T) {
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
	// pfx.a_b holds a literal "_"; pfx.aXb only matches "pfx.a_b%" if the
	// "_" is treated as a wildcard.
	for pos, sid := range map[string]string{
		"pfx.a_b": "pfxlit", "pfx.aXb": "pfxwild", "pfx.other": "pfxother",
	} {
		exec(`INSERT INTO positions (id, name_sv) VALUES ($1, $1)`, pos)
		exec(`INSERT INTO members (student_id) VALUES ($1)`, sid)
		exec(`INSERT INTO mandates (member_id, position_id, start_date, end_date, last_synced)
			SELECT id, $2, current_date - 1, current_date + 1, current_date
			FROM members WHERE student_id = $1`, sid, pos)
	}
	for door, role := range map[string]string{"pfx-literal": "pfx.a_b", "pfx-any": "_"} {
		exec(`INSERT INTO doors (name, verbose_name) VALUES ($1, $1)`, door)
		exec(`INSERT INTO door_access_policies (door_name, role) VALUES ($1, $2)`, door, role)
	}

	service := NewService(tx)
	allowed := func(door string) []string {
		t.Helper()
		ids, err := service.resolveAllowedStudentIDs(ctx, door)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}

	if got := allowed("pfx-literal"); !slices.Equal(got, []string{"pfxlit"}) {
		t.Errorf(`role "pfx.a_b" allowed %v, want only [pfxlit] ("_" must match literally)`, got)
	}
	got := allowed("pfx-any")
	for _, sid := range []string{"pfxlit", "pfxwild", "pfxother"} {
		if !slices.Contains(got, sid) {
			t.Errorf(
				`role "_" allowed %v, want every current mandate holder (missing %s)`,
				got,
				sid,
			)
		}
	}

	// A door nobody may open is an error, never an empty list.
	exec(`INSERT INTO doors (name, verbose_name) VALUES ('t1589-empty', 't1589-empty')`)
	if ids, err := service.ResolveAllowedStudentIDs(
		ctx,
		"t1589-empty",
	); !errors.Is(
		err,
		ErrEmptyAccessList,
	) {
		t.Errorf("empty door: got %v, %v; want ErrEmptyAccessList", ids, err)
	}
}
