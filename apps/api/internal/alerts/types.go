package alerts

import (
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
)

// Alert is a site-wide banner message. It carries both the Sv/En pair (for
// the admin form) and the resolved Message (for display). ClosedByMe
// replaces the list of who dismissed it, which clients shouldn't see.
type Alert struct {
	ID         string    `json:"id"`
	Severity   Severity  `json:"severity"`
	Message    string    `json:"message"    doc:"messageEn or messageSv, resolved from Accept-Language."`
	MessageSv  string    `json:"messageSv"`
	MessageEn  string    `json:"messageEn"`
	CreatedAt  time.Time `json:"createdAt"`
	ClosedByMe bool      `json:"closedByMe" doc:"Whether the signed-in member has dismissed it. Always false when anonymous."`
}

// AlertInput is the admin create body. Severity is one of info, success,
// warning or error.
type AlertInput struct {
	Severity  Severity `json:"severity"`
	MessageSv string   `json:"messageSv"`
	MessageEn string   `json:"messageEn"`
}

// Severity picks the alert's color and icon.
type Severity string

func (Severity) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(r, "AlertSeverity", "info", "success", "warning", "error")
}
