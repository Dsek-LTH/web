package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/gob"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// AuthentikProfile is the part of Authentik's ID token claims this API
// reads.
type AuthentikProfile struct {
	Sub               string   `json:"sub"`
	PreferredUsername string   `json:"preferred_username"`
	GivenName         string   `json:"given_name"`
	FamilyName        string   `json:"family_name"`
	Email             string   `json:"email"`
	Groups            []string `json:"groups"`
}

// oauthStateData is the short-lived cookie carrying PKCE state across the
// redirect to Authentik and back - separate from SessionData/
// SessionCookieName, and never shared with SvelteKit (login/callback both
// happen on this API's own origin).
type oauthStateData struct {
	State        string
	CodeVerifier string
	ReturnTo     string
}

const oauthStateCookieName = "dsek_oauth_state"

func init() {
	gob.Register(oauthStateData{})
}

// OIDCClient owns the OAuth2/OIDC handshake with Authentik: login,
// callback, logout.
type OIDCClient struct {
	oauth2Config oauth2.Config
	verifier     *oidc.IDTokenVerifier
	sessionCodec *SessionCodec
	// pool shares refreshes between replicas (see Refresh); nil in tests,
	// where they're only remembered in this process.
	pool          *pgxpool.Pool
	queries       *db.Queries
	endSessionURL string
	frontendURL   string
	seeder        MemberSeeder
	// refreshGroup collapses concurrent Refresh calls that share the same
	// refresh token into a single upstream call - see Refresh's doc comment.
	refreshGroup singleflight.Group
	// recentRefreshes remembers each refresh's result by the refresh token
	// it used, for refreshGrace, in this process - see Refresh's doc
	// comment.
	recentRefreshesMu sync.Mutex
	recentRefreshes   map[string]recentRefresh
}

type recentRefresh struct {
	session SessionData
	at      time.Time
}

// MemberSeeder gives a new member its default notification settings and
// tag subscriptions (notifications.Service.SeedDefaults). It's an
// interface because internal/notifications imports this package, so this
// one can't import it back; cmd/api passes the service in.
type MemberSeeder interface {
	SeedDefaults(ctx context.Context, memberID string) error
}

// NewOIDCClient discovers the issuer's endpoints and keys. How ID tokens
// are verified follows the algorithm the issuer advertises: an Authentik
// provider with a signing key signs them asymmetrically (RS256, as dsek.se's
// do), checked against the issuer's JWKS, and one without a key signs them
// with HS256 using the client secret, checked by hmacKeySet. clientSecret
// is empty for the dev provider, a public PKCE client. Either way every ID
// token is verified.
func NewOIDCClient(
	ctx context.Context,
	issuer, clientID, clientSecret, callbackURL, endSessionURL, frontendURL string,
	sessionCodec *SessionCodec,
	pool *pgxpool.Pool,
	seeder MemberSeeder,
) (*OIDCClient, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}

	var discovery struct {
		SigningAlgs []string `json:"id_token_signing_alg_values_supported"`
	}
	if err := provider.Claims(&discovery); err != nil {
		return nil, fmt.Errorf("auth: read OIDC discovery: %w", err)
	}

	verifierConfig := &oidc.Config{ClientID: clientID}
	var verifier *oidc.IDTokenVerifier
	if signsWithClientSecret(discovery.SigningAlgs) {
		if clientSecret == "" {
			return nil, errors.New(
				"auth: the issuer signs ID tokens with HS256, which needs a client secret",
			)
		}
		verifierConfig.SupportedSigningAlgs = []string{"HS256"}
		verifier = oidc.NewVerifier(
			issuer,
			hmacKeySet{secret: []byte(clientSecret)},
			verifierConfig,
		)
	} else {
		verifier = provider.Verifier(verifierConfig)
	}

	return &OIDCClient{
		oauth2Config: oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  callbackURL,
			// "splitname" is Authentik's custom scope that splits the
			// profile name into given_name/family_name claims.
			Scopes: []string{
				"openid", "profile", "email", "offline_access", "splitname", "electus",
			},
		},
		verifier:      verifier,
		sessionCodec:  sessionCodec,
		pool:          pool,
		queries:       db.New(pool),
		endSessionURL: endSessionURL,
		frontendURL:   frontendURL,
		seeder:        seeder,
	}, nil
}

