package auth

import (
	"context"

	josejwt "github.com/go-jose/go-jose/v4"
)

// hmacKeySet verifies HS256-signed ID tokens with the client secret as the
// HMAC key, which is how OIDC verifies tokens for a confidential client
// whose provider signs them symmetrically: production's Authentik provider.
// (The dev provider is a public client whose tokens are RS256, checked
// against its JWKS.) go-oidc's RemoteKeySet only does JWKS lookups and
// won't consider HS256, so this is a small oidc.KeySet of our own, the
// extension point go-oidc offers for keys "delivered out-of-band".
type hmacKeySet struct {
	secret []byte
}

func (k hmacKeySet) VerifySignature(_ context.Context, jwt string) ([]byte, error) {
	jws, err := josejwt.ParseSigned(jwt, []josejwt.SignatureAlgorithm{josejwt.HS256})
	if err != nil {
		return nil, err
	}
	return jws.Verify(k.secret)
}
