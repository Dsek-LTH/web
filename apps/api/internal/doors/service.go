// Package doors is door access: the rules managed at /admin/doors, the
// list of who may open each door that the university's Salto door system
// polls (GET /salto/{door}, whose URL and output must not change), and the
// door access shown on a member's own profile.
package doors

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrNotFound     = errors.New("doors: not found")
	ErrInvalidInput = errors.New("doors: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

// ErrEmptyAccessList is returned when a door resolves to nobody. Salto
// keeps using the last list it got as long as it isn't handed an empty
// one, so GET /salto/{door} answers 503 instead.
var ErrEmptyAccessList = errors.New("doors: door access list is empty")

type Service struct {
	queries *db.Queries
}

func NewService(dbtx db.DBTX) *Service {
	return &Service{queries: db.New(dbtx)}
}

func (s *Service) ListDoors(ctx context.Context) ([]Door, error) {
	if err := auth.Require(ctx, apinames.DoorRead); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListDoors(ctx)
	if err != nil {
		return nil, fmt.Errorf("list doors: %w", err)
	}
	out := make([]Door, len(rows))
	for i, r := range rows {
		out[i] = Door{Name: r.Name, VerboseName: r.VerboseName}
	}
	return out, nil
}

func (s *Service) ListAccessPolicies(
	ctx context.Context,
	doorName string,
) ([]DoorAccessPolicy, error) {
	if err := auth.Require(ctx, apinames.DoorRead); err != nil {
		return nil, err
	}
	if _, err := s.queries.GetDoorByName(ctx, doorName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get door: %w", err)
	}

	rows, err := s.queries.ListDoorAccessPoliciesForAdmin(ctx, doorName)
	if err != nil {
		return nil, fmt.Errorf("list door access policies: %w", err)
	}
	out := make([]DoorAccessPolicy, len(rows))
	for i, row := range rows {
		policy := DoorAccessPolicy{
			ID:            dbutil.UUIDStr(row.ID),
			DoorName:      row.DoorName,
			Role:          dbutil.TextPtr(row.Role),
			StudentID:     dbutil.TextPtr(row.StudentID),
			StartDatetime: dbutil.TimePtr(row.StartDatetime),
			EndDatetime:   dbutil.TimePtr(row.EndDatetime),
			IsBan:         row.IsBan,
			Information:   dbutil.TextPtr(row.Information),
		}
		if row.MemberID.Valid {
			policy.Member = &apitypes.Member{
				ID:        dbutil.UUIDStr(row.MemberID),
				StudentID: dbutil.TextPtr(row.StudentID),
				FirstName: dbutil.TextPtr(row.MemberFirstName),
				LastName:  dbutil.TextPtr(row.MemberLastName),
				Nickname:  dbutil.TextPtr(row.MemberNickname),
			}
		}
		out[i] = policy
	}
	return out, nil
}

// CreateAccessPolicy adds a rule to a door. A rule for a member needs an
// end and a reason, a ban needs a reason, and roles can't be banned.
func (s *Service) CreateAccessPolicy(
	ctx context.Context,
	doorName string,
	input DoorAccessPolicyInput,
) (*DoorAccessPolicy, error) {
	if err := auth.Require(ctx, apinames.DoorCreate); err != nil {
		return nil, err
	}
	if _, err := s.queries.GetDoorByName(ctx, doorName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get door: %w", err)
	}

	if strings.TrimSpace(input.Subject) == "" {
		return nil, invalidf("subject is required")
	}
	subjectType := input.Type
	if subjectType == "" {
		subjectType = "member"
	}
	if subjectType != "member" && subjectType != "role" {
		return nil, invalidf("invalid type %q", subjectType)
	}
	mode := input.Mode
	if mode == "" {
		mode = "allow"
	}
	if mode != "allow" && mode != "deny" {
		return nil, invalidf("invalid mode %q", mode)
	}
	if input.StartDatetime != nil && input.EndDatetime != nil &&
		input.EndDatetime.Before(*input.StartDatetime) {
		return nil, invalidf("endDatetime must not be before startDatetime")
	}
	if subjectType == "member" && input.EndDatetime == nil {
		return nil, invalidf("endDatetime is required for member rules")
	}
	if subjectType == "member" && (input.Reason == nil || strings.TrimSpace(*input.Reason) == "") {
		return nil, invalidf("reason is required for member rules")
	}
	if mode == "deny" && (input.Reason == nil || strings.TrimSpace(*input.Reason) == "") {
		return nil, invalidf("reason is required for bans")
	}
	if subjectType == "role" && mode == "deny" {
		return nil, invalidf("banning groups is not implemented")
	}

	if subjectType == "member" {
		if _, err := s.queries.GetMemberByStudentID(
			ctx,
			pgtype.Text{String: input.Subject, Valid: true},
		); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, invalidf("no member with studentId %q", input.Subject)
			}
			return nil, fmt.Errorf("look up member: %w", err)
		}
	} else if !isVirtualRole(input.Subject) {
		exists, err := s.queries.ExistsPositionWithPrefix(ctx, dbutil.EscapeLike(input.Subject)+"%")
		if err != nil {
			return nil, fmt.Errorf("look up position: %w", err)
		}
		if !exists {
			return nil, invalidf("no role/position matching %q", input.Subject)
		}
	}

	params := db.CreateDoorAccessPolicyParams{
		DoorName:      doorName,
		StartDatetime: dbutil.ToTimestamptz(input.StartDatetime),
		EndDatetime:   dbutil.ToTimestamptz(input.EndDatetime),
		IsBan:         mode == "deny",
		Information:   dbutil.ToText(input.Reason),
	}
	if subjectType == "member" {
		params.StudentID = pgtype.Text{String: input.Subject, Valid: true}
	} else {
		params.Role = pgtype.Text{String: input.Subject, Valid: true}
	}

	row, err := s.queries.CreateDoorAccessPolicy(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("create door access policy: %w", err)
	}
	return &DoorAccessPolicy{
		ID:            dbutil.UUIDStr(row.ID),
		DoorName:      row.DoorName,
		Role:          dbutil.TextPtr(row.Role),
		StudentID:     dbutil.TextPtr(row.StudentID),
		StartDatetime: dbutil.TimePtr(row.StartDatetime),
		EndDatetime:   dbutil.TimePtr(row.EndDatetime),
		IsBan:         row.IsBan,
		Information:   dbutil.TextPtr(row.Information),
	}, nil
}

