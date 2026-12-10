// Package auth is the authorization boundary for this API: an Identity
// resolved per-request, carried in context, and checked against policy
// strings (see internal/apinames). RealAuthenticator (real.go) resolves
// the Identity from the session cookie; MockAuthenticator (mock.go), for
// local development only, stands in for it behind the same interface.
package auth

import (
	"context"
	"errors"
	"net/http"
)

// Identity is who a request is acting as: a member id, their student id,
// the policy strings they hold, and the roles those policies were granted
// through (see DerivedRoles). GET /me returns the roles too, for the few
// UI decisions made on a role rather than a policy.
type Identity struct {
	MemberID  string
	StudentID string
	Policies  []string
	Roles     []string
}

func (i *Identity) Has(policy string) bool {
	for _, p := range i.Policies {
		if p == policy {
			return true
		}
	}
	return false
}

var (
	// ErrUnauthenticated means the request has no identity at all.
	ErrUnauthenticated = errors.New("auth: unauthenticated")
	// ErrForbidden means there's an identity, but it lacks the required policy.
	ErrForbidden = errors.New("auth: forbidden")
)

type ctxKey struct{}

func withIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the request's Identity, as attached by Middleware.
// ContextWithIdentity is withIdentity for other packages' tests, which
// need an acting identity without going through Middleware.
func ContextWithIdentity(ctx context.Context, id *Identity) context.Context {
	return withIdentity(ctx, id)
}

func FromContext(ctx context.Context) (*Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(*Identity)
	return id, ok
}

// Require returns ErrUnauthenticated if ctx has no Identity, or
// ErrForbidden if it has one that lacks policy. internal/api answers these
// with 401 and 403.
func Require(ctx context.Context, policy string) error {
	id, ok := FromContext(ctx)
	if !ok {
		return ErrUnauthenticated
	}
	if !id.Has(policy) {
		return ErrForbidden
	}
	return nil
}

// Authenticator resolves a request to an Identity. It gets w so it can
// re-issue the session cookie, as RealAuthenticator does after refreshing
// an expired session. A request without a session is an anonymous
// Identity, not an error; Authenticate only errors for a request that
// can't be resolved at all.
type Authenticator interface {
	Authenticate(w http.ResponseWriter, r *http.Request) (*Identity, error)
}

// Middleware resolves an Identity for every request via a and attaches it
// to the request context.
func Middleware(a Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := a.Authenticate(w, r)
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(withIdentity(r.Context(), id)))
		})
	}
}
