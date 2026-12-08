// Package committees is committees, their positions and the mandates
// members hold for them, plus the board page (ListBoard).
package committees

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
)

var (
	ErrNotFound     = errors.New("committees: not found")
	ErrInvalidInput = errors.New("committees: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

type Service struct {
	dbtx      db.DBTX
	queries   *db.Queries
	nollning  *nollning.Service
	sanitizer *sanitize.Policy
}

// nollning tells which committee's positions to hide from viewers
// without apinames.MemberSeeStaben.
func NewService(dbtx db.DBTX, nollningSvc *nollning.Service) *Service {
	return &Service{
		dbtx:      dbtx,
		queries:   db.New(dbtx),
		nollning:  nollningSvc,
		sanitizer: sanitize.UGC(),
	}
}

func (s *Service) ListCommittees(ctx context.Context) ([]Committee, error) {
	rows, err := s.queries.ListCommitteesWithCounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list committees: %w", err)
	}
	language := locale.FromContext(ctx)
	committees := make([]Committee, len(rows))
	for i, row := range rows {
		mandateCount, memberCount := row.MandateCount, row.MemberCount
		committees[i] = toCommittee(committeeRow{
			ID:                row.ID,
			NameSv:            row.NameSv,
			NameEn:            row.NameEn,
			ShortName:         row.ShortName,
			DescriptionSv:     row.DescriptionSv,
			DescriptionEn:     row.DescriptionEn,
			DarkImageUrl:      row.DarkImageUrl,
			LightImageUrl:     row.LightImageUrl,
			MonoImageUrl:      row.MonoImageUrl,
			SymbolUrl:         row.SymbolUrl,
			BannerUrl:         row.BannerUrl,
			IsBannerTextLight: &row.IsBannerTextLight,
			PreviewUrl:        row.PreviewUrl,
			MandateCount:      &mandateCount,
			MemberCount:       &memberCount,
		}, language)
	}
	return committees, nil
}

// GetByShortName fetches a committee's full detail: positions active-or-
// with-mandates-in-year (server-side pre-sorted per the hand-curated
// ordering table), each with that year's mandates and email aliases, plus
// about/links markdown.
func (s *Service) GetByShortName(
	ctx context.Context,
	shortName string,
	year int32,
) (*CommitteeDetail, error) {
	row, err := s.queries.GetCommitteeForYear(ctx, db.GetCommitteeForYearParams{
		ShortName: dbutil.ToText(&shortName),
		Year:      year,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get committee: %w", err)
	}
	language := locale.FromContext(ctx)

	positionRows, err := s.queries.ListPositions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list positions: %w", err)
	}

	positions := make([]PositionDetail, 0, len(positionRows))
	for _, position := range positionRows {
		if !position.CommitteeID.Valid ||
			dbutil.UUIDStr(position.CommitteeID) != dbutil.UUIDStr(row.ID) {
			continue
		}
		mandates, err := s.mandatesForPosition(ctx, position.ID, year)
		if err != nil {
			return nil, err
		}
		if !position.Active && len(mandates) == 0 {
			continue
		}
		aliases, err := s.emailAliasesForPosition(ctx, position.ID)
		if err != nil {
			return nil, err
		}
		position := toPosition(positionRow{
			ID:                position.ID,
			NameSv:            position.NameSv,
			NameEn:            position.NameEn,
			CommitteeID:       position.CommitteeID,
			Email:             position.Email,
			Active:            position.Active,
			BoardMember:       position.BoardMember,
			DescriptionSv:     position.DescriptionSv,
			DescriptionEn:     position.DescriptionEn,
			LongDescriptionSv: position.LongDescriptionSv,
			LongDescriptionEn: position.LongDescriptionEn,
			StartMonth:        position.StartMonth,
			EndMonth:          position.EndMonth,
		}, language)
		position.EmailAliases = aliases
		positions = append(positions, PositionDetail{
			Position: position,
			Year:     year,
			Mandates: mandates,
		})
	}
	shortNameStr := dbutil.StringOr(dbutil.TextPtr(row.ShortName), shortName)
	SortCommitteePositions(positions, shortNameStr, func(p PositionDetail) string { return p.ID })

	about, err := s.markdown(ctx, shortNameStr)
	if err != nil {
		return nil, err
	}
	links, err := s.markdown(ctx, shortNameStr+"_links")
	if err != nil {
		return nil, err
	}

	mandateCount, memberCount := row.MandateCount, row.MemberCount
	return &CommitteeDetail{
		Committee: toCommittee(committeeRow{
			ID:                row.ID,
			NameSv:            row.NameSv,
			NameEn:            row.NameEn,
			ShortName:         row.ShortName,
			DescriptionSv:     row.DescriptionSv,
			DescriptionEn:     row.DescriptionEn,
			DarkImageUrl:      row.DarkImageUrl,
			LightImageUrl:     row.LightImageUrl,
			MonoImageUrl:      row.MonoImageUrl,
			SymbolUrl:         row.SymbolUrl,
			BannerUrl:         row.BannerUrl,
			IsBannerTextLight: &row.IsBannerTextLight,
			PreviewUrl:        row.PreviewUrl,
			MandateCount:      &mandateCount,
			MemberCount:       &memberCount,
		}, language),
		Year:          year,
		Positions:     positions,
		AboutMarkdown: about,
		LinksMarkdown: links,
	}, nil
}

func (s *Service) markdown(ctx context.Context, name string) (CommitteeMarkdown, error) {
	row, err := s.queries.GetMarkdown(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CommitteeMarkdown{}, nil
		}
		return CommitteeMarkdown{}, fmt.Errorf("get markdown %q: %w", name, err)
	}
	markdownEn := dbutil.TextPtr(row.MarkdownEn)
	return CommitteeMarkdown{
		Markdown:   dbutil.ResolveName(row.MarkdownSv, markdownEn, locale.FromContext(ctx)),
		MarkdownSv: row.MarkdownSv,
		MarkdownEn: markdownEn,
	}, nil
}

