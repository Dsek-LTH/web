// Package slug makes URL slugs, for internal/articles, internal/events and
// others: slugify, then append a count on collision. It makes the same
// slugs as the frontend's src/lib/utils/slugify.ts.
package slug

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const defaultSlugMaxLength = 50

var (
	quotesPattern     = regexp.MustCompile(`['"]+`)
	nonAlnumPattern   = regexp.MustCompile(`(?i)[^a-z0-9]+`)
	hyphensPattern    = regexp.MustCompile(`-+`)
	edgeHyphenPattern = regexp.MustCompile(`^-+|-+$`)
)

// Slugify NFKD-normalizes s, strips diacritics and quotes, collapses
// everything else into hyphens, truncates, then trims stray edge hyphens
// left by truncation.
func Slugify(s string) string {
	return slugifyMax(s, defaultSlugMaxLength)
}

// WithYear is the slug of s with "-<year>" appended
// (not twice if it already ends with it), 50 characters in all.
func WithYear(s string, year int) string {
	suffix := fmt.Sprintf("-%d", year)
	base := slugifyMax(s, defaultSlugMaxLength-len(suffix))
	if strings.HasSuffix(base, suffix) {
		return base
	}
	return base + suffix
}

func slugifyMax(text string, maxLength int) string {
	text = strings.TrimSpace(text)
	text = norm.NFKD.String(text)
	text = stripMarks(text)
	text = quotesPattern.ReplaceAllString(text, "")
	text = nonAlnumPattern.ReplaceAllString(text, "-")
	text = hyphensPattern.ReplaceAllString(text, "-")
	if len(text) > maxLength {
		text = text[:maxLength]
	}
	text = edgeHyphenPattern.ReplaceAllString(text, "")
	return strings.ToLower(text)
}

func stripMarks(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// SlugWithCount appends a count to a slug, for when the plain slug is
// taken.
func SlugWithCount(slug string, count int) string {
	if count > 0 {
		return fmt.Sprintf("%s-%d", slug, count+1)
	}
	return slug
}