// LoginHandler redirects to Authentik's authorize endpoint, stashing PKCE
// state in a short-lived cookie (10 minutes - plenty for a login redirect
// round trip) scoped to this API's own origin only.
func (c *OIDCClient) LoginHandler(w http.ResponseWriter, r *http.Request) {
	returnTo := safeReturnTo(r.URL.Query().Get("returnTo"))
	state, err := randomToken()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	verifier := oauth2.GenerateVerifier()

	value, err := c.sessionCodec.encodeNamed(oauthStateCookieName, oauthStateData{
		State:        state,
		CodeVerifier: verifier,
		ReturnTo:     returnTo,
	})
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
	})

	authURL := c.oauth2Config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
	http.Redirect(w, r, authURL, http.StatusFound)
}

// CallbackHandler exchanges the authorization code, verifies the ID token,
// resolves-or-creates the Member row, and mints the session cookie.
func (c *OIDCClient) CallbackHandler(w http.ResponseWriter, r *http.Request) {
	stateCookie, err := r.Cookie(oauthStateCookieName)
	if err != nil {
		http.Error(w, "missing oauth state", http.StatusBadRequest)
		return
	}
	// Clear the state cookie regardless of outcome - it's single-use. Same
	// attributes as when it was set.
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
	})

	var stateData oauthStateData
	if err := c.sessionCodec.decodeNamed(
		oauthStateCookieName,
		stateCookie.Value,
		&stateData,
	); err != nil {
		http.Error(w, "invalid oauth state", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("state") != stateData.State {
		http.Error(w, "state mismatch", http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	token, err := c.oauth2Config.Exchange(
		r.Context(),
		code,
		oauth2.VerifierOption(stateData.CodeVerifier),
	)
	if err != nil {
		slog.Warn("auth: token exchange failed", "err", err)
		http.Error(w, "token exchange failed", http.StatusBadGateway)
		return
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		http.Error(w, "missing id_token", http.StatusBadGateway)
		return
	}
	idToken, err := c.verifier.Verify(r.Context(), rawIDToken)
	if err != nil {
		slog.Warn("auth: id_token verification failed", "err", err)
		http.Error(w, "id_token verification failed", http.StatusBadGateway)
		return
	}
	var profile AuthentikProfile
	if err := idToken.Claims(&profile); err != nil {
		http.Error(w, "invalid id_token claims", http.StatusBadGateway)
		return
	}

	if err := resolveOrCreateMember(r.Context(), c.queries, c.seeder, profile); err != nil {
		slog.Error("auth: resolve member", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	session := SessionData{
		StudentID:    profile.PreferredUsername,
		GroupList:    profile.Groups,
		RefreshToken: token.RefreshToken,
		ExpiresAt:    token.Expiry,
	}
	if err := SetSessionCookie(w, c.sessionCodec, session); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, c.frontendURL+stateData.ReturnTo, http.StatusFound)
}

// Refresh exchanges session's refresh token for a new access token,
// returning an updated SessionData (see exchange).
//
// Concurrent calls sharing the same refresh token (e.g. several requests
// from the same browser arriving right as the session expires) are
// collapsed via refreshGroup into a single upstream exchange, and all
// callers get its result. This matters because Authentik rotates refresh
// tokens: without collapsing, two simultaneous exchanges would race to
// consume the same (single-use) token, and the loser's request would see
// a hard refresh failure and get treated as logged out - a spurious,
// user-visible logout under nothing worse than two concurrent tabs/
// requests.
//
// The exchange itself deliberately runs on a detached context (bounded by
// refreshTimeout) rather than ctx: singleflight.Do runs the function once
// on behalf of every waiter, so if it used whichever caller's ctx happened
// to be "leader", that caller disconnecting (context.Canceled) would abort
// the refresh for every other concurrent request too - the same spurious
// logout this is meant to prevent, just moved to the leader's cancellation
// instead of the race. ctx is still honored below: if the caller's own
// context is done before the (possibly shared) exchange finishes, this
// returns promptly without waiting the full refreshTimeout, but without
// cancelling the in-flight exchange out from under any other waiter.
//
// singleflight only helps while the exchange is in flight, and only
// within one replica. A request that still carries the old cookie can
// arrive after it finished, or at another replica: a page's SvelteKit
// server and the browser both calling with the cookie they had, or a
// second tab. Authentik has already rotated that refresh token, so
// exchanging it again fails with invalid_grant - the same spurious logout.
// So the result is also kept for refreshGrace, keyed by the token that was
// spent, and a late caller gets the same refreshed session (and its cookie
// re-issued): in this process, and in session_refreshes for the other
// replicas. Across replicas, refreshes of one token take an advisory lock
// on it, so the second one waits for the first and then finds its result.
const (
	refreshTimeout = 10 * time.Second
	refreshGrace   = time.Minute
)

func (c *OIDCClient) Refresh(ctx context.Context, session SessionData) (SessionData, error) {
	if refreshed, ok := c.recentRefresh(session.RefreshToken); ok {
		return refreshed, nil
	}

	done := c.refreshGroup.DoChan(session.RefreshToken, func() (any, error) {
		refreshCtx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()
		updated, err := c.refreshShared(refreshCtx, session)
		if err != nil {
			return SessionData{}, err
		}
		c.rememberRefresh(session.RefreshToken, updated)
		return updated, nil
	})

	select {
	case result := <-done:
		if result.Err != nil {
			return SessionData{}, result.Err
		}
		return result.Val.(SessionData), nil
	case <-ctx.Done():
		return SessionData{}, ctx.Err()
	}
}

// refreshShared is exchange, run at most once per refresh token across
// every replica: under an advisory lock on the token, it returns what an
// earlier refresh of the token saved in session_refreshes, or exchanges
// it and saves the result.
//
// The lock is only there to keep a spent token from reaching Authentik
// again, so if the database fails before the exchange, this exchanges
// anyway, and if saving the result fails, it still returns it: the caller
// gets a working session either way.
func (c *OIDCClient) refreshShared(ctx context.Context, session SessionData) (SessionData, error) {
	if c.pool == nil {
		return c.exchange(ctx, session)
	}
	spent := sha256.Sum256([]byte(session.RefreshToken))
	lockName := base64.RawURLEncoding.EncodeToString(spent[:])
	var (
		updated   SessionData
		exchanged bool
	)
	err := dbutil.WithXactLock(
		ctx,
		c.pool,
		dbutil.LockSessionRefresh,
		lockName,
		func(tx pgx.Tx) error {
			queries := db.New(tx)
			saved, err := queries.GetSessionRefresh(ctx, db.GetSessionRefreshParams{
				SpentTokenHash: spent[:],
				GraceSeconds:   refreshGrace.Seconds(),
			})
			if err == nil {
				updated, err = c.sessionCodec.Decode(saved)
				if err == nil {
					return nil
				}
				slog.Warn("auth: decode a saved session refresh", "err", err)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			updated, err = c.exchange(ctx, session)
			if err != nil {
				return err
			}
			exchanged = true
			encoded, err := c.sessionCodec.Encode(updated)
			if err != nil {
				return err
			}
			if err := queries.SaveSessionRefresh(ctx, db.SaveSessionRefreshParams{
				SpentTokenHash: spent[:],
				Session:        encoded,
			}); err != nil {
				return err
			}
			return queries.DeleteExpiredSessionRefreshes(ctx, refreshGrace.Seconds())
		},
	)
	switch {
	case err == nil:
		return updated, nil
	case exchanged:
		slog.Error("auth: save a session refresh for the other replicas", "err", err)
		return updated, nil
	case isExchangeError(err):
		return SessionData{}, err
	default:
		slog.Error("auth: share a session refresh, refreshing without it", "err", err)
		return c.exchange(ctx, session)
	}
}

// exchangeError is the token endpoint failing, as opposed to the database
// around it.
type exchangeError struct{ err error }

func (e *exchangeError) Error() string { return e.err.Error() }
func (e *exchangeError) Unwrap() error { return e.err }

func isExchangeError(err error) bool {
	var exchange *exchangeError
	return errors.As(err, &exchange)
}

// exchange spends session's refresh token at Authentik's token endpoint.
// The groups come from the refreshed ID token, verified like
// CallbackHandler verifies the first one; if Authentik returns no new ID
// token, the groups stay as they were.
func (c *OIDCClient) exchange(ctx context.Context, session SessionData) (SessionData, error) {
	token, err := c.oauth2Config.TokenSource(ctx, &oauth2.Token{
		RefreshToken: session.RefreshToken,
	}).Token()
	if err != nil {
		return SessionData{}, &exchangeError{err}
	}

	updated := session
	updated.ExpiresAt = token.Expiry
	if token.RefreshToken != "" {
		updated.RefreshToken = token.RefreshToken
	}
	if rawIDToken, ok := token.Extra("id_token").(string); ok {
		if idToken, err := c.verifier.Verify(ctx, rawIDToken); err == nil {
			var profile AuthentikProfile
			if err := idToken.Claims(&profile); err == nil {
				updated.GroupList = profile.Groups
			}
		}
	}
	return updated, nil
}

func (c *OIDCClient) recentRefresh(refreshToken string) (SessionData, bool) {
	c.recentRefreshesMu.Lock()
	defer c.recentRefreshesMu.Unlock()
	r, ok := c.recentRefreshes[refreshToken]
	if !ok || time.Since(r.at) > refreshGrace {
		return SessionData{}, false
	}
	return r.session, true
}

func (c *OIDCClient) rememberRefresh(refreshToken string, session SessionData) {
	c.recentRefreshesMu.Lock()
	defer c.recentRefreshesMu.Unlock()
	now := time.Now()
	for token, r := range c.recentRefreshes {
		if now.Sub(r.at) > refreshGrace {
			delete(c.recentRefreshes, token)
		}
	}
	if c.recentRefreshes == nil {
		c.recentRefreshes = make(map[string]recentRefresh)
	}
	c.recentRefreshes[refreshToken] = recentRefresh{session: session, at: now}
}

// LogoutHandler (POST /auth/logout, a form the frontend submits) clears
// the session cookie and redirects to Authentik's end-session endpoint,
// without a redirect back afterwards.
func (c *OIDCClient) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	ClearSessionCookie(w)
	http.Redirect(w, r, c.endSessionURL, http.StatusSeeOther)
}

// resolveOrCreateMember creates the member logging in if they don't exist
// yet, from their Authentik profile, and gives them the default
// notification settings.
func resolveOrCreateMember(
	ctx context.Context,
	queries *db.Queries,
	seeder MemberSeeder,
	profile AuthentikProfile,
) error {
	_, err := queries.GetMemberByStudentID(
		ctx,
		pgtype.Text{String: profile.PreferredUsername, Valid: true},
	)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	created, err := queries.CreateMember(ctx, db.CreateMemberParams{
		StudentID: pgtype.Text{String: profile.PreferredUsername, Valid: true},
		FirstName: pgtype.Text{String: profile.GivenName, Valid: profile.GivenName != ""},
		LastName:  pgtype.Text{String: profile.FamilyName, Valid: profile.FamilyName != ""},
		Email:     pgtype.Text{String: profile.Email, Valid: profile.Email != ""},
		ClassYear: pgtype.Int4{Int32: int32(time.Now().Year()), Valid: true},
	})
	if err != nil {
		return err
	}
	// Best-effort: failing to set up notifications mustn't stop the
	// member from logging in.
	if err := seeder.SeedDefaults(ctx, uuid.UUID(created.ID.Bytes).String()); err != nil {
		slog.Error("auth: seed default subscription settings for new member", "err", err)
	}
	return nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// safeReturnTo keeps the post-login redirect on the frontend: the callback
// redirects to frontendURL+returnTo, so anything but a plain path
// ("@evil.example", ".evil.example", "//evil.example") would leave it.
func safeReturnTo(returnTo string) string {
	if !strings.HasPrefix(returnTo, "/") ||
		strings.HasPrefix(returnTo, "//") ||
		strings.HasPrefix(returnTo, "/\\") {
		return "/"
	}
	return returnTo
}