func (s *Service) UpdateCommittee(
	ctx context.Context,
	shortName string,
	input CommitteeInput,
) (*Committee, error) {
	if err := auth.Require(ctx, apinames.CommitteeUpdate); err != nil {
		return nil, err
	}
	row, err := s.queries.UpdateCommittee(ctx, db.UpdateCommitteeParams{
		ShortName:         dbutil.ToText(&shortName),
		NameSv:            input.NameSv,
		NameEn:            dbutil.ToText(input.NameEn),
		DescriptionSv:     dbutil.ToText(input.DescriptionSv),
		DescriptionEn:     dbutil.ToText(input.DescriptionEn),
		DarkImageUrl:      dbutil.ToText(input.DarkImageURL),
		LightImageUrl:     dbutil.ToText(input.LightImageURL),
		MonoImageUrl:      dbutil.ToText(input.MonoImageURL),
		SymbolUrl:         dbutil.ToText(input.SymbolURL),
		BannerUrl:         dbutil.ToText(input.BannerURL),
		IsBannerTextLight: input.IsBannerTextLight,
		PreviewUrl:        dbutil.ToText(input.PreviewURL),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update committee: %w", err)
	}
	committee := toCommittee(committeeRow{
		ID:                row.ID,
		NameSv:            row.NameSv,
		NameEn:            row.NameEn,
		ShortName:         row.ShortName,
		DescriptionSv:     row.DescriptionSv,
		DescriptionEn:     row.DescriptionEn,
		DarkImageUrl:      row.DarkImageUrl,
		LightImageUrl:     row.LightImageUrl,
		MonoImageUrl:      row.MonoImageUrl,
		SymbolUrl:         row.SymbolUrl,
		BannerUrl:         row.BannerUrl,
		IsBannerTextLight: &row.IsBannerTextLight,
		PreviewUrl:        row.PreviewUrl,
	}, locale.FromContext(ctx))
	return &committee, nil
}

func (s *Service) UpdateCommitteeMarkdown(
	ctx context.Context,
	shortName string,
	in CommitteeMarkdownInput,
) (*CommitteeMarkdown, error) {
	return s.upsertMarkdown(ctx, shortName, in)
}

func (s *Service) UpdateCommitteeLinks(
	ctx context.Context,
	shortName string,
	in CommitteeMarkdownInput,
) (*CommitteeMarkdown, error) {
	return s.upsertMarkdown(ctx, shortName+"_links", in)
}

func (s *Service) upsertMarkdown(
	ctx context.Context,
	name string,
	in CommitteeMarkdownInput,
) (*CommitteeMarkdown, error) {
	if err := auth.Require(ctx, apinames.CommitteeUpdate); err != nil {
		return nil, err
	}
	row, err := s.queries.UpsertMarkdown(ctx, db.UpsertMarkdownParams{
		Name: name,
		// Rendered with {@html}, so sanitized like every other markdown.
		MarkdownSv: s.sanitizer.Sanitize(in.MarkdownSv),
		MarkdownEn: dbutil.ToText(s.sanitizer.SanitizePtr(in.MarkdownEn)),
	})
	if err != nil {
		return nil, fmt.Errorf("upsert markdown %q: %w", name, err)
	}
	markdownEn := dbutil.TextPtr(row.MarkdownEn)
	return &CommitteeMarkdown{
		Markdown:   dbutil.ResolveName(row.MarkdownSv, markdownEn, locale.FromContext(ctx)),
		MarkdownSv: row.MarkdownSv,
		MarkdownEn: markdownEn,
	}, nil
}

func (s *Service) ListPositions(ctx context.Context) ([]Position, error) {
	rows, err := s.queries.ListPositions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list positions: %w", err)
	}
	language := locale.FromContext(ctx)
	positions := make([]Position, len(rows))
	for i, row := range rows {
		positions[i] = toPosition(positionRow{
			ID:                row.ID,
			NameSv:            row.NameSv,
			NameEn:            row.NameEn,
			CommitteeID:       row.CommitteeID,
			Email:             row.Email,
			Active:            row.Active,
			BoardMember:       row.BoardMember,
			DescriptionSv:     row.DescriptionSv,
			DescriptionEn:     row.DescriptionEn,
			LongDescriptionSv: row.LongDescriptionSv,
			LongDescriptionEn: row.LongDescriptionEn,
			StartMonth:        row.StartMonth,
			EndMonth:          row.EndMonth,
		}, language)
		if row.CommitteeID.Valid {
			c := toCommittee(committeeRow{
				ID:        row.CommitteeID,
				NameSv:    row.CommitteeNameSv.String,
				NameEn:    row.CommitteeNameEn,
				ShortName: row.CommitteeShortName,
			}, language)
			positions[i].Committee = &c
		}
	}
	return positions, nil
}

