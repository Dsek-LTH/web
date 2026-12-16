package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

// rotatingTokenServer is a token endpoint that, like Authentik, rotates the
// refresh token on every use and rejects a spent one. firstToken is the one
// valid refresh token to begin with.
func rotatingTokenServer(t *testing.T, firstToken string) (*httptest.Server, *int) {
	t.Helper()
	var mu sync.Mutex
	valid := map[string]bool{firstToken: true}
	exchanges := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		rt := r.FormValue("refresh_token")
		w.Header().Set("Content-Type", "application/json")
		if !valid[rt] {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		delete(valid, rt)
		exchanges++
		next := rt + "'"
		valid[next] = true
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "at",
			"token_type":    "Bearer",
			"expires_in":    300,
			"refresh_token": next,
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &exchanges
}

func TestRefreshReplayOfRotatedTokenGetsSameSession(t *testing.T) {
	srv, exchanges := rotatingTokenServer(t, "rt-1")
	client := &OIDCClient{oauth2Config: oauth2.Config{
		ClientID: "client",
		Endpoint: oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams},
	}}
	stale := SessionData{StudentID: "ab1234cd-s", RefreshToken: "rt-1"}

	first, err := client.Refresh(context.Background(), stale)
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	// The same expired cookie again, after the first exchange finished.
	second, err := client.Refresh(context.Background(), stale)
	if err != nil {
		t.Fatalf("replayed refresh: %v", err)
	}
	if second.RefreshToken != first.RefreshToken || second.RefreshToken == "rt-1" {
		t.Errorf(
			"replay got refresh token %q, want the rotated %q",
			second.RefreshToken,
			first.RefreshToken,
		)
	}
	if *exchanges != 1 {
		t.Errorf("token endpoint used %d times, want 1", *exchanges)
	}

	// Past the grace window the spent token is Authentik's call again.
	client.recentRefreshesMu.Lock()
	r := client.recentRefreshes["rt-1"]
	r.at = r.at.Add(-2 * refreshGrace)
	client.recentRefreshes["rt-1"] = r
	client.recentRefreshesMu.Unlock()
	if _, err := client.Refresh(context.Background(), stale); err == nil {
		t.Error("refresh with a spent token after the grace window succeeded")
	}
}

// TestRefreshTakesGroupsFromNewIDToken: a mandate synced to Authentik shows
// up as a group in the ID token of the next refresh, and the session takes
// it from there - new roles (and their policies) without logging in again.
// A refresh that comes back without an ID token keeps the groups it had.
func TestRefreshTakesGroupsFromNewIDToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const issuer = "https://authentik.test"

	var idToken string // what the token endpoint sends next, if anything
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := map[string]any{
			"access_token":  "at",
			"token_type":    "Bearer",
			"expires_in":    300,
			"refresh_token": "rt-next",
		}
		if idToken != "" {
			body["id_token"] = idToken
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)

	client := &OIDCClient{
		oauth2Config: oauth2.Config{
			ClientID: "client",
			Endpoint: oauth2.Endpoint{TokenURL: srv.URL, AuthStyle: oauth2.AuthStyleInParams},
		},
		verifier: oidc.NewVerifier(
			issuer,
			&oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Public()}},
			&oidc.Config{ClientID: "client"},
		),
	}

	idToken, err = jwt.Signed(signer).Claims(jwt.Claims{
		Issuer:   issuer,
		Subject:  "sub",
		Audience: jwt.Audience{"client"},
		Expiry:   jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
		IssuedAt: jwt.NewNumericDate(time.Now()),
	}).Claims(map[string]any{
		"groups": []string{"dsek.cpu.dwwwansv", "dsek.cpu.utvecklare"},
	}).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	session := SessionData{
		StudentID:    "ab1234cd-s",
		RefreshToken: "rt-1",
		GroupList:    []string{"dsek.cpu.dwwwansv"},
	}
	refreshed, err := client.Refresh(context.Background(), session)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	want := []string{"dsek.cpu.dwwwansv", "dsek.cpu.utvecklare"}
	if !slices.Equal(refreshed.GroupList, want) {
		t.Errorf("groups after refresh = %v, want %v", refreshed.GroupList, want)
	}

	idToken = ""
	again, err := client.Refresh(context.Background(), SessionData{
		StudentID:    "ab1234cd-s",
		RefreshToken: "rt-2",
		GroupList:    want,
	})
	if err != nil {
		t.Fatalf("refresh without an ID token: %v", err)
	}
	if !slices.Equal(again.GroupList, want) {
		t.Errorf("groups after a refresh without an ID token = %v, want %v", again.GroupList, want)
	}
}
