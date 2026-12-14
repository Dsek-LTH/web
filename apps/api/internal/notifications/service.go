package notifications

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/db"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/locale"
	"github.com/dsek-lth/web/apps/api/internal/nollning"
)

var (
	ErrNotFound     = errors.New("notifications: not found")
	ErrInvalidInput = errors.New("notifications: invalid input")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}

func toInt4(id *int32) pgtype.Int4 {
	if id == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *id, Valid: true}
}

// Service is in-app notifications, subscription settings, and Send, which
// every notification goes through (see notifier.go).
type Service struct {
	pool     *pgxpool.Pool
	queries  *db.Queries
	nollning *nollning.Service
	pushMock bool
	// pushEndpoint is Expo's push API, or a test server.
	pushEndpoint string
}

// pushMock stops the push sends to Expo (see push.go), never the in-app
// notifications. It's on unless PUSH_MOCK=false (see cmd/api).
func NewService(pool *pgxpool.Pool, nollningSvc *nollning.Service, pushMock bool) *Service {
	return &Service{
		pool:         pool,
		queries:      db.New(pool),
		nollning:     nollningSvc,
		pushMock:     pushMock,
		pushEndpoint: expoPushEndpoint,
	}
}

// SendParams is one notification to send. MemberIDs narrows the audience
// (e.g. "just this article's tag-subscribers") on top of the subscription-
// setting filter every send already applies; nil/empty means "everyone
// subscribed to Type's setting". Exactly one of FromAuthorID/FromMemberID
// should be set, or neither for a "from the system" notification.
type SendParams struct {
	Title, Message string
	Type           NotificationType
	Link           string
	MemberIDs      []string
	// TagIDs narrows the audience to members following at least one of
	// these tags (announcements).
	TagIDs       []string
	FromAuthorID *string
	FromMemberID *string
}

