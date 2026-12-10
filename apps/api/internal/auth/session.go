package auth

import (
	"crypto/sha256"
	"encoding/gob"
	"os"
	"time"

	"github.com/gorilla/securecookie"
)

// SessionCookieName is the cookie both this API and SvelteKit (forwarding
// it to GET /me) read the session from: AUTH_COOKIE_NAME, or dsek_session.
// Production's cookie is set for dsek.se, so browsers also send it to
// staging and the PR previews, which sit under that domain too; each of
// those needs a name of its own, or a browser logged in to two of them
// sends both sessions under one name.
func SessionCookieName() string {
	if name := os.Getenv("AUTH_COOKIE_NAME"); name != "" {
		return name
	}
	return "dsek_session"
}

// sessionMACName is the name securecookie binds into each session value's
// MAC. It stays the same whatever the cookie is called, so renaming the
// cookie doesn't change how its value is encoded.
const sessionMACName = "dsek_session"

// SessionData is what the session cookie carries, encrypted and signed by
// SessionCodec so the browser can neither read nor change it. There's no
// server-side session store: everything needed to resolve an Identity or
// refresh the access token is in the cookie.
type SessionData struct {
	StudentID    string
	GroupList    []string
	RefreshToken string
	ExpiresAt    time.Time
}

func init() {
	gob.Register(SessionData{})
}

// SessionCodec encodes/decodes SessionData into the session cookie's value.
type SessionCodec struct {
	sc *securecookie.SecureCookie
}

// NewSessionCodec derives the hash and block keys from secret
// (AUTH_SECRET) with SHA-256, so sessions survive a restart. The cookie's
// signature carries securecookie's default 30-day MaxAge as a hard cap,
// however long the refresh token is valid.
func NewSessionCodec(secret string) *SessionCodec {
	hashKey := sha256.Sum256([]byte(secret + ":session-hash"))
	blockKey := sha256.Sum256([]byte(secret + ":session-block"))
	return &SessionCodec{sc: securecookie.New(hashKey[:], blockKey[:])}
}

func (c *SessionCodec) Encode(data SessionData) (string, error) {
	return c.sc.Encode(sessionMACName, data)
}

func (c *SessionCodec) Decode(value string) (SessionData, error) {
	var data SessionData
	err := c.sc.Decode(sessionMACName, value, &data)
	return data, err
}

// encodeNamed/decodeNamed reuse the same keys for cookies other than the
// session cookie (see oauthStateData in oidc.go) - securecookie binds the
// name into the MAC, so a different cookie name is enough to keep these
// independent despite sharing keys.
func (c *SessionCodec) encodeNamed(name string, v any) (string, error) {
	return c.sc.Encode(name, v)
}

func (c *SessionCodec) decodeNamed(name, value string, v any) error {
	return c.sc.Decode(name, value, v)
}
