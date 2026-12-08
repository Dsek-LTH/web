// Package apinames declares the authorization policy strings this API
// checks. apps/web/src/lib/utils/apiNames.ts has the same strings for the
// frontend's show/hide decisions; keep the two in step.
package apinames

const (
	NewsArticleCreate        = "news:article:create"
	NewsArticleRead          = "news:article:read"
	NewsArticleUpdate        = "news:article:update"
	NewsArticleDelete        = "news:article:delete"
	NewsArticleManage        = "news:article:manage"
	NewsArticleLike          = "news:article:like"
	NewsArticleComment       = "news:article:comment"
	NewsArticleCommentDelete = "news:article:comment:delete"

	// WebshopCreate/WebshopManage gate free-ticket releases (internal/
	// tickets): creating one, and editing one or reading its roster (which
	// shows food preferences). They're the removed webshop's policy names,
	// kept so existing grants carry over.
	WebshopCreate = "webshop:create"
	WebshopManage = "webshop:manage"

	// TagsCreate/TagsUpdate/TagsDelete gate the tag admin page (/news/tags).
	TagsCreate = "tags:create"
	TagsUpdate = "tags:update"
	TagsDelete = "tags:delete"

	EventCreate        = "event:create"
	EventRead          = "event:read"
	EventUpdate        = "event:update"
	EventDelete        = "event:delete"
	EventComment       = "event:comment"
	EventCommentDelete = "event:comment:delete"

	MemberUpdate   = "core:member:update"
	MemberSeeEmail = "member:see_email"
	MemberPing     = "core:member:ping"
	// MemberUser lets a member see other members' birth dates.
	MemberUser = "member:user"
	// MemberSeeStaben lets a member see Staben's positions. Everyone has it
	// outside a nollning season; during one, only those granted it (see
	// internal/nollning.Service.InjectStabenPolicy).
	MemberSeeStaben = "member:see_staben"

	CommitteeUpdate = "core:committee:update"

	// NotificationSend gates sending an announcement without an article
	// (/news/notify).
	NotificationSend = "notification:send"

	// MedalsManage gates the medal recipients CSV (GET /medals.csv), which
	// is for whoever reports medals; the list itself is for every member.
	MedalsManage = "medals:manage"

	PositionUpdate = "core:position:update"

	MandateCreate = "core:mandate:create"
	MandateUpdate = "core:mandate:update"
	MandateDelete = "core:mandate:delete"

	AccessPolicyRead   = "core:access:api:read"
	AccessPolicyCreate = "core:access:api:create"
	AccessPolicyDelete = "core:access:api:delete"

	// NollningContentAssociate gates setting or changing an article's or
	// event's nollning_season_id. One policy covers both: it's the same
	// permission ("can mark content as nollning content") for either.
	NollningContentAssociate = "nollning:content:associate"
	// NollningSeasonManage gates creating, editing and deleting nollning
	// seasons.
	NollningSeasonManage = "nollning:season:manage"
	// NollningPhadderGroupsManage gates managing phadder groups.
	NollningPhadderGroupsManage = "nollning:phaddrar:groups:manage"

	// Songbook.

	SongCreate = "song:create"
	SongRead   = "song:read"
	SongUpdate = "song:update"
	SongDelete = "song:delete"

	// AlertManage gates creating and removing alerts.
	AlertManage = "alert"

	// MarkdownCreate/MarkdownUpdate gate creating and editing any markdown
	// page. A single page can also be edited with its own policy,
	// "markdowns:{slug}:update", which its creator is granted; it's built
	// where it's checked, since it differs per page.
	MarkdownCreate = "markdown:create"
	MarkdownUpdate = "markdown:update"

	// InfoPageCreate/Update/Delete gate the section-based pages at
	// /info/{slug} (internal/infopages). Each page also has its own update
	// policy, info:page:<slug>:update (infopages.UpdatePolicy).
	InfoPageCreate = "info:page:create"
	InfoPageUpdate = "info:page:update"
	InfoPageDelete = "info:page:delete"

	// GoverningDocumentRead/Write gate governing documents; creating, editing
	// and deleting all need Write.
	GoverningDocumentRead  = "governing_document:read"
	GoverningDocumentWrite = "governing_document:write"

	// Photo albums' details. Creating an album also needs FileAlbumsCreate,
	// the policy for uploading its pictures.
	GalleryCreate = "gallery:create"
	GalleryUpdate = "gallery:update"
	GalleryDelete = "gallery:delete"

	// File storage (gallery, documents, files), named
	// "fileHandler:{bucket}:{action}".
	FileAlbumsRead      = "fileHandler:albums:read"
	FileAlbumsCreate    = "fileHandler:albums:create"
	FileDocumentsRead   = "fileHandler:documents:read"
	FileDocumentsCreate = "fileHandler:documents:create"
	FileDocumentsUpdate = "fileHandler:documents:update"
	FileDocumentsDelete = "fileHandler:documents:delete"
	FileFilesRead       = "fileHandler:files:read"
	FileFilesCreate     = "fileHandler:files:create"
	FileFilesUpdate     = "fileHandler:files:update"
	FileFilesDelete     = "fileHandler:files:delete"

	// Booking. There's no BookableDelete because bookables can't be deleted.
	BookingRequestCreate = "booking_request:create"
	BookingRequestRead   = "booking_request:read"
	BookingRequestUpdate = "booking_request:update"
	BookingRequestDelete = "booking_request:delete"

	BookableCreate = "booking_request:bookable:create"
	BookableRead   = "booking_request:bookable:read"
	BookableUpdate = "booking_request:bookable:update"

	// Elections. There's no ElectionRead because elections are public.
	ElectionCreate = "election:create"
	ElectionUpdate = "election:update"
	ElectionDelete = "election:delete"

	// Cafe.
	CafeEditWorkers   = "cafe:edit_workers"
	CafeEditCiabattas = "cafe:edit_ciabattas"
	CafeSeeAllWeeks   = "cafe:see_all_weeks"
	CafeDayManager    = "cafe:day_manager"

	// Doors. There's no DoorUpdate because door access rules are only ever
	// added or removed, not edited.
	DoorRead   = "core:access:door:read"
	DoorCreate = "core:access:door:create"
	DoorDelete = "core:access:door:delete"

	// Admin.

	// AdminSettingsRead/Update/Delete gate /admin/settings. There's no
	// AdminSettingsCreate because saving a setting creates or updates it.
	AdminSettingsRead   = "admin:settings:read"
	AdminSettingsUpdate = "admin:settings:update"
	AdminSettingsDelete = "admin:settings:delete"

	// AdminShlinkRead/Create/Update/Delete gate the short links (Shlink).
	AdminShlinkRead   = "admin:shlink:read"
	AdminShlinkCreate = "admin:shlink:create"
	AdminShlinkUpdate = "admin:shlink:update"
	AdminShlinkDelete = "admin:shlink:delete"

	// CoreAdmin gates rebuilding the search index.
	CoreAdmin = "core:admin"

	// YrkaSend is the one policy only SvelteKit checks: /yrka sends its
	// email from there (see AGENTS.md). It is here so the mock identity and
	// the dev seed grant it too.
	YrkaSend = "yrka:send"

	// AdminMenu only decides whether SvelteKit shows the admin section of
	// the menu (each admin page answers by its own policy). Here for the
	// same reason as YrkaSend.
	AdminMenu = "core:access:admin:read"
)

