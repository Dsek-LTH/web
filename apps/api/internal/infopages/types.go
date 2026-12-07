// Package infopages serves the section-based pages at /info/{slug} (main
// #1543, "new companies page"): a page is a list of sections (a hero,
// categories, text and image blocks, a footer), each with Swedish and
// English text, edited in place on the page itself. Separate from
// internal/markdown, whose named markdown documents other pages (the cafe,
// committees) still use.
package infopages

import (
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
)

// SectionStyle is how a section is laid out.
type SectionStyle string

var sectionStyles = []string{
	"hero", "category", "image-left", "image-right", "image-center", "text", "footer",
}

func (SectionStyle) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "InfoSectionStyle", sectionStyles...)
}

// InfoSection is one block of a page. The editor works on the raw
// Swedish/English pairs; Heading, Body and ImageAlt are resolved for
// display, falling back to Swedish when there's no English.
type InfoSection struct {
	ID         string       `json:"id"`
	Style      SectionStyle `json:"style"                doc:"How the section is laid out."`
	HeadingSv  *string      `json:"headingSv,omitempty"  doc:"Heading in Swedish."`
	HeadingEn  *string      `json:"headingEn,omitempty"  doc:"Heading in English."`
	Heading    *string      `json:"heading,omitempty"    doc:"The heading in the caller's language."`
	BodySv     *string      `json:"bodySv,omitempty"     doc:"Markdown."`
	BodyEn     *string      `json:"bodyEn,omitempty"     doc:"Markdown."`
	Body       *string      `json:"body,omitempty"       doc:"The body in the caller's language, markdown."`
	Image      *string      `json:"image,omitempty"      doc:"Image URL."`
	ImageAltSv *string      `json:"imageAltSv,omitempty" doc:"Alt text in Swedish."`
	ImageAltEn *string      `json:"imageAltEn,omitempty" doc:"Alt text in English."`
	ImageAlt   *string      `json:"imageAlt,omitempty"   doc:"The image's alt text in the caller's language."`
}

// InfoSectionPage is a page with its sections in order.
type InfoSectionPage struct {
	ID        string        `json:"id"`
	Slug      string        `json:"slug"              doc:"The page's own slug; it may also be reached through an alias."`
	Aliases   []string      `json:"aliases"           doc:"Other slugs that lead to this page."`
	TitleSv   string        `json:"titleSv"`
	TitleEn   *string       `json:"titleEn,omitempty"`
	Title     string        `json:"title"             doc:"The title in the caller's language."`
	Version   int32         `json:"version"           doc:"Bumped by every save; send it back with PUT."`
	UpdatedAt time.Time     `json:"updatedAt"`
	Sections  []InfoSection `json:"sections"          doc:"In order."`
	CanEdit   bool          `json:"canEdit"           doc:"Whether the caller may save the page and upload images for it."`
	CanDelete bool          `json:"canDelete"         doc:"Whether the caller may delete the page."`
}

// InfoSectionInput is one section of a save. Empty text is stored as none.
type InfoSectionInput struct {
	ID         string       `json:"id"                   format:"uuid" doc:"The section's id; a new section gets a fresh UUID from the editor."`
	Style      SectionStyle `json:"style"                              doc:"A hero may only be first and a footer only last."`
	HeadingSv  *string      `json:"headingSv,omitempty"                doc:"Heading in Swedish."                                                maxLength:"500"`
	HeadingEn  *string      `json:"headingEn,omitempty"                doc:"Heading in English."                                                maxLength:"500"`
	BodySv     *string      `json:"bodySv,omitempty"                   doc:"Markdown."                                                          maxLength:"50000"`
	BodyEn     *string      `json:"bodyEn,omitempty"                   doc:"Markdown."                                                          maxLength:"50000"`
	Image      *string      `json:"image,omitempty"                    doc:"An http(s) URL or a site path."                                     maxLength:"2048"`
	ImageAltSv *string      `json:"imageAltSv,omitempty"               doc:"Alt text in Swedish."                                               maxLength:"500"`
	ImageAltEn *string      `json:"imageAltEn,omitempty"               doc:"Alt text in English."                                               maxLength:"500"`
}

// InfoSectionPageInput replaces a page and all its sections.
type InfoSectionPageInput struct {
	Version  int32              `json:"version"           minimum:"0" doc:"The version the editor loaded; 409 if the page was saved since."`
	TitleSv  string             `json:"titleSv"                                                                                             maxLength:"255"`
	TitleEn  *string            `json:"titleEn,omitempty"                                                                                   maxLength:"255"`
	Aliases  []string           `json:"aliases"                       doc:"Other slugs that should lead to this page."                                      maxItems:"10"`
	Sections []InfoSectionInput `json:"sections"                      doc:"Every section, in order; sections left out are deleted."                         maxItems:"100"`
}

// InfoSectionPageCreateInput creates a page with an empty hero.
type InfoSectionPageCreateInput struct {
	Name    string  `json:"name"              minLength:"1" maxLength:"100" doc:"The page's slug is made from this."`
	TitleSv string  `json:"titleSv"                         maxLength:"255"`
	TitleEn *string `json:"titleEn,omitempty"               maxLength:"255"`
}
