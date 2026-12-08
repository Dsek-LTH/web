package elections

import (
	"time"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
)

// Election is a committee's election announcement. Link points to the
// external form where nominating or voting happens. It carries the
// markdownSv/markdownEn pair and the resolved Markdown, and always its
// committee, which the election card shows.
type Election struct {
	ID          string             `json:"id"`
	CommitteeID string             `json:"committeeId"`
	Committee   apitypes.Committee `json:"committee"            doc:"The committee holding the election."`
	Markdown    string             `json:"markdown"             doc:"markdownEn or markdownSv, resolved from Accept-Language."`
	MarkdownSv  string             `json:"markdownSv"`
	MarkdownEn  *string            `json:"markdownEn,omitempty"`
	Link        string             `json:"link"                 doc:"Where to nominate or vote (an external form)."`
	CreatedAt   time.Time          `json:"createdAt"`
	ExpiresAt   time.Time          `json:"expiresAt"            doc:"When nominations close; the election is hidden from the list after."`
}

// ElectionInput is the create and update body; an update sends every
// field again.
type ElectionInput struct {
	CommitteeID string    `json:"committeeId"`
	MarkdownSv  string    `json:"markdownSv"`
	MarkdownEn  *string   `json:"markdownEn,omitempty"`
	Link        string    `json:"link"                 doc:"Where to nominate or vote (an external form)."`
	ExpiresAt   time.Time `json:"expiresAt"            doc:"When nominations close."`
}
