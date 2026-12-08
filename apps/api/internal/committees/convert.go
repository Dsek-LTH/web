package committees

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// committeeRow is the columns every committee row type shares
// (ListCommitteesWithCountsRow, GetCommitteeByShortNameRow, db.Committee,
// ...). sqlc generates a struct per query even when the columns are the
// same, so callers copy their row into this one and convert it with
// toCommittee, which resolves Name/Description in one place.
type committeeRow struct {
	ID            pgtype.UUID
	NameSv        string
	NameEn        pgtype.Text
	ShortName     pgtype.Text
	DescriptionSv pgtype.Text
	DescriptionEn pgtype.Text
	DarkImageUrl  pgtype.Text
	LightImageUrl pgtype.Text
	MonoImageUrl  pgtype.Text
	SymbolUrl     pgtype.Text
	BannerUrl     pgtype.Text
	// IsBannerTextLight is a pointer (the column is NOT NULL) so a
	// query that doesn't select it, like GetPosition's, leaves it out
	// instead of reporting false.
	IsBannerTextLight *bool
	PreviewUrl        pgtype.Text
	// MandateCount/MemberCount are nil for row types that don't count
	// them (e.g. db.Committee, UpdateCommittee's result).
	MandateCount *int64
	MemberCount  *int64
}

func toCommittee(row committeeRow, language string) Committee {
	nameEn := dbutil.TextPtr(row.NameEn)
	return Committee{
		ID:        dbutil.UUIDStr(row.ID),
		Name:      dbutil.ResolveName(row.NameSv, nameEn, language),
		NameSv:    row.NameSv,
		NameEn:    nameEn,
		ShortName: dbutil.TextPtr(row.ShortName),
		SymbolURL: dbutil.TextPtr(row.SymbolUrl),
		Description: dbutil.ResolveNullableName(
			row.DescriptionSv,
			row.DescriptionEn,
			language,
		),
		DescriptionSv:     dbutil.TextPtr(row.DescriptionSv),
		DescriptionEn:     dbutil.TextPtr(row.DescriptionEn),
		DarkImageURL:      dbutil.TextPtr(row.DarkImageUrl),
		LightImageURL:     dbutil.TextPtr(row.LightImageUrl),
		MonoImageURL:      dbutil.TextPtr(row.MonoImageUrl),
		BannerURL:         dbutil.TextPtr(row.BannerUrl),
		IsBannerTextLight: row.IsBannerTextLight,
		PreviewURL:        dbutil.TextPtr(row.PreviewUrl),
		MandateCount:      row.MandateCount,
		MemberCount:       row.MemberCount,
	}
}

// positionRow is the columns every position row type shares
// (ListPositionsRow, GetPositionRow, UpdatePositionRow, ...), like
// committeeRow. The caller fills in Committee and EmailAliases where it
// fetched them.
type positionRow struct {
	ID            string
	NameSv        string
	NameEn        pgtype.Text
	CommitteeID   pgtype.UUID
	Email         pgtype.Text
	Active        bool
	BoardMember   bool
	DescriptionSv pgtype.Text
	DescriptionEn pgtype.Text
	// LongDescriptionSv/En are only read by the queries for a single
	// position or the position list; zero (NULL) elsewhere.
	LongDescriptionSv pgtype.Text
	LongDescriptionEn pgtype.Text
	StartMonth        int32
	EndMonth          int32
}

func toPosition(row positionRow, language string) Position {
	nameEn := dbutil.TextPtr(row.NameEn)
	return Position{
		ID:            row.ID,
		Name:          dbutil.ResolveName(row.NameSv, nameEn, language),
		NameSv:        row.NameSv,
		NameEn:        nameEn,
		CommitteeID:   dbutil.UUIDStrPtr(row.CommitteeID),
		Email:         dbutil.TextPtr(row.Email),
		Active:        &row.Active,
		BoardMember:   &row.BoardMember,
		Description:   dbutil.ResolveNullableName(row.DescriptionSv, row.DescriptionEn, language),
		DescriptionSv: dbutil.TextPtr(row.DescriptionSv),
		DescriptionEn: dbutil.TextPtr(row.DescriptionEn),
		LongDescription: dbutil.ResolveNullableName(
			row.LongDescriptionSv, row.LongDescriptionEn, language,
		),
		LongDescriptionSv: dbutil.TextPtr(row.LongDescriptionSv),
		LongDescriptionEn: dbutil.TextPtr(row.LongDescriptionEn),
		StartMonth:        &row.StartMonth,
		EndMonth:          &row.EndMonth,
	}
}
