package committees

import "github.com/dsek-lth/web/apps/api/internal/apitypes"

// Committee/Position/Mandate are aliased from internal/apitypes (see its
// doc comment for why). This package fills in all their fields.
type (
	Committee = apitypes.Committee
	Position  = apitypes.Position
	Mandate   = apitypes.Mandate
	Member    = apitypes.Member
)

// CommitteeMarkdown is a named markdown page (the markdowns table).
// Markdown is the resolved language for display; edit forms read the
// Sv/En pair.
type CommitteeMarkdown struct {
	Markdown   string  `json:"markdown"             doc:"markdownEn or markdownSv, resolved from Accept-Language."`
	MarkdownSv string  `json:"markdownSv"`
	MarkdownEn *string `json:"markdownEn,omitempty"`
}

// CommitteeDetail is the full committee page: the committee itself, its
// positions (each with that position's mandates for CommitteeDetail.Year
// and email aliases), and the about/links markdown content.
type CommitteeDetail struct {
	Committee
	Year          int32             `json:"year"          doc:"The year positions and mandates are shown for."`
	Positions     []PositionDetail  `json:"positions"     doc:"Positions active that year or with mandates that year, in display order."`
	AboutMarkdown CommitteeMarkdown `json:"aboutMarkdown" doc:"The committee page's main text."`
	LinksMarkdown CommitteeMarkdown `json:"linksMarkdown" doc:"The committee page's sidebar links."`
}

// PositionDetail is a single position with its mandates and email aliases
// (Position.EmailAliases) populated. Year is only set in the context of a
// committee detail fetch (GetByShortName) - GetPosition itself returns a
// position's full, unscoped mandate history instead of a single year.
type PositionDetail struct {
	Position
	Year     int32     `json:"year,omitempty" doc:"Only in a committee's positions: the year the mandates are for."`
	Mandates []Mandate `json:"mandates"       doc:"Mandates, each with its member. In a committee, that year's; from GET /positions/{id}, every one."`
}

// CommitteeInput is PUT /committees/{shortName}'s body: the committee's
// own details. Its about text and links are saved separately (see
// UpdateMarkdownInput/UpdateLinksInput).
type CommitteeInput struct {
	NameSv            string  `json:"nameSv"`
	NameEn            *string `json:"nameEn,omitempty"`
	DescriptionSv     *string `json:"descriptionSv,omitempty"`
	DescriptionEn     *string `json:"descriptionEn,omitempty"`
	DarkImageURL      *string `json:"darkImageUrl,omitempty"`
	LightImageURL     *string `json:"lightImageUrl,omitempty"`
	MonoImageURL      *string `json:"monoImageUrl,omitempty"`
	SymbolURL         *string `json:"symbolUrl,omitempty"`
	BannerURL         *string `json:"bannerUrl,omitempty"`
	IsBannerTextLight bool    `json:"isBannerTextLight"       doc:"Whether text over the banner should be light."`
	PreviewURL        *string `json:"previewUrl,omitempty"`
}

type CommitteeMarkdownInput struct {
	MarkdownSv string  `json:"markdownSv"`
	MarkdownEn *string `json:"markdownEn,omitempty"`
}

// PositionInput is PUT /positions/{id}'s body: every editable field,
// including the active and board-member flags.
type PositionInput struct {
	NameSv            string  `json:"nameSv"`
	NameEn            *string `json:"nameEn,omitempty"`
	Email             *string `json:"email,omitempty"`
	DescriptionSv     *string `json:"descriptionSv,omitempty"`
	DescriptionEn     *string `json:"descriptionEn,omitempty"`
	LongDescriptionSv *string `json:"longDescriptionSv,omitempty" doc:"Markdown shown in an expandable section below the description. Unset clears it."`
	LongDescriptionEn *string `json:"longDescriptionEn,omitempty" doc:"English longDescriptionSv."`
	Active            bool    `json:"active"                      doc:"Inactive positions are kept for history but no longer filled."`
	BoardMember       bool    `json:"boardMember"                 doc:"Whether the position is on the board."`
}

// MandatesInput adds a mandate for each of several members at once.
type MandatesInput struct {
	MemberIDs []string `json:"memberIds" doc:"Member ids (UUIDs); one mandate is created per member."`
	StartDate string   `json:"startDate" doc:"First day, YYYY-MM-DD."`
	EndDate   string   `json:"endDate"   doc:"Last day, YYYY-MM-DD."`
}

type MandateDatesInput struct {
	StartDate string `json:"startDate" doc:"First day, YYYY-MM-DD."`
	EndDate   string `json:"endDate"   doc:"Last day, YYYY-MM-DD."`
}

// BoardPosition is an active board position with its current holder
// (Member nil means vacant), for GET /board (see Service.ListBoard).
type BoardPosition struct {
	Position Position `json:"position"`
	Member   *Member  `json:"member,omitempty" doc:"The current holder. Omitted when vacant."`
}
