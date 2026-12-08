package auth

import "testing"

func TestSafeReturnTo(t *testing.T) {
	for input, want := range map[string]string{
		"":                   "/",
		"/":                  "/",
		"/news?page=2":       "/news?page=2",
		"@evil.example/":     "/",
		".evil.example/":     "/",
		"evil.example":       "/",
		"//evil.example/":    "/",
		"/\\evil.example/":   "/",
		"https://evil.test/": "/",
	} {
		if got := safeReturnTo(input); got != want {
			t.Errorf("safeReturnTo(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSignsWithClientSecret(t *testing.T) {
	tests := []struct {
		name       string
		advertised []string
		want       bool
	}{
		{"provider without a signing key", []string{"HS256"}, true},
		{"provider with an RSA key", []string{"RS256"}, false},
		{"provider with an EC key", []string{"ES256"}, false},
		{"both advertised", []string{"HS256", "RS256"}, false},
		{"nothing advertised", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := signsWithClientSecret(tc.advertised); got != tc.want {
				t.Errorf("signsWithClientSecret(%v) = %v, want %v", tc.advertised, got, tc.want)
			}
		})
	}
}
