// Package members is the member directory and profiles, profile pictures
// (picture.go) and birthdays (birthday.go).
package members

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
	"github.com/dsek-lth/web/apps/api/internal/sanitize"
	"github.com/dsek-lth/web/apps/api/internal/storage"
)

var (
	ErrNotFound     = errors.New("members: not found")
	ErrInvalidInput = errors.New("members: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

type Service struct {
	queries       *db.Queries
	sanitizer     *sanitize.Policy
	storage       storage.Backend
	membersBucket string
}

// NewService takes the storage backend and bucket profile pictures live in
// (PUBLIC_BUCKETS_MEMBERS).
func NewService(dbtx db.DBTX, store storage.Backend, membersBucket string) *Service {
	return &Service{
		queries:       db.New(dbtx),
		sanitizer:     sanitize.UGC(),
		storage:       store,
		membersBucket: membersBucket,
	}
}

// requireMember returns the acting identity, or ErrUnauthenticated if the
// caller is anonymous: any signed-in member may browse the directory.
func requireMember(ctx context.Context) (*auth.Identity, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return nil, auth.ErrUnauthenticated
	}
	return identity, nil
}

type ListParams struct {
	ClassYear      *int32
	ClassProgramme *string
	// BirthdayToday lists only visible members whose birthday is today,
	// ignoring the other filters. Needs member:user.
	BirthdayToday bool
}

func (s *Service) List(ctx context.Context, params ListParams) ([]MemberProfile, error) {
	identity, err := requireMember(ctx)
	if err != nil {
		return nil, err
	}
	if params.BirthdayToday {
		return s.listBirthdays(ctx, identity)
	}
	rows, err := s.queries.ListMembers(ctx, db.ListMembersParams{
		ClassYear:      dbutil.ToInt4(params.ClassYear),
		ClassProgramme: dbutil.ToText(params.ClassProgramme),
	})
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	members := make([]MemberProfile, len(rows))
	for i, r := range rows {
		members[i] = MemberProfile{
			ID:             dbutil.UUIDStr(r.ID),
			StudentID:      dbutil.TextPtr(r.StudentID),
			FirstName:      dbutil.TextPtr(r.FirstName),
			Nickname:       dbutil.TextPtr(r.Nickname),
			LastName:       dbutil.TextPtr(r.LastName),
			PicturePath:    dbutil.TextPtr(r.PicturePath),
			ClassProgramme: dbutil.TextPtr(r.ClassProgramme),
			ClassYear:      dbutil.Int4Ptr(r.ClassYear),
		}
	}
	return members, nil
}

func (s *Service) listBirthdays(
	ctx context.Context,
	identity *auth.Identity,
) ([]MemberProfile, error) {
	if !identity.Has(apinames.MemberUser) {
		return []MemberProfile{}, nil
	}
	rows, err := s.queries.ListVisibleMembersWithBirthDate(ctx)
	if err != nil {
		return nil, fmt.Errorf("list birthdays: %w", err)
	}
	now := time.Now()
	members := []MemberProfile{}
	for _, row := range rows {
		if !BirthdayOn(row.BirthDate, now) {
			continue
		}
		members = append(members, MemberProfile{
			ID:            dbutil.UUIDStr(row.ID),
			StudentID:     dbutil.TextPtr(row.StudentID),
			FirstName:     dbutil.TextPtr(row.FirstName),
			Nickname:      dbutil.TextPtr(row.Nickname),
			LastName:      dbutil.TextPtr(row.LastName),
			PicturePath:   dbutil.TextPtr(row.PicturePath),
			Visible:       true,
			BirthDate:     dbutil.DatePtr(row.BirthDate),
			BirthdayToday: true,
		})
	}
	return members, nil
}

// Profile fetches a member's full profile, including mandate history.
// Email is only resolved if the caller is viewing their own profile or
// holds MemberSeeEmail, and the food preference for themselves or
// MemberUpdate. The phadder group
// is for themselves or NollningPhadderGroupsManage, who may change it.
// During a nollning season, a caller without member:see_staben gets
// neither the member's staben mandates nor, while they are in staben,
// their email (see nollning.StabenView).
func (s *Service) Profile(ctx context.Context, studentID string) (*MemberProfile, error) {
	identity, err := requireMember(ctx)
	if err != nil {
		return nil, err
	}

	row, err := s.queries.GetMemberProfile(ctx, dbutil.ToText(&studentID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get member profile: %w", err)
	}

	mandateRows, err := s.queries.ListMandatesForMember(ctx, row.ID)
	if err != nil {
		return nil, fmt.Errorf("list mandates: %w", err)
	}
	language := locale.FromContext(ctx)
	staben := nollning.StabenViewFor(ctx)
	memberID := dbutil.UUIDStr(row.ID)
	isStaben := false
	mandates := make([]Mandate, 0, len(mandateRows))
	for _, mandate := range mandateRows {
		if nollning.IsCurrentStabenMandate(
			mandate.PositionID,
			mandate.StartDate.Time,
			mandate.EndDate.Time,
		) {
			isStaben = true
		}
		if staben.HidesMandate(mandate.PositionID, memberID) {
			continue
		}
		var committee *apitypes.Committee
		if mandate.CommitteeID.Valid {
			committeeNameEn := dbutil.TextPtr(mandate.CommitteeNameEn)
			committee = &apitypes.Committee{
				ID: dbutil.UUIDStr(mandate.CommitteeID),
				Name: dbutil.ResolveName(
					mandate.CommitteeNameSv.String,
					committeeNameEn,
					language,
				),
				NameSv:    mandate.CommitteeNameSv.String,
				NameEn:    committeeNameEn,
				ShortName: dbutil.TextPtr(mandate.CommitteeShortName),
				SymbolURL: dbutil.TextPtr(mandate.CommitteeSymbolUrl),
			}
		}
		var phadderIn *apitypes.MandatePhadderGroup
		if mandate.PhadderGroupID.Valid {
			phadderIn = &apitypes.MandatePhadderGroup{
				ID:       dbutil.UUIDStr(mandate.PhadderGroupID),
				Name:     mandate.PhadderGroupName.String,
				ImageURL: dbutil.TextPtr(mandate.PhadderGroupImageUrl),
			}
		}
		mandates = append(mandates, Mandate{
			PhadderIn: phadderIn,
			ID:        dbutil.UUIDStr(mandate.ID),
			StartDate: dbutil.DatePtr(mandate.StartDate),
			EndDate:   dbutil.DatePtr(mandate.EndDate),
			Position: &apitypes.Position{
				ID: mandate.PositionID,
				Name: dbutil.ResolveName(
					mandate.PositionNameSv,
					dbutil.TextPtr(mandate.PositionNameEn),
					language,
				),
				NameSv:      mandate.PositionNameSv,
				NameEn:      dbutil.TextPtr(mandate.PositionNameEn),
				CommitteeID: dbutil.UUIDStrPtr(mandate.CommitteeID),
				Committee:   committee,
			},
		})
	}

	member := MemberProfile{
		ID:             memberID,
		StudentID:      dbutil.TextPtr(row.StudentID),
		FirstName:      dbutil.TextPtr(row.FirstName),
		Nickname:       dbutil.TextPtr(row.Nickname),
		LastName:       dbutil.TextPtr(row.LastName),
		PicturePath:    dbutil.TextPtr(row.PicturePath),
		ClassProgramme: dbutil.TextPtr(row.ClassProgramme),
		ClassYear:      dbutil.Int4Ptr(row.ClassYear),
		Visible:        row.Visible,
		Bio:            dbutil.TextPtr(row.Bio),
		GraduationYear: dbutil.Int4Ptr(row.GraduationYear),
		Language:       (*apitypes.Language)(dbutil.TextPtr(row.Language)),
		Mandates:       mandates,
	}

	nollaGroup, err := s.queries.GetMemberNollaGroup(ctx, row.ID)
	switch {
	case err == nil:
		member.NollaIn = &MemberNollaGroup{
			ID:       dbutil.UUIDStr(nollaGroup.ID),
			Name:     nollaGroup.Name,
			ImageURL: dbutil.TextPtr(nollaGroup.ImageUrl),
			Year:     nollaGroup.Year,
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, fmt.Errorf("get nolla group: %w", err)
	}

	if (identity.StudentID == studentID || identity.Has(apinames.MemberSeeEmail)) &&
		!staben.HidesMember(memberID, isStaben) {
		member.Email = dbutil.TextPtr(row.Email)
	}
	// Food preferences (allergies) are only for the member themselves
	// and those who may edit members.
	if identity.StudentID == studentID || identity.Has(apinames.MemberUpdate) {
		member.FoodPreference = dbutil.TextPtr(row.FoodPreference)
	}
	// So the profile forms can prefill the member's phadder group, for those
	// who may change it (PUT /members/{studentId}/phadder-group).
	if identity.StudentID == studentID || identity.Has(apinames.NollningPhadderGroupsManage) {
		member.NollningGroupID = dbutil.UUIDStrPtr(row.NollningGroupID)
	}
	if identity.StudentID == studentID || identity.Has(apinames.MemberUser) {
		member.BirthDate = dbutil.DatePtr(row.BirthDate)
		member.BirthdayToday = BirthdayOn(row.BirthDate, time.Now())
	}
	// From the raw birth date, like the write: a hidden birth date doesn't
	// stop the wish.
	member.CanSendBirthdayWish = CheckBirthdayWish(
		identity, memberID, row.BirthDate, time.Now(),
	) == nil

	return &member, nil
}

// UpdateProfile replaces the profile fields (not the food preference,
// email or phadder group - see UpdateFoodPreference and internal/nollning).
// The names are saved with extra white space removed, see sanitize.Name.
// Self or MemberUpdate.
func (s *Service) UpdateProfile(
	ctx context.Context,
	studentID string,
	input ProfileInput,
) (*MemberProfile, error) {
	if err := s.authorizeSelfOrUpdate(ctx, studentID); err != nil {
		return nil, err
	}
	var birthDate pgtype.Date
	if input.BirthDate != nil && *input.BirthDate != "" {
		d, err := dbutil.ParseDate(*input.BirthDate)
		if err != nil {
			return nil, invalidf("birthDate must be YYYY-MM-DD")
		}
		if d.Time.After(time.Now()) {
			return nil, invalidf("birthDate can't be in the future")
		}
		birthDate = d
	}

	firstName, lastName := sanitize.Name(input.FirstName), sanitize.Name(input.LastName)
	row, err := s.queries.UpdateMemberProfile(ctx, db.UpdateMemberProfileParams{
		StudentID:      dbutil.ToText(&studentID),
		FirstName:      dbutil.ToText(&firstName),
		LastName:       dbutil.ToText(&lastName),
		Nickname:       dbutil.ToText(sanitize.NamePtr(input.Nickname)),
		ClassProgramme: dbutil.ToText(input.ClassProgramme),
		ClassYear:      dbutil.ToInt4(input.ClassYear),
		GraduationYear: dbutil.ToInt4(input.GraduationYear),
		Language:       dbutil.ToText((*string)(input.Language)),
		Bio:            dbutil.ToText(s.sanitizer.SanitizePtr(input.Bio)),
		BirthDate:      birthDate,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update member profile: %w", err)
	}
	return s.Profile(ctx, dbutil.StringOr(dbutil.TextPtr(row.StudentID), studentID))
}

func (s *Service) UpdateFoodPreference(
	ctx context.Context,
	studentID string,
	foodPreference *string,
) (*MemberProfile, error) {
	if err := s.authorizeSelfOrUpdate(ctx, studentID); err != nil {
		return nil, err
	}
	row, err := s.queries.UpdateMemberFoodPreference(ctx, db.UpdateMemberFoodPreferenceParams{
		StudentID:      dbutil.ToText(&studentID),
		FoodPreference: dbutil.ToText(foodPreference),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("update food preference: %w", err)
	}
	return s.Profile(ctx, dbutil.StringOr(dbutil.TextPtr(row.StudentID), studentID))
}

// UpdateLanguage sets the member's preferred site language, "sv" or "en"
// (what the language switcher saves). Self or core:member:update.
func (s *Service) UpdateLanguage(ctx context.Context, studentID, language string) error {
	if language != "sv" && language != "en" {
		return invalidf("language must be \"sv\" or \"en\"")
	}
	if err := s.authorizeSelfOrUpdate(ctx, studentID); err != nil {
		return err
	}
	n, err := s.queries.UpdateMemberLanguage(ctx, db.UpdateMemberLanguageParams{
		StudentID: dbutil.ToText(&studentID),
		Language:  dbutil.ToText(&language),
	})
	if err != nil {
		return fmt.Errorf("update language: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) authorizeSelfOrUpdate(ctx context.Context, studentID string) error {
	identity, err := requireMember(ctx)
	if err != nil {
		return err
	}
	if identity.StudentID == studentID {
		return nil
	}
	return auth.Require(ctx, apinames.MemberUpdate)
}