// ListBoard returns every active board position with its current holder,
// in the board's display order (ordering.go), for GET /board.
//
// A position of the current nollning season's organizing committee is
// left out unless the caller holds apinames.MemberSeeStaben. Outside a
// season everyone has that policy (see
// internal/nollning.InjectStabenPolicy), so nothing is left out then.
func (s *Service) ListBoard(ctx context.Context) ([]BoardPosition, error) {
	rows, err := s.queries.ListBoard(ctx)
	if err != nil {
		return nil, fmt.Errorf("list board: %w", err)
	}

	season, err := s.nollning.Current(ctx)
	if err != nil {
		return nil, fmt.Errorf("get current nollning season: %w", err)
	}
	var organizingCommitteeID *string
	if season != nil {
		organizingCommitteeID = season.OrganizingCommitteeID
	}
	canSeeStaben := false
	if identity, ok := auth.FromContext(ctx); ok {
		canSeeStaben = identity.Has(apinames.MemberSeeStaben)
	}

	language := locale.FromContext(ctx)
	positions := make([]BoardPosition, 0, len(rows))
	for _, row := range rows {
		position := toPosition(positionRow{
			ID:            row.ID,
			NameSv:        row.NameSv,
			NameEn:        row.NameEn,
			CommitteeID:   row.CommitteeID,
			Email:         row.Email,
			Active:        row.Active,
			BoardMember:   row.BoardMember,
			DescriptionSv: row.DescriptionSv,
			DescriptionEn: row.DescriptionEn,
			StartMonth:    row.StartMonth,
			EndMonth:      row.EndMonth,
		}, language)

		if !canSeeStaben && organizingCommitteeID != nil &&
			position.CommitteeID != nil && *position.CommitteeID == *organizingCommitteeID {
			continue
		}

		boardPosition := BoardPosition{Position: position}
		if row.MemberID.Valid {
			boardPosition.Member = &Member{
				ID:             dbutil.UUIDStr(row.MemberID),
				StudentID:      dbutil.TextPtr(row.StudentID),
				FirstName:      dbutil.TextPtr(row.FirstName),
				LastName:       dbutil.TextPtr(row.LastName),
				Nickname:       dbutil.TextPtr(row.Nickname),
				PicturePath:    dbutil.TextPtr(row.PicturePath),
				ClassYear:      dbutil.Int4Ptr(row.ClassYear),
				ClassProgramme: dbutil.TextPtr(row.ClassProgramme),
			}
		}
		positions = append(positions, boardPosition)
	}

	SortBoardPositions(positions, func(bp BoardPosition) string { return bp.Position.ID })
	return positions, nil
}

