package auth

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
)

type fixedAuthenticator struct{ identity *Identity }

func (f fixedAuthenticator) Authenticate(http.ResponseWriter, *http.Request) (*Identity, error) {
	return f.identity, nil
}

// Logging out of the mock lasts until logging in again, and both send the
// browser back to the frontend.
func TestMockLogout(t *testing.T) {
	t.Setenv("AUTH_COOKIE_DOMAIN", "127.0.0.1")
	member, anonymous := &Identity{MemberID: "member"}, &Identity{}
	mock := NewMockAuthenticator(member, fixedAuthenticator{anonymous}, "http://localhost:5173")

	mux := http.NewServeMux()
	for pattern, handler := range mock.Routes() {
		mux.HandleFunc(pattern, handler)
	}
	var got *Identity
	mux.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		got, _ = mock.Authenticate(w, r)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, step := range []struct {
		method, path, location string
		want                   *Identity
	}{
		{http.MethodGet, "/me", "", member},
		{http.MethodPost, "/auth/logout", "http://localhost:5173/", anonymous},
		{
			http.MethodGet, "/auth/login?returnTo=%2Fevents%3Fpage%3D2",
			"http://localhost:5173/events?page=2", member,
		},
		{http.MethodPost, "/auth/logout", "http://localhost:5173/", anonymous},
		{
			http.MethodGet, "/auth/login?returnTo=%2F%2Fevil.example",
			"http://localhost:5173/", member,
		},
	} {
		request, err := http.NewRequest(step.method, server.URL+step.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := browser.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if location := response.Header.Get("Location"); location != step.location {
			t.Errorf("%s %s: redirects to %q, want %q",
				step.method, step.path, location, step.location)
		}

		response, err = browser.Get(server.URL + "/me")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if got != step.want {
			t.Errorf("after %s %s: got %+v, want %+v", step.method, step.path, got, step.want)
		}
	}
}

// With a session cookie required (the e2e tests), requests without one stay
// anonymous.
func TestCookieGatedMock(t *testing.T) {
	member, anonymous := &Identity{MemberID: "member"}, &Identity{}
	mock := NewCookieGatedMockAuthenticator(member, fixedAuthenticator{anonymous}, "")

	request := httptest.NewRequest(http.MethodGet, "/me", nil)
	if got, _ := mock.Authenticate(nil, request); got != anonymous {
		t.Errorf("without a session cookie: got %+v, want anonymous", got)
	}
	request.AddCookie(&http.Cookie{Name: SessionCookieName(), Value: "any"})
	if got, _ := mock.Authenticate(nil, request); got != member {
		t.Errorf("with a session cookie: got %+v, want the member", got)
	}
}
