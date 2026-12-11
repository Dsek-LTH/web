// Package notifications is in-app notifications, push (Expo),
// subscription settings, and the integrations.Notifier/Webhooker
// implementations (notifier.go, webhook.go) the other domains notify
// through.
package notifications

import (
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
)

// NotificationType is what a notification is about. Some types are never
// sent yet (Comment, EventComment, Mention, CreateMandate), but have
// settings toggles.
type NotificationType string

const (
	TypeNewsLike             NotificationType = "NEWS_LIKE"
	TypeEventLike            NotificationType = "EVENT_LIKE"
	TypeComment              NotificationType = "COMMENT"
	TypeEventComment         NotificationType = "EVENT_COMMENT"
	TypeArticleRequestUpdate NotificationType = "ARTICLE_REQUEST_UPDATE"
	TypeMention              NotificationType = "MENTION"
	TypeNewArticle           NotificationType = "NEW_ARTICLE"
	TypeEventGoing           NotificationType = "EVENT_GOING"
	TypeEventInterested      NotificationType = "EVENT_INTERESTED"
	TypeCreateMandate        NotificationType = "CREATE_MANDATE"
	TypeBookingRequest       NotificationType = "BOOKING_REQUEST"
	TypePing                 NotificationType = "PING"
	TypeBirthdayWish         NotificationType = "BIRTHDAY_WISH"
	// TypeAnnouncement is sent by hand from /news/notify, without an
	// article.
	TypeAnnouncement NotificationType = "ANNOUNCEMENT"
)

func (NotificationType) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(
		r,
		"NotificationType",
		"NEWS_LIKE",
		"EVENT_LIKE",
		"COMMENT",
		"EVENT_COMMENT",
		"ARTICLE_REQUEST_UPDATE",
		"MENTION",
		"NEW_ARTICLE",
		"EVENT_GOING",
		"EVENT_INTERESTED",
		"CREATE_MANDATE",
		"BOOKING_REQUEST",
		"PING",
		"BIRTHDAY_WISH",
		"ANNOUNCEMENT",
	)
}

// SettingType is a toggle in /settings, covering one or more
// NotificationTypes. alwaysOnSetting isn't a real toggle: every member has
// it, without a subscription_settings row.
type SettingType string

const (
	SettingLike           SettingType = "LIKE"
	SettingComment        SettingType = "COMMENT"
	SettingMention        SettingType = "MENTION"
	SettingNewArticle     SettingType = "NEW_ARTICLE"
	SettingEventGoing     SettingType = "EVENT_GOING"
	SettingCreateMandate  SettingType = "CREATE_MANDATE"
	SettingBookingRequest SettingType = "BOOKING_REQUEST"
	SettingPing           SettingType = "PING"
	SettingAnnouncement   SettingType = "ANNOUNCEMENT"

	alwaysOnSetting SettingType = "DEFAULT"
)

func (SettingType) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(
		r,
		"NotificationSettingType",
		"LIKE",
		"COMMENT",
		"MENTION",
		"NEW_ARTICLE",
		"EVENT_GOING",
		"CREATE_MANDATE",
		"BOOKING_REQUEST",
		"PING",
		"ANNOUNCEMENT",
	)
}

// AllSettingTypes are the toggles the settings page shows.
var AllSettingTypes = []SettingType{
	SettingLike, SettingComment, SettingMention, SettingNewArticle,
	SettingEventGoing, SettingCreateMandate, SettingBookingRequest, SettingPing,
	SettingAnnouncement,
}

// settingTypeFor is the toggle that covers a NotificationType; every type
// has exactly one.
var settingTypeFor = map[NotificationType]SettingType{
	TypeNewsLike:             SettingLike,
	TypeEventLike:            SettingLike,
	TypeComment:              SettingComment,
	TypeEventComment:         SettingComment,
	TypeArticleRequestUpdate: SettingComment,
	TypeMention:              SettingMention,
	TypeNewArticle:           SettingNewArticle,
	TypeEventGoing:           SettingEventGoing,
	TypeEventInterested:      SettingEventGoing,
	TypeCreateMandate:        SettingCreateMandate,
	TypeBookingRequest:       SettingBookingRequest,
	TypePing:                 SettingPing,
	TypeBirthdayWish:         SettingPing,
	TypeAnnouncement:         SettingAnnouncement,
}

// duplicateAllowedTypes may be sent more than once for the same (type,
// link, fromAuthor) to
// the same member, unlike everything else which dedupes.
var duplicateAllowedTypes = map[NotificationType]bool{
	TypeCreateMandate:        true,
	TypeArticleRequestUpdate: true,
	TypeBookingRequest:       true,
	TypeAnnouncement:         true,
}

