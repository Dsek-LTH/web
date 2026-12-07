package markdown

// InfoPage is a named markdown page (served by /info-pages/{slug}), with
// the Sv/En pair and the resolved Markdown.
type InfoPage struct {
	Name       string  `json:"name"                 doc:"The page's slug."`
	Markdown   string  `json:"markdown"             doc:"markdownEn or markdownSv, resolved from Accept-Language."`
	MarkdownSv string  `json:"markdownSv"`
	MarkdownEn *string `json:"markdownEn,omitempty"`
	// CanEdit is whether the caller may edit the page, from Update's
	// check. The frontend reads this instead of deciding itself.
	CanEdit bool `json:"canEdit" doc:"Whether the caller may edit the page (markdown:update, or a grant for this page)."`
}

type InfoPageInput struct {
	MarkdownSv string  `json:"markdownSv"`
	MarkdownEn *string `json:"markdownEn,omitempty"`
}