// Send resolves the sending author, computes the
// receiving member set (subscription setting + optional MemberIDs
// intersection + dedup-unless-allowed + self-exclusion), creates one
// Notification row per recipient, then best-effort pushes to whichever of
// them have push enabled for Type's setting. The sender is never notified.
func (s *Service) Send(ctx context.Context, params SendParams) error {
	settingType, ok := settingTypeFor[params.Type]
	if !ok {
		return fmt.Errorf("%w: unknown notification type %q", ErrInvalidInput, params.Type)
	}

	var fromAuthorID pgtype.UUID
	switch {
	case params.FromAuthorID != nil:
		id, err := dbutil.ParseUUID(*params.FromAuthorID)
		if err != nil {
			return invalidf("invalid author id: %v", err)
		}
		fromAuthorID = id
	case params.FromMemberID != nil:
		id, err := s.resolveSelfAuthor(ctx, *params.FromMemberID)
		if err != nil {
			return err
		}
		fromAuthorID = id
	}

	var candidateIDs []pgtype.UUID
	if len(params.MemberIDs) > 0 {
		ids, err := dbutil.ParseUUIDs(params.MemberIDs)
		if err != nil {
			return invalidf("invalid member id: %v", err)
		}
		if len(ids) == 0 {
			return nil
		}
		candidateIDs = ids
	}

	var tagIDs []pgtype.UUID
	if len(params.TagIDs) > 0 {
		ids, err := dbutil.ParseUUIDs(params.TagIDs)
		if err != nil {
			return invalidf("invalid tag id: %v", err)
		}
		tagIDs = ids
	}

	var excludeMemberID pgtype.UUID
	switch {
	case params.FromMemberID != nil:
		id, err := dbutil.ParseUUID(*params.FromMemberID)
		if err != nil {
			return invalidf("invalid from member id: %v", err)
		}
		excludeMemberID = id
	case fromAuthorID.Valid:
		// Sent as an author (e.g. NotifyNewArticle): the member behind it
		// mustn't be notified about their own article either.
		id, err := s.queries.GetAuthorMemberID(ctx, fromAuthorID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get author member: %w", err)
		}
		excludeMemberID = id
	}

	var fromAuthorIDArg pgtype.UUID
	if fromAuthorID.Valid {
		fromAuthorIDArg = fromAuthorID
	}

	var recipientIDs []pgtype.UUID
	var err error
	if settingType == alwaysOnSetting {
		recipientIDs, err = s.queries.ListAllMemberIDs(ctx, db.ListAllMemberIDsParams{
			CandidateIds:    candidateIDs,
			ExcludeMemberID: excludeMemberID,
		})
	} else {
		recipientIDs, err = s.queries.ListMembersWithSubscriptionSetting(
			ctx,
			db.ListMembersWithSubscriptionSettingParams{
				SettingType:     string(settingType),
				CandidateIds:    candidateIDs,
				ExcludeMemberID: excludeMemberID,
				TagIds:          tagIDs,
				AllowDuplicates: duplicateAllowedTypes[params.Type],
				NotifType:       string(params.Type),
				Link:            params.Link,
				FromAuthorID:    fromAuthorIDArg,
			},
		)
	}
	if err != nil {
		return fmt.Errorf("list recipients: %w", err)
	}
	if len(recipientIDs) == 0 {
		return nil
	}

	title, message := truncate(params.Title, 255), truncate(params.Message, 255)

	if err := s.queries.CreateNotifications(ctx, db.CreateNotificationsParams{
		Title:        title,
		Message:      message,
		Type:         string(params.Type),
		Link:         params.Link,
		MemberIds:    recipientIDs,
		FromAuthorID: fromAuthorIDArg,
	}); err != nil {
		return fmt.Errorf("create notifications: %w", err)
	}

	pushEligible, err := s.queries.ListPushEnabledMemberIDs(ctx, db.ListPushEnabledMemberIDsParams{
		SettingType: string(settingType),
		MemberIds:   recipientIDs,
	})
	if err != nil {
		return fmt.Errorf("list push-enabled recipients: %w", err)
	}
	if len(pushEligible) == 0 {
		return nil
	}
	tokens, err := s.queries.ListExpoTokensWithUnreadCount(ctx, pushEligible)
	if err != nil {
		return fmt.Errorf("list expo tokens: %w", err)
	}
	if len(tokens) == 0 {
		return nil
	}
	msgs := make([]pushMessage, len(tokens))
	for i, t := range tokens {
		msgs[i] = pushMessage{
			Token: t.ExpoToken,
			Title: title,
			Body:  message,
			Link:  params.Link,
			Badge: int(t.UnreadCount),
		}
	}
	s.sendPush(ctx, msgs)
	return nil
}

// resolveSelfAuthor finds or creates the author row for memberID acting
// as themselves (no mandate or custom byline), with the same queries as
// internal/articles' resolveAuthor.
func (s *Service) resolveSelfAuthor(ctx context.Context, memberID string) (pgtype.UUID, error) {
	memberUUID, err := dbutil.ParseUUID(memberID)
	if err != nil {
		return pgtype.UUID{}, invalidf("invalid member id: %v", err)
	}
	existing, err := s.queries.FindAuthor(ctx, db.FindAuthorParams{MemberID: memberUUID})
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, fmt.Errorf("find author: %w", err)
	}
	created, err := s.queries.CreateAuthor(ctx, db.CreateAuthorParams{MemberID: memberUUID})
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("create author: %w", err)
	}
	return created, nil
}

