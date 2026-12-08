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
