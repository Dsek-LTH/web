package elections

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// electionRow is the columns the election-with-committee row types share
// (ListOpenElectionsRow, GetElectionByIDRow), like
// internal/committees' committeeRow.
type electionRow struct {
	ID                     pgtype.UUID
	CommitteeID            pgtype.UUID
	MarkdownSv             string
	MarkdownEn             pgtype.Text
	Link                   string
	CreatedAt              pgtype.Timestamptz
	ExpiresAt              pgtype.Timestamptz
	CommitteeNameSv        string
	CommitteeNameEn        pgtype.Text
	CommitteeDarkImageUrl  pgtype.Text
	CommitteeLightImageUrl pgtype.Text
	CommitteeMonoImageUrl  pgtype.Text
}

func toElection(row electionRow, language string) Election {
	markdownEn := dbutil.TextPtr(row.MarkdownEn)
	committeeNameEn := dbutil.TextPtr(row.CommitteeNameEn)
	return Election{
		ID:          dbutil.UUIDStr(row.ID),
		CommitteeID: dbutil.UUIDStr(row.CommitteeID),
		Committee: apitypes.Committee{
			ID:            dbutil.UUIDStr(row.CommitteeID),
			Name:          dbutil.ResolveName(row.CommitteeNameSv, committeeNameEn, language),
			NameSv:        row.CommitteeNameSv,
			NameEn:        committeeNameEn,
			DarkImageURL:  dbutil.TextPtr(row.CommitteeDarkImageUrl),
			LightImageURL: dbutil.TextPtr(row.CommitteeLightImageUrl),
			MonoImageURL:  dbutil.TextPtr(row.CommitteeMonoImageUrl),
		},
		Markdown:   dbutil.ResolveName(row.MarkdownSv, markdownEn, language),
		MarkdownSv: row.MarkdownSv,
		MarkdownEn: markdownEn,
		Link:       row.Link,
		CreatedAt:  row.CreatedAt.Time,
		ExpiresAt:  row.ExpiresAt.Time,
	}
}