// List returns the acting member's notifications, newest first and
// grouped. With nolla, only the nolla's: since the current season's
// NollaStartAt, and only NEW_ARTICLE or those linking to /nollning; none
// outside a season.
//
// pageSize 0 returns everything. Otherwise it's one page of individual
// notifications (the bell's lazily-loaded dropdown), grouped within the
// page - so a group can split across a page boundary - and hasMore says
// whether older ones exist.
func (s *Service) List(
	ctx context.Context,
	nolla bool,
	page, pageSize int,
) ([]NotificationGroup, bool, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return nil, false, auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, false, invalidf("invalid member id: %v", err)
	}
	page = max(page, 1)
	if pageSize < 0 {
		return nil, false, invalidf("pageSize must not be negative")
	}

	var rows []db.Notification
	switch {
	case nolla:
		season, err := s.nollning.Current(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("get current season: %w", err)
		}
		if season == nil {
			return []NotificationGroup{}, false, nil
		}
		rows, err = s.queries.ListNollaNotificationsForMember(
			ctx,
			db.ListNollaNotificationsForMemberParams{
				MemberID: memberUUID,
				Since:    dbutil.ToTimestamptz(&season.NollaStartAt),
			},
		)
		if err != nil {
			return nil, false, fmt.Errorf("list nolla notifications: %w", err)
		}
	case pageSize > 0:
		// Everything up to and including this page, plus one to tell
		// whether there's more.
		rows, err = s.queries.ListNotificationsPageForMember(
			ctx,
			db.ListNotificationsPageForMemberParams{
				MemberID: memberUUID,
				RowLimit: int32(page*pageSize + 1),
			},
		)
		if err != nil {
			return nil, false, fmt.Errorf("list notifications page: %w", err)
		}
	default:
		rows, err = s.queries.ListNotificationsForMember(ctx, memberUUID)
		if err != nil {
			return nil, false, fmt.Errorf("list notifications: %w", err)
		}
	}

	hasMore := false
	if pageSize > 0 {
		start, end := (page-1)*pageSize, page*pageSize
		hasMore = len(rows) > end
		rows = rows[min(start, len(rows)):min(end, len(rows))]
	}
	groups, err := s.group(ctx, rows)
	if err != nil {
		return nil, false, err
	}
	if groups == nil {
		groups = []NotificationGroup{}
	}
	return groups, hasMore, nil
}

// UnreadCount is the acting member's number of unread notifications - the
// bell's badge, a cheap COUNT loaded on every page instead of the whole
// list.
func (s *Service) UnreadCount(ctx context.Context) (int64, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return 0, auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return 0, invalidf("invalid member id: %v", err)
	}
	n, err := s.queries.CountUnreadNotificationsForMember(ctx, memberUUID)
	if err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return n, nil
}

// group resolves each notification's author and groups duplicates (see
// groupNotifications).
func (s *Service) group(ctx context.Context, rows []db.Notification) ([]NotificationGroup, error) {
	var err error
	authorCache := make(map[string]*NotificationAuthor)
	language := locale.FromContext(ctx)
	raw := make([]rawNotification, len(rows))
	for i, row := range rows {
		var fromAuthor *NotificationAuthor
		if row.FromAuthorID.Valid {
			key := dbutil.UUIDStr(row.FromAuthorID)
			if cached, ok := authorCache[key]; ok {
				fromAuthor = cached
			} else {
				fromAuthor, err = s.resolveAuthorDisplay(ctx, row.FromAuthorID, language)
				if err != nil {
					return nil, err
				}
				authorCache[key] = fromAuthor
			}
		}
		raw[i] = rawNotification{
			NotificationGroup: NotificationGroup{
				ID:        row.ID,
				Title:     row.Title,
				Message:   row.Message,
				Type:      NotificationType(row.Type),
				Link:      row.Link,
				ReadAt:    dbutil.TimePtr(row.ReadAt),
				CreatedAt: row.CreatedAt.Time,
			},
			fromAuthor: fromAuthor,
		}
	}
	return groupNotifications(raw), nil
}

