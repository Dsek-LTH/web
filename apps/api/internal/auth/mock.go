package auth

import (
	"log/slog"
	"net/http"
)

// MockAuthenticator treats every request as authenticated as a single
// fixed Identity, regardless of any credentials (or lack thereof) on the
// request. It stands in for RealAuthenticator in local development
// (AUTH_MOCK=true) only. It is not a fallback for missing credentials on
// an otherwise-real authenticator.
//
// LogoutHandler makes the browser anonymous until LoginHandler, so the
// logged-out pages can be viewed too; anonymous resolves its requests.
//
// With requireCookie (NewCookieGatedMockAuthenticator), a request without a
// session cookie is anonymous as well. The end-to-end tests run this way, so a server-side call
// that drops the browser's cookies is anonymous there too, as it would be
// with real auth, instead of passing unnoticed.
type MockAuthenticator struct {
	identity      *Identity
	anonymous     Authenticator
	frontendURL   string
	requireCookie bool
}

// mockLoggedOutCookieName marks a browser that logged out of the mock.
const mockLoggedOutCookieName = "dsek_mock_logged_out"

// NewMockAuthenticator logs loudly on construction, so mocked auth is
// never on unnoticed. Logging in and out redirects to frontendURL.
func NewMockAuthenticator(
	identity *Identity,
	anonymous Authenticator,
	frontendURL string,
) *MockAuthenticator {
	slog.Warn(
		"auth: MOCK authenticator active - every request is treated as authenticated as this member with all policies. This must never run against a real deployment.",
		"member_id",
		identity.MemberID,
		"student_id",
		identity.StudentID,
	)
	return &MockAuthenticator{
		identity:    identity,
		anonymous:   anonymous,
		frontendURL: frontendURL,
	}
}

// NewCookieGatedMockAuthenticator is NewMockAuthenticator for requests
// with a session cookie (SessionCookieName, any value); requests without one go to
// anonymous.
func NewCookieGatedMockAuthenticator(
	identity *Identity,
	anonymous Authenticator,
	frontendURL string,
) *MockAuthenticator {
	m := NewMockAuthenticator(identity, anonymous, frontendURL)
	slog.Warn("auth: mock identity only for requests with a " + SessionCookieName() + " cookie")
	m.requireCookie = true
	return m
}

func (m *MockAuthenticator) Authenticate(
	w http.ResponseWriter,
	r *http.Request,
) (*Identity, error) {
	if _, err := r.Cookie(mockLoggedOutCookieName); err == nil {
		return m.anonymous.Authenticate(w, r)
	}
	if m.requireCookie {
		if _, err := r.Cookie(SessionCookieName()); err != nil {
			return m.anonymous.Authenticate(w, r)
		}
	}
	return m.identity, nil
}

// Routes are the /auth/* handlers for the mock: there is no provider, so no
// callback either.
func (m *MockAuthenticator) Routes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /auth/login":   m.LoginHandler,
		"POST /auth/logout": m.LogoutHandler,
	}
}

// LoginHandler undoes LogoutHandler.
func (m *MockAuthenticator) LoginHandler(w http.ResponseWriter, r *http.Request) {
	setMockLoggedOutCookie(w, "", -1)
	returnTo := safeReturnTo(r.URL.Query().Get("returnTo"))
	http.Redirect(w, r, m.frontendURL+returnTo, http.StatusFound)
}

// LogoutHandler makes this browser's requests anonymous.
func (m *MockAuthenticator) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	setMockLoggedOutCookie(w, "true", sessionCookieMaxAge)
	http.Redirect(w, r, m.frontendURL+"/", http.StatusSeeOther)
}

func setMockLoggedOutCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     mockLoggedOutCookieName,
		Value:    value,
		Domain:   CookieDomain(),
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
	})
}
