package auth

import (
	"crypto/sha256"
	"encoding/gob"
	"time"

	"github.com/gorilla/securecookie"
)

// SessionCookieName is the cookie both this API and SvelteKit (forwarding
// it to GET /me) read the session from.
const SessionCookieName = "dsek_session"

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
	return c.sc.Encode(SessionCookieName, data)
}

func (c *SessionCodec) Decode(value string) (SessionData, error) {
	var data SessionData
	err := c.sc.Decode(SessionCookieName, value, &data)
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
