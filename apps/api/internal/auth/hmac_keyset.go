package auth

import (
	"context"
	"slices"

	josejwt "github.com/go-jose/go-jose/v4"
)

// signsWithClientSecret reports whether an issuer advertising these ID
// token signing algorithms signs with the client secret (HS256) rather than
// a key from its JWKS. Authentik advertises only the provider's own
// algorithm: HS256 when the provider has no signing key, RS256 or ES256
// when it has one.
func signsWithClientSecret(advertised []string) bool {
	return len(advertised) > 0 &&
		!slices.ContainsFunc(advertised, func(alg string) bool { return alg != "HS256" })
}

// hmacKeySet verifies HS256-signed ID tokens with the client secret as the
// HMAC key, which is how OIDC verifies tokens for a confidential client
// whose provider signs them symmetrically (an Authentik provider without a
// signing key). go-oidc's RemoteKeySet only does JWKS lookups and won't
// consider HS256, so this is a small oidc.KeySet of our own, the extension
// point go-oidc offers for keys "delivered out-of-band".
type hmacKeySet struct {
	secret []byte
}

func (k hmacKeySet) VerifySignature(_ context.Context, jwt string) ([]byte, error) {
	jws, err := josejwt.ParseSignedCompact(jwt, []josejwt.SignatureAlgorithm{josejwt.HS256})
	if err != nil {
		return nil, err
	}
	return jws.Verify(k.secret)
}
