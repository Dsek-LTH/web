package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// noMembersDB is a db.DBTX with no members and no access policies: every
// single-row query finds nothing and every list is empty.
type noMembersDB struct{}

func (noMembersDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (noMembersDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return emptyRows{}, nil
}

func (noMembersDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return noRow{}
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

type emptyRows struct{}

func (emptyRows) Close()                                       {}
func (emptyRows) Err() error                                   { return nil }
func (emptyRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (emptyRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (emptyRows) Next() bool                                   { return false }
func (emptyRows) Scan(...any) error                            { return nil }
func (emptyRows) Values() ([]any, error)                       { return nil, nil }
func (emptyRows) RawValues() [][]byte                          { return nil }
func (emptyRows) Conn() *pgx.Conn                              { return nil }
func (emptyRows) TypeMap() *pgtype.Map                         { return pgtype.NewMap() }

type noSeason struct{}

func (noSeason) InjectStabenPolicy(_ context.Context, policies []string) ([]string, error) {
	return policies, nil
}

func (noSeason) NollaYear(context.Context) (int, error) { return 0, nil }

func TestSessionForMissingMemberIsAnonymous(t *testing.T) {
	codec := NewSessionCodec("test-secret")
	authenticator := NewRealAuthenticator(codec, nil, db.New(noMembersDB{}), noSeason{})

	value, err := codec.Encode(SessionData{
		StudentID: "gone1234-s",
		ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/me", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName(), Value: value})
	recorder := httptest.NewRecorder()

	id, err := authenticator.Authenticate(recorder, r)
	if err != nil {
		t.Fatalf("Authenticate: %v, want an anonymous identity", err)
	}
	if id.MemberID != "" || id.StudentID != "" {
		t.Errorf("identity = %+v, want anonymous", id)
	}
	cleared := false
	for _, c := range recorder.Result().Cookies() {
		if c.Name == SessionCookieName() && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Errorf("Set-Cookie = %q, want the session cookie cleared",
			strings.Join(recorder.Result().Header.Values("Set-Cookie"), "; "))
	}
}

// TestFailedRefreshKeepsSessionUnlessRejected: an expired session whose
// refresh Authentik turns down is logged out, but one Authentik merely
// fails to answer keeps its cookie for the next request to retry.
func TestFailedRefreshKeepsSessionUnlessRejected(t *testing.T) {
	for _, tc := range []struct {
		status      int
		wantCleared bool
	}{
		{http.StatusBadRequest, true},
		{http.StatusServiceUnavailable, false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		}))
		client := &OIDCClient{oauth2Config: oauth2.Config{
			ClientID: "client",
			Endpoint: oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams},
		}}
		codec := NewSessionCodec("test-secret")
		authenticator := NewRealAuthenticator(codec, client, db.New(noMembersDB{}), noSeason{})

		value, err := codec.Encode(SessionData{
			StudentID:    "ab1234cd-s",
			RefreshToken: "rt",
			ExpiresAt:    time.Now().Add(-time.Minute),
		})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/me", nil)
		r.AddCookie(&http.Cookie{Name: SessionCookieName(), Value: value})
		recorder := httptest.NewRecorder()

		id, err := authenticator.Authenticate(recorder, r)
		srv.Close()
		if err != nil {
			t.Fatalf("status %d: Authenticate: %v", tc.status, err)
		}
		if id.StudentID != "" {
			t.Errorf("status %d: identity = %+v, want anonymous", tc.status, id)
		}
		cleared := false
		for _, c := range recorder.Result().Cookies() {
			if c.Name == SessionCookieName() && c.MaxAge < 0 {
				cleared = true
			}
		}
		if cleared != tc.wantCleared {
			t.Errorf("status %d: cookie cleared = %v, want %v", tc.status, cleared, tc.wantCleared)
		}
	}
}
