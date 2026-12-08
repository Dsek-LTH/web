package auth

import "testing"

func TestCookieSecure(t *testing.T) {
	cases := []struct {
		secure, frontend string
		want             bool
	}{
		{"", "https://www.dsek.se", true},
		{"", "http://localhost:5173", false},
		{"true", "http://localhost:5173", true},
		{"false", "https://www.dsek.se", false},
	}
	for _, c := range cases {
		t.Setenv("AUTH_COOKIE_SECURE", c.secure)
		t.Setenv("PUBLIC_FRONTEND_URL", c.frontend)
		if got := cookieSecure(); got != c.want {
			t.Errorf("AUTH_COOKIE_SECURE=%q, PUBLIC_FRONTEND_URL=%q: got %v, want %v",
				c.secure, c.frontend, got, c.want)
		}
	}
}

func TestSessionCookieName(t *testing.T) {
	t.Setenv("AUTH_COOKIE_NAME", "")
	if got := SessionCookieName(); got != "dsek_session" {
		t.Errorf("without AUTH_COOKIE_NAME: got %q, want dsek_session", got)
	}

	t.Setenv("AUTH_COOKIE_NAME", "dsek_session_staging")
	if got := SessionCookieName(); got != "dsek_session_staging" {
		t.Errorf("with AUTH_COOKIE_NAME: got %q, want dsek_session_staging", got)
	}

	// The cookie's name doesn't enter its value: a session encoded under
	// one name decodes under another.
	codec := NewSessionCodec("secret")
	value, err := codec.Encode(SessionData{StudentID: "stil-1"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUTH_COOKIE_NAME", "")
	if session, err := codec.Decode(value); err != nil || session.StudentID != "stil-1" {
		t.Errorf("decode after renaming: got %+v, %v", session, err)
	}
}
