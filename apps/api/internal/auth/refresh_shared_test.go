package auth

import (
	"context"
	"crypto/sha256"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/oauth2"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// The tests below stand two OIDCClients, like two API replicas, on one
// database. They run against the dev database (POSTGRES_URL, falling back
// to the repo's .env) and skip without one.

func sharedRefreshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		t.Skip("POSTGRES_URL not set")
	}
	pool, err := db.NewPool(context.Background(), dsn)
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// replicas returns two clients sharing pool and a token endpoint where
// firstToken is valid, and that endpoint's exchange count.
func replicas(
	t *testing.T,
	pool *pgxpool.Pool,
	firstToken string,
) (*OIDCClient, *OIDCClient, *int) {
	t.Helper()
	srv, exchanges := rotatingTokenServer(t, firstToken)
	codec := NewSessionCodec("test secret")
	newClient := func() *OIDCClient {
		return &OIDCClient{
			oauth2Config: oauth2.Config{
				ClientID: "client",
				Endpoint: oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams},
			},
			sessionCodec: codec,
			pool:         pool,
		}
	}
	t.Cleanup(func() {
		spent := sha256.Sum256([]byte(firstToken))
		_, _ = pool.Exec(context.Background(),
			"DELETE FROM session_refreshes WHERE spent_token_hash = $1", spent[:])
	})
	return newClient(), newClient(), exchanges
}

// uniqueToken keeps runs apart: a refresh saved by an earlier run would
// otherwise answer this one.
func uniqueToken(t *testing.T) string {
	return t.Name() + "-" + time.Now().Format(time.RFC3339Nano)
}

func TestRefreshReplayOnAnotherReplicaGetsSameSession(t *testing.T) {
	pool := sharedRefreshPool(t)
	token := uniqueToken(t)
	first, second, exchanges := replicas(t, pool, token)
	stale := SessionData{StudentID: "ab1234cd-s", RefreshToken: token}

	refreshed, err := first.Refresh(context.Background(), stale)
	if err != nil {
		t.Fatalf("refresh on the first replica: %v", err)
	}
	// The same expired cookie at the other replica, after the first
	// exchange finished.
	replayed, err := second.Refresh(context.Background(), stale)
	if err != nil {
		t.Fatalf("replayed refresh on the second replica: %v", err)
	}
	if replayed.RefreshToken != refreshed.RefreshToken || replayed.RefreshToken == token {
		t.Errorf("replay got refresh token %q, want the rotated %q",
			replayed.RefreshToken, refreshed.RefreshToken)
	}
	if *exchanges != 1 {
		t.Errorf("token endpoint used %d times, want 1", *exchanges)
	}

	// Past the grace window the spent token is Authentik's call again.
	spent := sha256.Sum256([]byte(token))
	if _, err := pool.Exec(context.Background(),
		"UPDATE session_refreshes SET refreshed_at = now() - interval '2 minutes' "+
			"WHERE spent_token_hash = $1", spent[:]); err != nil {
		t.Fatal(err)
	}
	_, third, _ := replicas(t, pool, "unused")
	third.oauth2Config = second.oauth2Config
	if _, err := third.Refresh(context.Background(), stale); err == nil {
		t.Error("refresh with a spent token after the grace window succeeded")
	}
}

// Requests with the same expired cookie reaching both replicas at once
// exchange the token once and all get the same session.
func TestConcurrentRefreshesAcrossReplicasExchangeOnce(t *testing.T) {
	pool := sharedRefreshPool(t)
	token := uniqueToken(t)
	first, second, exchanges := replicas(t, pool, token)
	stale := SessionData{StudentID: "ab1234cd-s", RefreshToken: token}

	const requests = 8
	results := make([]string, requests)
	var wg sync.WaitGroup
	for i := range requests {
		client := first
		if i%2 == 1 {
			client = second
		}
		wg.Go(func() {
			refreshed, err := client.Refresh(context.Background(), stale)
			if err != nil {
				t.Errorf("request %d: %v", i, err)
				return
			}
			results[i] = refreshed.RefreshToken
		})
	}
	wg.Wait()
	for i, got := range results {
		if got != results[0] || got == token {
			t.Errorf("request %d got refresh token %q, request 0 %q", i, got, results[0])
		}
	}
	if *exchanges != 1 {
		t.Errorf("token endpoint used %d times, want 1", *exchanges)
	}
}

// Without the database the refresh still happens, only unshared.
func TestRefreshWithoutDatabaseStillRefreshes(t *testing.T) {
	pool := sharedRefreshPool(t)
	token := uniqueToken(t)
	client, _, exchanges := replicas(t, pool, token)
	closed, err := pgxpool.New(context.Background(), pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	client.pool = closed

	refreshed, err := client.Refresh(context.Background(), SessionData{RefreshToken: token})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if refreshed.RefreshToken == token || *exchanges != 1 {
		t.Errorf("got refresh token %q after %d exchanges, want a rotated one after 1",
			refreshed.RefreshToken, *exchanges)
	}
}