// shouldMergeNotifications is whether same-(type, link) notifications
// collapse into one NotificationGroup in the bell/list view.
var shouldMergeNotifications = map[NotificationType]bool{
	TypeNewsLike:             true,
	TypeEventLike:            true,
	TypeComment:              false,
	TypeEventComment:         false,
	TypeArticleRequestUpdate: false,
	TypeMention:              true,
	TypeNewArticle:           false,
	TypeEventGoing:           true,
	TypeEventInterested:      true,
	TypeCreateMandate:        false,
	TypeBookingRequest:       false,
	TypePing:                 true,
	TypeBirthdayWish:         false,
	TypeAnnouncement:         false,
}

// SettingDefault is one default subscription setting of a new member.
type SettingDefault struct {
	Type SettingType
	Push bool
}

// DefaultSubscriptionSettings are the settings a new member gets outside a
// nollning season.
var DefaultSubscriptionSettings = []SettingDefault{
	{Type: SettingLike, Push: false},
	{Type: SettingComment, Push: true},
	{Type: SettingMention, Push: true},
	{Type: SettingNewArticle, Push: true},
	{Type: SettingCreateMandate, Push: true},
	{Type: SettingBookingRequest, Push: true},
	{Type: SettingPing, Push: false},
	{Type: SettingAnnouncement, Push: true},
}

// NollaDefaultSubscriptionSettings are the settings a new member gets
// during a nollning season (see Service.SeedDefaults).
var NollaDefaultSubscriptionSettings = []SettingDefault{
	{Type: SettingMention, Push: false},
	{Type: SettingNewArticle, Push: true},
	{Type: SettingPing, Push: false},
	{Type: SettingAnnouncement, Push: true},
}

// NotificationAuthor is a notification's sender, for the bell/list. Name
// is the member's name, or the mandate's position when sent as one.
// (Not Author: internal/articles has that, and huma schema names must be
// unique.)
type NotificationAuthor struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"                 doc:"Display name."`
	PictureURL *string `json:"pictureUrl,omitempty" doc:"Profile picture URL."`
}

// NotificationGroup is one row of the notification bell/list - either a single
// notification or several merged ones (see group.go's mergeNotifications).
// ID is the most recent notification's id.
type NotificationGroup struct {
	ID            int32                `json:"id"               doc:"The newest notification's id."`
	Title         string               `json:"title"            doc:"Notification title, merged for a group."`
	Message       string               `json:"message"          doc:"Notification text, merged for a group (e.g. \"A, B and 3 others liked ...\")."`
	Type          NotificationType     `json:"type"`
	Link          string               `json:"link"             doc:"Where the notification leads, a site path."`
	ReadAt        *time.Time           `json:"readAt,omitempty" doc:"Unset while unread."`
	CreatedAt     time.Time            `json:"createdAt"`
	Authors       []NotificationAuthor `json:"authors"          doc:"Who caused it, newest first."`
	IndividualIDs []int32              `json:"individualIds"    doc:"Every notification merged into this group; pass them to mark-read or delete."`
}

// NotificationSettings is a member's notification settings, for GET/PUT
// /notification-settings. The tags themselves come from GET /tags.
type NotificationSettings struct {
	Subscriptions     []SettingType `json:"subscriptions"     doc:"What to get notifications about."`
	PushSubscriptions []SettingType `json:"pushSubscriptions" doc:"Which of those to also get as push notifications."`
	SubscribedTagIDs  []string      `json:"subscribedTagIds"  doc:"Tags whose new articles to be notified about."`
}

// NotificationList is the acting member's notifications, grouped.
type NotificationList struct {
	Notifications []NotificationGroup `json:"notifications" doc:"Newest first."`
	HasMore       bool                `json:"hasMore"       doc:"Whether older notifications exist past this page."`
}

// UnreadCount is how many unread notifications the acting member has.
type UnreadCount struct {
	Count int64 `json:"count"`
}

// PushTokenInput is a device's Expo push token.
type PushTokenInput struct {
	Token string `json:"token" doc:"An Expo push token, ExponentPushToken[...]."`
}

// AnnouncementInput is a notification sent by hand from /news/notify.
type AnnouncementInput struct {
	Title   string   `json:"title"             minLength:"1" maxLength:"255" doc:"The notification's title."`
	Message string   `json:"message,omitempty"               maxLength:"255" doc:"Its text."`
	Link    string   `json:"link,omitempty"                  maxLength:"255" doc:"Where it leads: a site path (/news) or an http(s) URL. None when unset."`
	TagIDs  []string `json:"tagIds,omitempty"                                doc:"Only members subscribed to at least one of these tags. Everyone who gets announcements when unset."`
}

// AnnouncementAudience is how many members an announcement would reach.
type AnnouncementAudience struct {
	RecipientCount int64 `json:"recipientCount" doc:"Members who get announcements (and follow one of the tags, when given)."`
	PushCount      int64 `json:"pushCount"      doc:"Those of them with push on for announcements and a registered device."`
}