func (s *Service) resolveAuthorDisplay(
	ctx context.Context,
	authorID pgtype.UUID,
	language string,
) (*NotificationAuthor, error) {
	row, err := s.queries.GetAuthorForNotification(ctx, authorID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get author for notification: %w", err)
	}
	// A sender who is in staben, or wrote as a staben mandate, isn't shown
	// to callers who may not see staben - like an article byline.
	if !row.IsCustom &&
		nollning.StabenViewFor(ctx).HidesMember(dbutil.UUIDStr(row.MemberID), row.AuthorIsStaben) {
		return nil, nil
	}
	fullName := fullName(
		dbutil.TextPtr(row.FirstName),
		dbutil.TextPtr(row.Nickname),
		dbutil.TextPtr(row.LastName),
	)
	name := fullName
	if row.PositionNameSv.Valid {
		positionName := dbutil.ResolveName(
			row.PositionNameSv.String,
			dbutil.TextPtr(row.PositionNameEn),
			language,
		)
		name = fmt.Sprintf("%s %s", positionName, fullName)
	}
	return &NotificationAuthor{
		ID:         dbutil.UUIDStr(row.ID),
		Name:       name,
		PictureURL: dbutil.TextPtr(row.PicturePath),
	}, nil
}

// fullName is `firstName "nickname" lastName` if a nickname is set
// (truncated to 60 characters), else
// `firstName lastName`, else whichever of the two is set, else "No name".
func fullName(firstName, nickname, lastName *string) string {
	nick := nickname
	if nick != nil {
		truncated := truncate(*nick, 60)
		nick = &truncated
	}
	if nick != nil && *nick != "" {
		if firstName != nil && lastName != nil {
			return fmt.Sprintf("%s \"%s\" %s", *firstName, *nick, *lastName)
		}
		return fmt.Sprintf("\"%s\"", *nick)
	}
	if firstName != nil && lastName != nil {
		return fmt.Sprintf("%s %s", *firstName, *lastName)
	}
	if firstName != nil {
		return *firstName
	}
	if lastName != nil {
		return *lastName
	}
	return "No name"
}

// MarkRead marks notifications read: id or ids picks them, and both nil
// means every unread one.
func (s *Service) MarkRead(ctx context.Context, id *int32, ids []int32) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}
	return s.queries.MarkNotificationsRead(ctx, db.MarkNotificationsReadParams{
		MemberID: memberUUID,
		ID:       toInt4(id),
		Ids:      ids,
	})
}

// Delete deletes notifications, picked like MarkRead's.
func (s *Service) Delete(ctx context.Context, id *int32, ids []int32) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}
	return s.queries.DeleteNotifications(ctx, db.DeleteNotificationsParams{
		MemberID: memberUUID,
		ID:       toInt4(id),
		Ids:      ids,
	})
}

// UpsertExpoToken saves the caller's device push token.
func (s *Service) UpsertExpoToken(ctx context.Context, token string) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}
	return s.queries.UpsertExpoToken(ctx, db.UpsertExpoTokenParams{
		MemberID:  memberUUID,
		ExpoToken: token,
	})
}

// GetSettings returns the caller's notification settings: what they're
// subscribed to, what they get pushes for, and the tags they follow.
func (s *Service) GetSettings(ctx context.Context) (*NotificationSettings, error) {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return nil, auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return nil, invalidf("invalid member id: %v", err)
	}
	return s.getSettings(ctx, memberUUID)
}

func (s *Service) getSettings(
	ctx context.Context,
	memberUUID pgtype.UUID,
) (*NotificationSettings, error) {
	rows, err := s.queries.GetSubscriptionSettingsForMember(ctx, memberUUID)
	if err != nil {
		return nil, fmt.Errorf("get subscription settings: %w", err)
	}
	settings := &NotificationSettings{
		Subscriptions:     []SettingType{},
		PushSubscriptions: []SettingType{},
	}
	for _, r := range rows {
		settings.Subscriptions = append(settings.Subscriptions, SettingType(r.Type))
		if r.PushNotification {
			settings.PushSubscriptions = append(settings.PushSubscriptions, SettingType(r.Type))
		}
	}
	tagIDs, err := s.queries.GetSubscribedTagIDsForMember(ctx, memberUUID)
	if err != nil {
		return nil, fmt.Errorf("get subscribed tags: %w", err)
	}
	settings.SubscribedTagIDs = make([]string, len(tagIDs))
	for i, id := range tagIDs {
		settings.SubscribedTagIDs[i] = dbutil.UUIDStr(id)
	}
	return settings, nil
}