// GetPosition returns a position's full (unscoped, not year-filtered)
// mandate history - the position detail page groups it client-side by
// year for historical study-year statistics, unlike the committee detail
// page's single-year view (GetByShortName). Staben's mandates are left out
// for callers who may not see staben (nollning.StabenView), here and on
// the committee page.
func (s *Service) GetPosition(ctx context.Context, id string) (*PositionDetail, error) {
	row, err := s.queries.GetPosition(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get position: %w", err)
	}
	language := locale.FromContext(ctx)

	mandateRows, err := s.queries.ListAllMandatesForPosition(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list mandates for position: %w", err)
	}
	staben := nollning.StabenViewFor(ctx)
	mandates := make([]Mandate, 0, len(mandateRows))
	for _, mandateRow := range mandateRows {
		if staben.HidesMandate(id, dbutil.UUIDStr(mandateRow.MemberID)) {
			continue
		}
		mandates = append(mandates, Mandate{
			ID:        dbutil.UUIDStr(mandateRow.ID),
			StartDate: dbutil.DatePtr(mandateRow.StartDate),
			EndDate:   dbutil.DatePtr(mandateRow.EndDate),
			Member: &Member{
				ID:             dbutil.UUIDStr(mandateRow.MemberID),
				StudentID:      dbutil.TextPtr(mandateRow.StudentID),
				FirstName:      dbutil.TextPtr(mandateRow.FirstName),
				Nickname:       dbutil.TextPtr(mandateRow.Nickname),
				LastName:       dbutil.TextPtr(mandateRow.LastName),
				PicturePath:    dbutil.TextPtr(mandateRow.PicturePath),
				ClassYear:      dbutil.Int4Ptr(mandateRow.ClassYear),
				ClassProgramme: dbutil.TextPtr(mandateRow.ClassProgramme),
			},
		})
	}

	aliases, err := s.emailAliasesForPosition(ctx, id)
	if err != nil {
		return nil, err
	}

	var committee *Committee
	if row.CommitteeID.Valid {
		// GetPosition's query joins only the committee's name and short
		// name; toCommittee leaves out the zero-valued rest.
		c := toCommittee(committeeRow{
			ID:        row.CommitteeID,
			NameSv:    row.CommitteeNameSv.String,
			NameEn:    row.CommitteeNameEn,
			ShortName: row.CommitteeShortName,
		}, language)
		committee = &c
	}

	position := toPosition(positionRow{
		ID:                row.ID,
		NameSv:            row.NameSv,
		NameEn:            row.NameEn,
		CommitteeID:       row.CommitteeID,
		Email:             row.Email,
		Active:            row.Active,
		BoardMember:       row.BoardMember,
		DescriptionSv:     row.DescriptionSv,
		DescriptionEn:     row.DescriptionEn,
		LongDescriptionSv: row.LongDescriptionSv,
		LongDescriptionEn: row.LongDescriptionEn,
		StartMonth:        row.StartMonth,
		EndMonth:          row.EndMonth,
	}, language)
	position.Committee = committee
	position.EmailAliases = aliases

	return &PositionDetail{
		Position: position,
		Mandates: mandates,
	}, nil
}