// All lists every policy this API (or, for YrkaSend and AdminMenu,
// SvelteKit) checks. The mock identity (internal/auth.MockAuthenticator)
// and the dev seed grant all of them, so add every new policy here.
func All() []string {
	return []string{
		NewsArticleCreate,
		NewsArticleRead,
		NewsArticleUpdate,
		NewsArticleDelete,
		NewsArticleManage,
		NewsArticleLike,
		NewsArticleComment,
		NewsArticleCommentDelete,
		TagsCreate,
		TagsUpdate,
		TagsDelete,
		WebshopCreate,
		WebshopManage,
		EventCreate,
		EventRead,
		EventUpdate,
		EventDelete,
		EventComment,
		EventCommentDelete,
		MemberUpdate,
		MemberSeeEmail,
		MemberPing,
		MemberUser,
		MemberSeeStaben,
		CommitteeUpdate,
		MedalsManage,
		NotificationSend,
		PositionUpdate,
		MandateCreate,
		MandateUpdate,
		MandateDelete,
		AccessPolicyRead,
		AccessPolicyCreate,
		AccessPolicyDelete,
		NollningContentAssociate,
		NollningSeasonManage,
		NollningPhadderGroupsManage,
		SongCreate,
		SongRead,
		SongUpdate,
		SongDelete,
		AlertManage,
		MarkdownCreate,
		MarkdownUpdate,
		InfoPageCreate,
		InfoPageUpdate,
		InfoPageDelete,
		GoverningDocumentRead,
		GoverningDocumentWrite,
		GalleryCreate,
		GalleryUpdate,
		GalleryDelete,
		FileAlbumsRead,
		FileAlbumsCreate,
		FileDocumentsRead,
		FileDocumentsCreate,
		FileDocumentsUpdate,
		FileDocumentsDelete,
		FileFilesRead,
		FileFilesCreate,
		FileFilesUpdate,
		FileFilesDelete,
		BookingRequestCreate,
		BookingRequestRead,
		BookingRequestUpdate,
		BookingRequestDelete,
		BookableCreate,
		BookableRead,
		BookableUpdate,
		ElectionCreate,
		ElectionUpdate,
		ElectionDelete,
		CafeEditWorkers,
		CafeEditCiabattas,
		CafeSeeAllWeeks,
		CafeDayManager,
		DoorRead,
		DoorCreate,
		DoorDelete,
		AdminSettingsRead,
		AdminSettingsUpdate,
		AdminSettingsDelete,
		AdminShlinkRead,
		AdminShlinkCreate,
		AdminShlinkUpdate,
		AdminShlinkDelete,
		CoreAdmin,
		AdminMenu,
		YrkaSend,
	}
}