// PutSettings replaces the caller's subscription_settings rows and
// followed tags. Everything runs in one
// transaction, so a failure part-way (a bad tag id, a deleted tag) leaves
// the member's previous settings intact instead of wiping them.
func (s *Service) PutSettings(ctx context.Context, settings NotificationSettings) error {
	identity, ok := auth.FromContext(ctx)
	if !ok || identity.MemberID == "" {
		return auth.ErrUnauthenticated
	}
	memberUUID, err := dbutil.ParseUUID(identity.MemberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}
	tagIDs, err := dbutil.ParseUUIDs(settings.SubscribedTagIDs)
	if err != nil {
		return invalidf("invalid tag id: %v", err)
	}

	pushSet := make(map[SettingType]bool, len(settings.PushSubscriptions))
	for _, t := range settings.PushSubscriptions {
		pushSet[t] = true
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
	q := s.queries.WithTx(tx)

	if err := q.ReplaceSubscriptionSettings(ctx, memberUUID); err != nil {
		return fmt.Errorf("clear subscription settings: %w", err)
	}
	for _, t := range settings.Subscriptions {
		if err := q.InsertSubscriptionSetting(ctx, db.InsertSubscriptionSettingParams{
			MemberID:         memberUUID,
			Type:             string(t),
			PushNotification: pushSet[t],
		}); err != nil {
			return fmt.Errorf("insert subscription setting: %w", err)
		}
	}

	if err := q.ReplaceSubscribedTags(ctx, memberUUID); err != nil {
		return fmt.Errorf("clear subscribed tags: %w", err)
	}
	for _, tagID := range tagIDs {
		if err := q.InsertSubscribedTag(ctx, db.InsertSubscribedTagParams{
			A: memberUUID,
			B: tagID,
		}); err != nil {
			return fmt.Errorf("insert subscribed tag: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// SeedDefaults gives a new member the default subscription settings and
// tag subscriptions: the nolla ones during a nollning season. It's called
// when the member is created on first login (internal/auth), before they
// have a session, so it checks no identity.
func (s *Service) SeedDefaults(ctx context.Context, memberID string) error {
	memberUUID, err := dbutil.ParseUUID(memberID)
	if err != nil {
		return invalidf("invalid member id: %v", err)
	}

	phase, err := s.nollning.Phase(ctx)
	if err != nil {
		return fmt.Errorf("get nollning phase: %w", err)
	}
	defaults := DefaultSubscriptionSettings
	nollaActive := phase != nollning.PhaseOff
	if nollaActive {
		defaults = NollaDefaultSubscriptionSettings
	}
	for _, d := range defaults {
		if err := s.queries.InsertSubscriptionSetting(ctx, db.InsertSubscriptionSettingParams{
			MemberID:         memberUUID,
			Type:             string(d.Type),
			PushNotification: d.Push,
		}); err != nil {
			return fmt.Errorf("insert default subscription setting: %w", err)
		}
	}

	var tagIDs []pgtype.UUID
	if nollaActive {
		tagIDs, err = s.queries.ListNollningTagIDs(ctx)
	} else {
		tagIDs, err = s.queries.ListDefaultTagIDs(ctx)
	}
	if err != nil {
		return fmt.Errorf("list default tags: %w", err)
	}
	for _, tagID := range tagIDs {
		if err := s.queries.InsertSubscribedTag(ctx, db.InsertSubscribedTagParams{
			A: memberUUID,
			B: tagID,
		}); err != nil {
			return fmt.Errorf("insert default tag subscription: %w", err)
		}
	}
	return nil
}