func (s *Service) UpdatePosition(
	ctx context.Context,
	id string,
	input PositionInput,
) (*Position, error) {
	if err := auth.Require(ctx, apinames.PositionUpdate); err != nil {
		return nil, err
	}
	row, err := s.queries.UpdatePosition(ctx, db.UpdatePositionParams{
		ID:     id,
		NameSv: input.NameSv,
		NameEn: dbutil.ToText(input.NameEn),
		Email:  dbutil.ToText(input.Email),
		// Position descriptions may contain HTML (they're rendered
		// through MarkdownBody), so they're sanitized.
		DescriptionSv: dbutil.ToText(s.sanitizePtr(input.DescriptionSv)),
		DescriptionEn: dbutil.ToText(s.sanitizePtr(input.DescriptionEn)),
		// Shown as markdown in an expandable section.
		LongDescriptionSv: dbutil.ToText(s.sanitizePtr(input.LongDescriptionSv)),
		LongDescriptionEn: dbutil.ToText(s.sanitizePtr(input.LongDescriptionEn)),
		Active:            input.Active,
		BoardMember:       input.BoardMember,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update position: %w", err)
	}
	position := toPosition(positionRow{
		ID:                row.ID,
		NameSv:            row.NameSv,
		NameEn:            row.NameEn,
		CommitteeID:       row.CommitteeID,
		Email:             row.Email,
		Active:            row.Active,
		BoardMember:       row.BoardMember,
		DescriptionSv:     row.DescriptionSv,
		DescriptionEn:     row.DescriptionEn,
		LongDescriptionSv: row.LongDescriptionSv,
		LongDescriptionEn: row.LongDescriptionEn,
		StartMonth:        row.StartMonth,
		EndMonth:          row.EndMonth,
	}, locale.FromContext(ctx))
	return &position, nil
}

func (s *Service) mandatesForPosition(
	ctx context.Context,
	positionID string,
	year int32,
) ([]Mandate, error) {
	rows, err := s.queries.ListMandatesForPosition(ctx, db.ListMandatesForPositionParams{
		PositionID: positionID,
		Year:       year,
	})
	if err != nil {
		return nil, fmt.Errorf("list mandates for position: %w", err)
	}
	staben := nollning.StabenViewFor(ctx)
	mandates := make([]Mandate, 0, len(rows))
	for _, row := range rows {
		if staben.HidesMandate(positionID, dbutil.UUIDStr(row.MemberID)) {
			continue
		}
		mandates = append(mandates, Mandate{
			ID:        dbutil.UUIDStr(row.ID),
			StartDate: dbutil.DatePtr(row.StartDate),
			EndDate:   dbutil.DatePtr(row.EndDate),
			Member: &Member{
				ID:          dbutil.UUIDStr(row.MemberID),
				StudentID:   dbutil.TextPtr(row.StudentID),
				FirstName:   dbutil.TextPtr(row.FirstName),
				Nickname:    dbutil.TextPtr(row.Nickname),
				LastName:    dbutil.TextPtr(row.LastName),
				PicturePath: dbutil.TextPtr(row.PicturePath),
			},
		})
	}
	return mandates, nil
}

func (s *Service) emailAliasesForPosition(
	ctx context.Context,
	positionID string,
) ([]string, error) {
	rows, err := s.queries.ListEmailAliasesForPosition(ctx, positionID)
	if err != nil {
		return nil, fmt.Errorf("list email aliases: %w", err)
	}
	aliases := make([]string, len(rows))
	for i, r := range rows {
		aliases[i] = r.Email
	}
	return aliases, nil
}

func (s *Service) CreateMandates(
	ctx context.Context,
	positionID string,
	input MandatesInput,
) ([]Mandate, error) {
	if err := auth.Require(ctx, apinames.MandateCreate); err != nil {
		return nil, err
	}
	startDate, endDate, err := mandateDates(input.StartDate, input.EndDate)
	if err != nil {
		return nil, err
	}
	if len(input.MemberIDs) == 0 {
		return nil, invalidf("memberIds is empty")
	}
	memberIDs, err := dbutil.ParseUUIDs(input.MemberIDs)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}
	if _, err := s.queries.GetPosition(ctx, positionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get position: %w", err)
	}

	// All of them or none.
	mandates := make([]Mandate, 0, len(memberIDs))
	err = s.inTx(ctx, func(q *db.Queries) error {
		for _, memberID := range memberIDs {
			row, err := q.CreateMandate(ctx, db.CreateMandateParams{
				MemberID:   memberID,
				PositionID: positionID,
				StartDate:  startDate,
				EndDate:    endDate,
			})
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign_key_violation
					return invalidf("no member with id %s", dbutil.UUIDStr(memberID))
				}
				return fmt.Errorf("create mandate: %w", err)
			}
			mandates = append(mandates, Mandate{
				ID:        dbutil.UUIDStr(row.ID),
				StartDate: dbutil.DatePtr(row.StartDate),
				EndDate:   dbutil.DatePtr(row.EndDate),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return mandates, nil
}

// mandateDates parses a mandate's first and last day; the last must come
// after the first.
func mandateDates(start, end string) (pgtype.Date, pgtype.Date, error) {
	startDate, err := dbutil.ParseDate(start)
	if err != nil {
		return startDate, startDate, invalidf("invalid startDate: %v", err)
	}
	endDate, err := dbutil.ParseDate(end)
	if err != nil {
		return startDate, endDate, invalidf("invalid endDate: %v", err)
	}
	if !endDate.Time.After(startDate.Time) {
		return startDate, endDate, invalidf("endDate must be after startDate")
	}
	return startDate, endDate, nil
}

// inTx runs fn in a transaction when the service has a pool (or is itself
// in one, which nests as a savepoint).
func (s *Service) inTx(ctx context.Context, fn func(q *db.Queries) error) error {
	beginner, ok := s.dbtx.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	})
	if !ok {
		return fn(s.queries)
	}
	return pgx.BeginFunc(ctx, beginner, func(tx pgx.Tx) error {
		return fn(s.queries.WithTx(tx))
	})
}

func (s *Service) UpdateMandate(
	ctx context.Context,
	id string,
	in MandateDatesInput,
) (*Mandate, error) {
	if err := auth.Require(ctx, apinames.MandateUpdate); err != nil {
		return nil, err
	}
	mandateID, err := dbutil.ParseUUID(id)
	if err != nil {
		return nil, invalidf("invalid mandate id: %v", err)
	}
	startDate, endDate, err := mandateDates(in.StartDate, in.EndDate)
	if err != nil {
		return nil, err
	}
	row, err := s.queries.UpdateMandate(ctx, db.UpdateMandateParams{
		ID:        mandateID,
		StartDate: startDate,
		EndDate:   endDate,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update mandate: %w", err)
	}
	return &Mandate{
		ID:        dbutil.UUIDStr(row.ID),
		StartDate: dbutil.DatePtr(row.StartDate),
		EndDate:   dbutil.DatePtr(row.EndDate),
	}, nil
}

func (s *Service) DeleteMandate(ctx context.Context, id string) error {
	if err := auth.Require(ctx, apinames.MandateDelete); err != nil {
		return err
	}
	mandateID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid mandate id: %v", err)
	}
	n, err := s.queries.DeleteMandate(ctx, mandateID)
	if err != nil {
		return fmt.Errorf("delete mandate: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CurrentYear is the default for the ?year= query parameter.
func CurrentYear() int32 {
	return int32(time.Now().Year())
}

func (s *Service) sanitizePtr(p *string) *string {
	if p == nil {
		return nil
	}
	clean := s.sanitizer.Sanitize(*p)
	return &clean
}