func (s *Service) DeleteAccessPolicy(ctx context.Context, door, id string) error {
	if err := auth.Require(ctx, apinames.DoorDelete); err != nil {
		return err
	}
	policyID, err := dbutil.ParseUUID(id)
	if err != nil {
		return invalidf("invalid id: %v", err)
	}
	n, err := s.queries.DeleteDoorAccessPolicy(ctx, db.DeleteDoorAccessPolicyParams{
		ID: policyID, DoorName: door,
	})
	if err != nil {
		return fmt.Errorf("delete door access policy: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ResolveAllowedStudentIDs works out who may open a door, for
// GET /salto/{door}. It has no auth check: Salto polls it without a
// session.
//
// It takes the door's policies in effect now: student ids are let in
// directly; "*" lets in every member of the last ten class years; other
// roles let in the current holders of the positions they're a prefix of
// (see ListPositionIDsMatchingPrefixes). Banned students are then taken
// out. If nobody is left it returns ErrEmptyAccessList; the handler
// answers 503 for that and any other error, so Salto keeps the list it
// had rather than locking everyone out.
func (s *Service) ResolveAllowedStudentIDs(ctx context.Context, doorName string) ([]string, error) {
	allowed, err := s.resolveAllowedStudentIDs(ctx, doorName)
	if err != nil {
		return nil, err
	}
	if len(allowed) == 0 {
		return nil, ErrEmptyAccessList
	}
	return allowed, nil
}

func (s *Service) resolveAllowedStudentIDs(ctx context.Context, doorName string) ([]string, error) {
	policies, err := s.queries.ListActiveDoorAccessPoliciesForSalto(ctx, doorName)
	if err != nil {
		return nil, fmt.Errorf("list active door access policies: %w", err)
	}

	// A row's student id and role are each used if set, whatever the
	// other field or is_ban says. Only a ban's student id is banned; a
	// ban's role still lets people in, since role bans aren't supported
	// (CreateAccessPolicy refuses them). Rows have only one of the two
	// set, so this only matters for malformed old data.
	var studentIDs, roles, bannedStudentIDs []string
	for _, p := range policies {
		if p.StudentID.Valid {
			studentIDs = append(studentIDs, p.StudentID.String)
			if p.IsBan {
				bannedStudentIDs = append(bannedStudentIDs, p.StudentID.String)
			}
		}
		if p.Role.Valid {
			roles = append(roles, p.Role.String)
		}
	}

	var studentsFromWildcard []string
	var rolePatterns []string
	for _, role := range roles {
		if role == "*" {
			rows, err := s.queries.ListRecentMemberStudentIDs(ctx, int32(time.Now().Year()-10))
			if err != nil {
				return nil, fmt.Errorf("list recent members: %w", err)
			}
			for _, sid := range rows {
				if sid.Valid {
					studentsFromWildcard = append(studentsFromWildcard, sid.String)
				}
			}
			continue
		}
		if role == "_" {
			// "_" (every signed-in member) names no position; it lets in
			// every current mandate holder, so it matches every position.
			rolePatterns = append(rolePatterns, "%")
			continue
		}
		rolePatterns = append(rolePatterns, dbutil.EscapeLike(role)+"%")
	}

	var studentsFromPositions []string
	if len(rolePatterns) > 0 {
		positionIDs, err := s.queries.ListPositionIDsMatchingPrefixes(ctx, rolePatterns)
		if err != nil {
			return nil, fmt.Errorf("list matching positions: %w", err)
		}
		if len(positionIDs) > 0 {
			rows, err := s.queries.ListStudentIDsForActivePositions(ctx, positionIDs)
			if err != nil {
				return nil, fmt.Errorf("list students for positions: %w", err)
			}
			for _, sid := range rows {
				if sid.Valid {
					studentsFromPositions = append(studentsFromPositions, sid.String)
				}
			}
		}
	}

	banned := make(map[string]bool, len(bannedStudentIDs))
	for _, sid := range bannedStudentIDs {
		banned[sid] = true
	}

	seen := make(map[string]bool)
	var allowed []string
	for _, sid := range append(append(studentIDs, studentsFromPositions...), studentsFromWildcard...) {
		if banned[sid] || seen[sid] {
			continue
		}
		seen[sid] = true
		allowed = append(allowed, sid)
	}
	return allowed, nil
}

// MemberAccess lists the doors a member may open, for their own profile.
// Anyone else asking (or an anonymous caller) gets an empty list, not an
// error.
func (s *Service) MemberAccess(ctx context.Context, studentID string) ([]MemberDoorAccess, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.StudentID == "" || identity.StudentID != studentID {
		return []MemberDoorAccess{}, nil
	}

	positions, err := s.queries.ListActivePositionsForMemberByStudentID(
		ctx,
		pgtype.Text{String: studentID, Valid: true},
	)
	if err != nil {
		return nil, fmt.Errorf("list active positions: %w", err)
	}

	roleSet := map[string]bool{"*": true, "_": true}
	boardMember := false
	for _, pos := range positions {
		parts := strings.Split(pos.ID, ".")
		for i := range parts {
			roleSet[strings.Join(parts[:i+1], ".")] = true
		}
		if pos.BoardMember {
			boardMember = true
		}
	}
	if boardMember {
		roleSet["dsek.styr"] = true
	}
	roles := make([]string, 0, len(roleSet))
	for r := range roleSet {
		roles = append(roles, r)
	}

	rows, err := s.queries.ListDoorAccessPoliciesForMemberView(
		ctx,
		db.ListDoorAccessPoliciesForMemberViewParams{
			StudentID: pgtype.Text{String: studentID, Valid: true},
			Roles:     roles,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("list door access policies for member: %w", err)
	}

	type groupKey struct {
		doorName string
		start    time.Time
		hasStart bool
		end      time.Time
		hasEnd   bool
	}
	type group struct {
		verboseName string
		roles       []string
		start       *time.Time
		end         *time.Time
	}
	order := []groupKey{}
	groups := map[groupKey]*group{}
	for _, row := range rows {
		key := groupKey{doorName: row.DoorName}
		if row.StartDatetime.Valid {
			key.start, key.hasStart = row.StartDatetime.Time, true
		}
		if row.EndDatetime.Valid {
			key.end, key.hasEnd = row.EndDatetime.Time, true
		}
		role := "Du"
		if row.Role.Valid {
			role = row.Role.String
		}
		g, ok := groups[key]
		if !ok {
			g = &group{
				verboseName: row.VerboseName,
				start:       dbutil.TimePtr(row.StartDatetime),
				end:         dbutil.TimePtr(row.EndDatetime),
			}
			groups[key] = g
			order = append(order, key)
		}
		g.roles = append(g.roles, role)
	}

	language := locale.FromContext(ctx)
	out := make([]MemberDoorAccess, 0, len(order))
	for _, key := range order {
		group := groups[key]
		var matchedPositionNames []string
		for _, pos := range positions {
			matches := false
			for _, role := range group.roles {
				if strings.HasPrefix(pos.ID, role) || (pos.BoardMember && role == "dsek.styr") {
					matches = true
					break
				}
			}
			if matches {
				matchedPositionNames = append(
					matchedPositionNames,
					dbutil.ResolveName(pos.NameSv, dbutil.TextPtr(pos.NameEn), language),
				)
			}
		}
		sort.Strings(matchedPositionNames)
		roles := matchedPositionNames
		if len(roles) == 0 {
			roles = []string{"Du"}
		}
		out = append(out, MemberDoorAccess{
			Name:          key.doorName,
			VerboseName:   group.verboseName,
			Roles:         roles,
			StartDatetime: group.start,
			EndDatetime:   group.end,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// virtualRoles are the roles not backed by any position (see
// auth.DerivedRoles): everyone, signed-in, this year's nollor, the board.
var virtualRoles = map[string]bool{"*": true, "_": true, "nolla": true, "dsek.styr": true}

// programmeIDs are the study programmes. A role starting with one is a
// programme(+year) role like "D24", also not a position.
var programmeIDs = []string{"D", "C", "VR/AR", "E", "BME", "Dokt", "?"}

// isVirtualRole reports whether role is one that RoleSelector offers but
// no position backs, so the "does this role exist" check must not look it
// up among positions.
func isVirtualRole(role string) bool {
	if virtualRoles[role] {
		return true
	}
	for _, p := range programmeIDs {
		if strings.HasPrefix(role, p) {
			return true
		}
	}
	return false
}
