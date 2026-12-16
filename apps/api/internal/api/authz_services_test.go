package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
)

func TestSongAccess(t *testing.T) {
	env := requireDB(t)
	song := map[string]any{"title": "Authz song", "lyrics": "La la la"}
	for _, p := range []string{
		"/songs", "/songs/categories", "/songs/categories/grouped",
		"/songs/melodies", "/songbook-entries",
	} {
		env.check(t, env.gate(http.MethodGet, p, nil, ok, apinames.SongRead))
	}
	env.check(t, env.gate(http.MethodPost, "/songs", song, ok, apinames.SongCreate))
	slug := env.one(t, `SELECT slug FROM songs WHERE title = 'Authz song'`)
	path := "/songs/" + slug
	env.check(t, env.gate(http.MethodGet, path, nil, ok, apinames.SongRead))
	env.check(t, env.gate(http.MethodPut, path, song, ok, apinames.SongUpdate))

	// The stored text, before the typographic replacements, is only for
	// those who may edit the song (it seeds the edit form).
	raw := map[string]any{"title": "Authz -- raw", "lyrics": "|: La -- la :|"}
	if response := env.call(
		t,
		env.admin(),
		http.MethodPut,
		path,
		raw,
	); response.status != http.StatusOK {
		t.Fatalf("PUT %s: %d %s", path, response.status, response.body)
	}
	for _, tc := range []struct {
		who     caller
		wantRaw bool
	}{
		{env.as(1, apinames.SongRead), false},
		{env.as(1, apinames.SongRead, apinames.SongUpdate), true},
	} {
		response := env.call(t, tc.who, http.MethodGet, path, nil)
		var got struct {
			Title, Lyrics       string
			RawTitle, RawLyrics *string
		}
		response.decode(t, &got)
		if got.Title == raw["title"] {
			t.Errorf("%s: title %q has no replacements applied", tc.who.label, got.Title)
		}
		if !tc.wantRaw {
			if got.RawTitle != nil || got.RawLyrics != nil {
				t.Errorf("%s: got raw text, want none", tc.who.label)
			}
			continue
		}
		if got.RawTitle == nil || *got.RawTitle != raw["title"] ||
			got.RawLyrics == nil || *got.RawLyrics != raw["lyrics"] {
			t.Errorf("%s: raw text = %v/%v, want the stored %q/%q",
				tc.who.label, got.RawTitle, got.RawLyrics, raw["title"], raw["lyrics"])
		}
	}

	songID := env.one(t, `SELECT id::text FROM songs WHERE slug = $1`, slug)
	entry := map[string]any{"songId": songID, "page": 900, "numberOnPage": 1}
	env.check(t, env.gate(http.MethodPost, "/songbook-entries", entry, ok, apinames.SongCreate))
	env.check(t, env.gate(http.MethodGet, "/songbook-entries/900/1", nil, ok, apinames.SongRead))
	entry["numberOnPage"] = 2
	env.check(
		t,
		env.gate(http.MethodPut, "/songbook-entries/900/1", entry, ok, apinames.SongUpdate),
	)
	env.check(
		t,
		env.gate(http.MethodDelete, "/songbook-entries/900/2", nil, ok, apinames.SongDelete),
	)

	// A deleted song is only shown to someone who may restore it.
	env.check(t, env.gate(http.MethodDelete, path, nil, ok, apinames.SongDelete))
	env.check(t, []accessCase{
		{env.as(1, apinames.SongRead), http.MethodGet, path, nil, hidden},
		{env.as(1, apinames.SongRead, apinames.SongDelete), http.MethodGet, path, nil, ok},
	})
	env.check(t, env.gate(http.MethodPost, path+"/restore", nil, ok, apinames.SongDelete))
}

func TestInfoPageAccess(t *testing.T) {
	env := requireDB(t)
	page := map[string]any{"markdownSv": "Text"}
	env.check(
		t,
		env.gate(http.MethodPost, "/info-pages/authz-page", page, ok, apinames.MarkdownCreate),
	)
	// Editing: markdown:update, or the per-page grant its creator got.
	env.check(t, []accessCase{
		{anonymous, http.MethodPut, "/info-pages/authz-page", page, denied},
		{env.as(2), http.MethodPut, "/info-pages/authz-page", page, denied},
		{
			env.as(2, "markdowns:other-page:update"),
			http.MethodPut,
			"/info-pages/authz-page",
			page,
			denied,
		},
		{
			env.as(2, "markdowns:authz-page:update"),
			http.MethodPut,
			"/info-pages/authz-page",
			page,
			ok,
		},
		{env.as(2, apinames.MarkdownUpdate), http.MethodPut, "/info-pages/authz-page", page, ok},
	})
}

// The section-based info pages: creating needs info:page:create
// and grants the creator the page's own update policy; saving needs
// info:page:update or that grant, also through an alias; deleting needs
// info:page:delete.
func TestSectionPageAccess(t *testing.T) {
	env := requireDB(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM info_pages WHERE slug LIKE 'authz-section%'`)
		_, _ = env.pool.Exec(
			ctx,
			`DELETE FROM api_access_policies WHERE api_name LIKE 'info:page:authz-section%'`,
		)
	})
	create := map[string]any{"name": "Authz section page", "titleSv": "Authz"}
	env.check(t, env.gate(http.MethodPost, "/pages", create, ok, apinames.InfoPageCreate))
	const path = "/pages/authz-section-page"
	if got := env.one(t, `SELECT count(*)::text FROM api_access_policies
		WHERE api_name = 'info:page:authz-section-page:update' AND student_id IS NOT NULL`); got != "1" {
		t.Fatalf("creator grants = %s, want 1", got)
	}
	// Creating the same page again is a conflict.
	if response := env.call(
		t,
		env.as(1, apinames.InfoPageCreate),
		http.MethodPost,
		"/pages",
		create,
	); response.status != http.StatusConflict {
		t.Errorf("creating a taken slug: %d, want 409", response.status)
	}

	var page struct {
		Version  int32 `json:"version"`
		CanEdit  bool  `json:"canEdit"`
		Sections []struct {
			ID    string `json:"id"`
			Style string `json:"style"`
		} `json:"sections"`
	}
	env.mustCall(t, anonymous, http.MethodGet, path, nil).decode(t, &page)
	if page.CanEdit || len(page.Sections) != 1 || page.Sections[0].Style != "hero" {
		t.Fatalf("new page as anonymous = %+v, want one hero and no canEdit", page)
	}
	hero := page.Sections[0].ID
	save := func(version int32, aliases ...string) map[string]any {
		return map[string]any{
			"version": version, "titleSv": "Authz", "aliases": append([]string{}, aliases...),
			"sections": []map[string]any{
				{"id": hero, "style": "hero", "headingSv": "Hej"},
				{
					"id":     "6f1e2b4a-0000-4000-8000-000000001543",
					"style":  "text",
					"bodySv": "<script>x</script>Text",
				},
			},
		}
	}
	env.check(t, []accessCase{
		{anonymous, http.MethodPut, path, save(0), denied},
		{env.as(2), http.MethodPut, path, save(0), denied},
		{env.as(2, "info:page:other:update"), http.MethodPut, path, save(0), denied},
		{
			env.as(2, "info:page:authz-section-page:update"),
			http.MethodPut,
			path,
			save(0, "authz-section-alias"),
			ok,
		},
	})
	// Through the alias, with the page's own grant, from the new version.
	env.check(t, []accessCase{
		{
			env.as(2, "info:page:authz-section-page:update"),
			http.MethodPut,
			"/pages/authz-section-alias",
			save(1, "authz-section-alias"),
			ok,
		},
		{env.as(2, apinames.InfoPageUpdate), http.MethodPut, path, save(2), ok},
	})
	// A save from an older version is refused, and the body was sanitized.
	if response := env.call(
		t,
		env.as(2, apinames.InfoPageUpdate),
		http.MethodPut,
		path,
		save(0),
	); response.status != http.StatusConflict {
		t.Errorf("stale save: %d, want 409", response.status)
	}
	if body := env.one(
		t,
		`SELECT body_sv FROM info_sections WHERE id = '6f1e2b4a-0000-4000-8000-000000001543'`,
	); body != "Text" {
		t.Errorf("stored body = %q, want the script stripped", body)
	}
	// A hero that isn't first is invalid input.
	bad := save(3)
	bad["sections"] = []map[string]any{
		{"id": "6f1e2b4a-0000-4000-8000-000000001543", "style": "text"},
		{"id": hero, "style": "hero"},
	}
	if response := env.call(
		t,
		env.as(2, apinames.InfoPageUpdate),
		http.MethodPut,
		path,
		bad,
	); response.status != http.StatusUnprocessableEntity {
		t.Errorf("hero second: %d, want 422", response.status)
	}

	image := form{files: map[string][]formFile{"file": {pngFile}}}
	env.check(t, []accessCase{
		{anonymous, http.MethodPost, path + "/images", image, denied},
		{env.as(2), http.MethodPost, path + "/images", image, denied},
		{
			env.as(2, "info:page:authz-section-page:update"),
			http.MethodPost,
			path + "/images",
			image,
			ok,
		},
	})
	env.check(t, env.gate(http.MethodDelete, path, nil, ok, apinames.InfoPageDelete))
}

func TestAlertAccess(t *testing.T) {
	env := requireDB(t)
	alert := map[string]any{"severity": "info", "messageSv": "Authz", "messageEn": "Authz"}
	env.check(t, env.gate(http.MethodPost, "/alerts", alert, ok, apinames.AlertManage))
	id := env.one(t, `SELECT id::text FROM alerts WHERE message_sv = 'Authz'`)
	env.check(t, []accessCase{
		{anonymous, http.MethodPost, "/alerts/" + id + "/dismiss", nil, denied},
		{env.as(2), http.MethodPost, "/alerts/" + id + "/dismiss", nil, ok},
		// Dismissing twice is fine; an alert that doesn't exist is a 404.
		{env.as(2), http.MethodPost, "/alerts/" + id + "/dismiss", nil, ok},
		{env.as(2), http.MethodPost, "/alerts/" + missingID + "/dismiss", nil, hidden},
	})
	env.check(t, env.gate(http.MethodDelete, "/alerts/"+id, nil, ok, apinames.AlertManage))
	env.check(t, []accessCase{
		{env.as(1, apinames.AlertManage), http.MethodDelete, "/alerts/" + id, nil, hidden},
		{env.as(1, apinames.AlertManage), http.MethodDelete, "/alerts/" + missingID, nil, hidden},
	})
}

// missingID is a well-formed id nothing has.
const missingID = "00000000-0000-0000-0000-000000000000"

func TestElectionAccess(t *testing.T) {
	env := requireDB(t)
	election := map[string]any{
		"committeeId": env.one(t, `SELECT id::text FROM committees ORDER BY short_name LIMIT 1`),
		"markdownSv":  "Authz election", "link": "https://example.com/vote",
		"expiresAt": time.Now().Add(7 * 24 * time.Hour),
	}
	env.check(t, env.gate(http.MethodPost, "/elections", election, ok, apinames.ElectionCreate))
	path := "/elections/" + env.one(
		t,
		`SELECT id::text FROM elections WHERE markdown_sv = 'Authz election'`,
	)
	env.check(t, env.gate(http.MethodPut, path, election, ok, apinames.ElectionUpdate))
	env.check(t, env.gate(http.MethodDelete, path, nil, ok, apinames.ElectionDelete))
}

func TestGoverningDocumentAccess(t *testing.T) {
	env := requireDB(t)
	doc := map[string]any{
		"title": "Authz policy",
		"url":   "https://example.com/p.pdf",
		"type":  "POLICY",
	}
	env.check(
		t,
		env.gate(http.MethodGet, "/governing-documents", nil, ok, apinames.GoverningDocumentRead),
	)
	env.check(
		t,
		env.gate(http.MethodPost, "/governing-documents", doc, ok, apinames.GoverningDocumentWrite),
	)
	path := "/governing-documents/" + env.one(
		t,
		`SELECT id::text FROM documents WHERE title = 'Authz policy'`,
	)
	env.check(t, env.gate(http.MethodGet, path, nil, ok, apinames.GoverningDocumentRead))
	env.check(t, env.gate(http.MethodPut, path, doc, ok, apinames.GoverningDocumentWrite))
	env.check(t, env.gate(http.MethodDelete, path, nil, ok, apinames.GoverningDocumentWrite))
}

func TestCafeAccess(t *testing.T) {
	env := requireDB(t)
	env.check(
		t,
		env.gate(http.MethodPut, "/cafe/ciabattas/2030/10", map[string]any{"name": "Authz"}, ok,
			apinames.CafeEditCiabattas),
	)

	// Signing up for a shift: any member, for themselves; putting someone
	// else on one needs cafe:edit_workers.
	next := time.Now().AddDate(0, 0, 7)
	date := next.Format(time.DateOnly)
	own := map[string]any{"date": date, "timeSlot": "SHIFT_2"}
	other := map[string]any{
		"date":      date,
		"timeSlot":  "SHIFT_3",
		"studentId": env.members[3].StudentID,
	}
	env.check(t, []accessCase{
		{anonymous, http.MethodPost, "/cafe/shifts/toggle", own, denied},
		{env.as(2), http.MethodPost, "/cafe/shifts/toggle", own, ok},
		{env.as(2), http.MethodPost, "/cafe/shifts/toggle", other, denied},
		{env.as(2, apinames.CafeEditWorkers), http.MethodPost, "/cafe/shifts/toggle", other, ok},
	})

	// Weeks further than two ahead need cafe:see_all_weeks.
	far := time.Now().AddDate(0, 0, 60)
	year, week := far.ISOWeek()
	farPath := fmt.Sprintf("/cafe/schedule?year=%d&week=%d", year, week)
	env.check(t, []accessCase{
		{env.as(2), http.MethodGet, "/cafe/schedule", nil, ok},
		{env.as(2), http.MethodGet, farPath, nil, denied},
		{env.as(2, apinames.CafeSeeAllWeeks), http.MethodGet, farPath, nil, ok},
	})
}

func TestBookingAccess(t *testing.T) {
	env := requireDB(t)
	env.check(t, env.gate(http.MethodGet, "/bookable-categories", nil, ok, apinames.BookableRead))
	env.check(
		t,
		env.gate(http.MethodPost, "/bookable-categories", map[string]any{"nameSv": "Authz cat"},
			ok, apinames.BookableCreate),
	)
	category := env.one(t, `SELECT id::text FROM bookable_categories WHERE name_sv = 'Authz cat'`)
	env.check(t, env.gate(http.MethodPut, "/bookable-categories/"+category,
		map[string]any{"nameSv": "Authz cat"}, ok, apinames.BookableUpdate))
	bookable := map[string]any{"nameSv": "Authz room", "isDisabled": false, "categoryId": category}
	env.check(t, env.gate(http.MethodGet, "/bookables", nil, ok, apinames.BookableRead))
	env.check(t, env.gate(http.MethodPost, "/bookables", bookable, ok, apinames.BookableCreate))
	bookableID := env.one(t, `SELECT id::text FROM bookables WHERE name_sv = 'Authz room'`)
	env.check(t, env.gate(http.MethodGet, "/bookables/"+bookableID, nil, ok, apinames.BookableRead))
	env.check(
		t,
		env.gate(http.MethodPut, "/bookables/"+bookableID, bookable, ok, apinames.BookableUpdate),
	)
	env.check(t, env.gate(http.MethodGet, "/booking-doors", nil, ok, apinames.BookingRequestCreate))

	start := time.Now().Add(10 * 24 * time.Hour).Truncate(time.Hour)
	request := func(event string) map[string]any {
		return map[string]any{
			"event": event,
			"start": start,
			"end":   start.Add(2 * time.Hour),
			"bookableIds": []string{
				bookableID,
			},
			"accessDoors":     []string{},
			"accessMemberIds": []string{},
		}
	}
	// Member 1 books; they may edit and delete their own request.
	env.check(t, env.gate(http.MethodPost, "/booking-requests", request("Authz booking"), ok,
		apinames.BookingRequestCreate))
	path := "/booking-requests/" + env.one(t,
		`SELECT id::text FROM booking_requests WHERE event = 'Authz booking'`)
	env.check(
		t,
		env.gate(http.MethodGet, "/booking-requests", nil, ok, apinames.BookingRequestRead),
	)
	env.check(t, env.gate(http.MethodGet, path, nil, ok, apinames.BookingRequestRead))
	env.check(t, env.gate(http.MethodGet, "/booking-requests/review-queue", nil, ok,
		apinames.BookingRequestUpdate))
	env.check(t, []accessCase{
		{anonymous, http.MethodPut, path, request("Authz booking"), denied},
		{env.as(2), http.MethodPut, path, request("Authz booking"), denied},
		{env.as(1), http.MethodPut, path, request("Authz booking"), ok},
		{
			env.as(2, apinames.BookingRequestUpdate),
			http.MethodPut,
			path,
			request("Authz booking"),
			ok,
		},
	})
	env.check(t, env.gate(http.MethodPost, path+"/accept", nil, ok, apinames.BookingRequestUpdate))
	env.check(t, env.gate(http.MethodPost, path+"/reject", nil, ok, apinames.BookingRequestUpdate))
	env.check(t, []accessCase{
		{anonymous, http.MethodDelete, path, nil, denied},
		{env.as(2), http.MethodDelete, path, nil, denied},
		{env.as(1), http.MethodDelete, path, nil, ok},
	})
	withAccess := request("Authz booking 2")
	withAccess["accessMemberIds"] = []string{env.members[3].ID}
	env.mustCall(t, env.as(1, apinames.BookingRequestCreate), http.MethodPost, "/booking-requests",
		withAccess)
	secondID := env.one(t, `SELECT id::text FROM booking_requests WHERE event = 'Authz booking 2'`)
	second := "/booking-requests/" + secondID

	// The access lists are only for the booker and booking_request:update
	// holders, on both the single request and the list.
	for _, tc := range []struct {
		as   caller
		want bool
	}{
		{env.as(2, apinames.BookingRequestRead), false},
		{env.as(1, apinames.BookingRequestRead), true},
		{env.as(2, apinames.BookingRequestRead, apinames.BookingRequestUpdate), true},
	} {
		var one struct {
			AccessMembers []any `json:"accessMembers"`
		}
		env.mustCall(t, tc.as, http.MethodGet, second, nil).decode(t, &one)
		if got := len(one.AccessMembers) > 0; got != tc.want {
			t.Errorf("GET %s as %s: access members shown %v, want %v",
				second, tc.as.label, got, tc.want)
		}
		var list []struct {
			ID            string `json:"id"`
			AccessMembers []any  `json:"accessMembers"`
		}
		env.mustCall(t, tc.as, http.MethodGet, "/booking-requests", nil).decode(t, &list)
		found := false
		for _, r := range list {
			if r.ID != secondID {
				continue
			}
			found = true
			if got := len(r.AccessMembers) > 0; got != tc.want {
				t.Errorf("GET /booking-requests as %s: access members shown %v, want %v",
					tc.as.label, got, tc.want)
			}
		}
		if !found {
			t.Errorf("GET /booking-requests as %s: %s missing", tc.as.label, secondID)
		}
	}

	env.check(t, []accessCase{
		{env.as(2, apinames.BookingRequestDelete), http.MethodDelete, second, nil, ok},
	})
}

func TestNotificationAccess(t *testing.T) {
	env := requireDB(t)
	settings := map[string]any{
		"subscriptions": []string{}, "pushSubscriptions": []string{},
		"subscribedTagIds": []string{},
	}
	for _, operation := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/notifications", nil},
		{http.MethodGet, "/notifications/unread-count", nil},
		{http.MethodPost, "/notifications/mark-read", nil},
		{http.MethodDelete, "/notifications", nil},
		{http.MethodGet, "/notification-settings", nil},
		{http.MethodPut, "/notification-settings", settings},
		{http.MethodPut, "/notifications/push-token", map[string]any{"token": "ExponentPushToken[authz]"}},
		{http.MethodGet, "/me/tickets", nil},
	} {
		env.check(t, []accessCase{
			{anonymous, operation.method, operation.path, operation.body, denied},
			{env.as(2), operation.method, operation.path, operation.body, ok},
		})
	}
	env.check(t, []accessCase{{anonymous, http.MethodGet, "/me", nil, ok}})
}

func TestAnnouncementAccess(t *testing.T) {
	env := requireDB(t)
	body := map[string]any{"title": "Authz announcement", "link": "/news"}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(),
			`DELETE FROM notifications WHERE title = 'Authz announcement'`)
	})
	var cases []accessCase
	cases = append(
		cases,
		env.gate(http.MethodPost, "/announcements", body, ok, apinames.NotificationSend)...)
	cases = append(cases,
		env.gate(http.MethodGet, "/announcements/audience", nil, ok, apinames.NotificationSend)...)
	env.check(t, cases)

	// Go decides what a link may be, not the form.
	for _, link := range []string{"//evil.example", "javascript:alert(1)"} {
		response := env.call(
			t,
			env.as(1, apinames.NotificationSend),
			http.MethodPost,
			"/announcements",
			map[string]any{"title": "Authz announcement", "link": link},
		)
		if response.status != http.StatusUnprocessableEntity {
			t.Errorf("announcement linking %q: %d, want 422", link, response.status)
		}
	}
}

// A settings save that fails part-way (here a tag that doesn't exist, which
// only the database rejects) leaves the previous settings as they were.
func TestNotificationSettingsAtomic(t *testing.T) {
	env := requireDB(t)
	member := env.as(4)
	before := map[string]any{
		"subscriptions": []string{"LIKE"}, "pushSubscriptions": []string{"LIKE"},
		"subscribedTagIds": []string{},
	}
	env.mustCall(t, member, http.MethodPut, "/notification-settings", before)

	broken := map[string]any{
		"subscriptions": []string{"COMMENT"}, "pushSubscriptions": []string{},
		"subscribedTagIds": []string{"00000000-0000-0000-0000-000000000000"},
	}
	if response := env.call(
		t,
		member,
		http.MethodPut,
		"/notification-settings",
		broken,
	); response.status < 400 {
		t.Fatalf("save with a missing tag: %d %s", response.status, response.body)
	}

	var got struct {
		Subscriptions     []string `json:"subscriptions"`
		PushSubscriptions []string `json:"pushSubscriptions"`
	}
	env.mustCall(t, member, http.MethodGet, "/notification-settings", nil).decode(t, &got)
	if !slices.Equal(got.Subscriptions, []string{"LIKE"}) ||
		!slices.Equal(got.PushSubscriptions, []string{"LIKE"}) {
		t.Fatalf("settings after a failed save = %+v, want the earlier LIKE/LIKE", got)
	}
}

func TestAdminAccess(t *testing.T) {
	env := requireDB(t)
	env.check(t, env.gate(http.MethodGet, "/admin-settings", nil, ok, apinames.AdminSettingsRead))
	env.check(t, env.gate(http.MethodPut, "/admin-settings/authz", map[string]any{"value": "x"}, ok,
		apinames.AdminSettingsUpdate))
	env.check(
		t,
		env.gate(http.MethodDelete, "/admin-settings/authz", nil, ok, apinames.AdminSettingsDelete),
	)

	// Shlink isn't configured here, so an allowed call fails upstream.
	link := map[string]any{"url": "https://example.com", "slug": "authz", "tags": []string{}}
	env.check(t, env.gate(http.MethodGet, "/links", nil, allowed, apinames.AdminShlinkRead))
	env.check(t, env.gate(http.MethodGet, "/links/tags", nil, allowed, apinames.AdminShlinkRead))
	env.check(t, env.gate(http.MethodGet, "/links/domains", nil, allowed, apinames.AdminShlinkRead))
	env.check(t, env.gate(http.MethodPost, "/links", link, allowed, apinames.AdminShlinkCreate))
	env.check(t, env.gate(http.MethodPut, "/links/authz",
		map[string]any{"url": "https://example.com", "tags": []string{}}, allowed,
		apinames.AdminShlinkUpdate))
	env.check(
		t,
		env.gate(http.MethodDelete, "/links", map[string]any{"shortCodes": []string{"authz"}},
			allowed, apinames.AdminShlinkDelete),
	)

	// Search isn't configured either.
	env.check(t, env.gate(http.MethodPost, "/search/sync", nil, unavailable, apinames.CoreAdmin))
	// Searching is public; the service leaves members out for anonymous callers.
	for _, path := range []string{"/search?query=x&indexes=songs", "/search/per-index?query=x&indexes=songs"} {
		env.check(t, []accessCase{{anonymous, http.MethodGet, path, nil, unavailable}})
	}
}

func TestFileAccess(t *testing.T) {
	env := requireDB(t)
	upload := form{files: map[string][]formFile{"file": {pngFile}}}
	env.check(t, env.gate(http.MethodGet, "/files", nil, ok, apinames.FileFilesRead))
	env.check(t, env.gate(http.MethodPost, "/files", upload, ok, apinames.FileFilesCreate))
	env.check(t, env.gate(http.MethodDelete, "/files?key=public/miscellaneous/x.png", nil, allowed,
		apinames.FileFilesDelete))
	env.check(t, []accessCase{
		{anonymous, http.MethodGet, "/files/x.png", nil, denied},
		{env.as(2), http.MethodGet, "/files/x.png", nil, allowed},
	})

	year := time.Now().Year()
	meetings := fmt.Sprintf("/meeting-documents?type=board-meeting&year=%d", year)
	srd := fmt.Sprintf("/meeting-documents?type=SRD-meeting&year=%d", year)
	env.check(t, env.gate(http.MethodGet, meetings, nil, ok, apinames.FileDocumentsRead))
	// SRD documents live in the files bucket.
	env.check(t, []accessCase{
		{env.as(2, apinames.FileDocumentsRead), http.MethodGet, srd, nil, denied},
		{
			env.as(2, apinames.FileDocumentsRead, apinames.FileFilesRead),
			http.MethodGet,
			srd,
			nil,
			ok,
		},
	})
	meetingUpload := func(kind string) form {
		return form{
			fields: map[string]string{
				"type":   kind,
				"year":   fmt.Sprint(year),
				"folder": "S01",
				"name":   "x",
			},
			files: map[string][]formFile{"file": {pngFile}},
		}
	}
	env.check(t, env.gate(http.MethodPost, "/meeting-documents", meetingUpload("meeting"), ok,
		apinames.FileDocumentsCreate))
	env.check(t, []accessCase{
		{
			env.as(2, apinames.FileDocumentsCreate), http.MethodPost, "/meeting-documents",
			meetingUpload("srd"), denied,
		},
		{
			env.as(2, apinames.FileFilesCreate), http.MethodPost, "/meeting-documents",
			meetingUpload("srd"), ok,
		},
	})
	// A folder upload, and its check for existing files.
	bulk := func(kind string) form {
		return form{
			fields: map[string]string{"type": kind, "year": fmt.Sprint(year), "paths": "S02/x.png"},
			files:  map[string][]formFile{"files": {pngFile}},
		}
	}
	conflicts := map[string]any{"type": "meeting", "year": year, "paths": []string{"S02/x.png"}}
	env.check(t, env.gate(http.MethodPost, "/meeting-documents/bulk/conflicts", conflicts, ok,
		apinames.FileDocumentsCreate))
	env.check(t, env.gate(http.MethodPost, "/meeting-documents/bulk", bulk("meeting"), ok,
		apinames.FileDocumentsCreate))
	env.check(t, []accessCase{
		{
			env.as(2, apinames.FileDocumentsCreate),
			http.MethodPost,
			"/meeting-documents/bulk",
			bulk("srd"),
			denied,
		},
		{
			env.as(2, apinames.FileFilesCreate),
			http.MethodPost,
			"/meeting-documents/bulk",
			bulk("srd"),
			ok,
		},
	})
	env.check(t, env.gate(http.MethodDelete,
		fmt.Sprintf("/meeting-documents?type=board-meeting&key=public/%d/S01/x.png", year), nil,
		allowed, apinames.FileDocumentsDelete))
	rename := map[string]string{"name": "y.png", "group": "Motion"}
	env.check(t, env.gate(http.MethodPut,
		fmt.Sprintf("/meeting-documents?type=board-meeting&key=public/%d/S01/x.png", year), rename,
		ok, apinames.FileDocumentsUpdate))
	// The files bucket's SRD files need that bucket's update policy.
	srdFile := fmt.Sprintf("/meeting-documents?type=SRD-meeting&key=public/srd/%d/SRD1/x.png", year)
	env.check(t, []accessCase{
		{env.as(2, apinames.FileDocumentsUpdate), http.MethodPut, srdFile, rename, denied},
		{env.as(2, apinames.FileFilesUpdate), http.MethodPut, srdFile, rename, ok},
	})

	profiles := fmt.Sprintf("/requirement-profiles?year=%d", year)
	env.check(t, env.gate(http.MethodGet, profiles, nil, ok, apinames.FileFilesRead))
	env.check(
		t,
		env.gate(http.MethodGet, "/requirement-profiles/folders", nil, ok, apinames.FileFilesRead),
	)
	env.check(t, env.gate(http.MethodPost, "/requirement-profiles", form{
		fields: map[string]string{"year": fmt.Sprint(year), "folder": "cpu", "name": "x"},
		files:  map[string][]formFile{"file": {pngFile}},
	}, ok, apinames.FileFilesCreate))
	env.check(
		t,
		env.gate(http.MethodDelete, "/requirement-profiles?key=public/kravprofiler/x.png", nil,
			allowed, apinames.FileFilesDelete),
	)

	env.check(t, env.gate(http.MethodGet, "/albums", nil, ok, apinames.FileAlbumsRead))
	env.check(
		t,
		env.gate(http.MethodGet, "/albums/no-such-album", nil, allowed, apinames.FileAlbumsRead),
	)
	// Creating an album needs gallery:create and the bucket's create policy.
	album := form{
		fields: map[string]string{"title": "Authz", "date": "2030-01-01"},
		files:  map[string][]formFile{"files": {pngFile}},
	}
	env.check(t, []accessCase{
		{anonymous, http.MethodPost, "/albums", album, denied},
		{env.as(1, apinames.GalleryCreate), http.MethodPost, "/albums", album, denied},
		{env.as(1, apinames.FileAlbumsCreate), http.MethodPost, "/albums", album, denied},
		{
			env.as(1, apinames.GalleryCreate, apinames.FileAlbumsCreate),
			http.MethodPost, "/albums", album, ok,
		},
	})
	details := map[string]any{
		"title": "Authz", "date": "2030-01-01", "photographers": []string{}, "editors": []string{},
	}
	env.check(
		t,
		env.gate(http.MethodPut, "/albums/authz-2030", details, ok, apinames.GalleryUpdate),
	)
	env.check(t, env.gate(http.MethodDelete, "/albums/authz-2030", nil, ok, apinames.GalleryDelete))
}

func TestTicketAccess(t *testing.T) {
	env := requireDB(t)
	env.mustCall(
		t,
		env.as(1, apinames.EventCreate),
		http.MethodPost,
		"/events",
		eventBody("Authz party"),
	)
	eventID := env.one(t, `SELECT id::text FROM events WHERE title_sv = 'Authz party'`)
	opens := time.Now().Add(24 * time.Hour)
	release := map[string]any{
		"eventId": eventID, "title": "Authz tickets", "quantity": 10,
		"opensAt": opens, "closesAt": opens.Add(time.Hour),
	}
	env.check(t, env.gate(http.MethodPost, "/ticket-releases", release, ok, apinames.WebshopCreate))
	path := "/ticket-releases/" + env.one(
		t,
		`SELECT id::text FROM ticket_release WHERE title = 'Authz tickets'`,
	)
	env.check(t, env.gate(http.MethodPut, path, map[string]any{
		"title": "Authz tickets", "quantity": 12,
		"closesAt": opens.Add(time.Hour),
	}, ok, apinames.WebshopManage))
	env.check(t, env.gate(http.MethodGet, path+"/roster", nil, ok, apinames.WebshopManage))
	// Nobody has requested a ticket, so a check-in that passes the
	// authorization check is refused with a 404 instead.
	checkIn := path + "/roster/" + env.members[2].StudentID + "/check-in"
	env.check(t, env.gate(http.MethodPost, checkIn, nil, allowed, apinames.WebshopManage))
	env.check(t, env.gate(http.MethodDelete, checkIn, nil, allowed, apinames.WebshopManage))
	env.check(t, env.gate(http.MethodGet, "/ticket-releases?includeExpired=true", nil, ok,
		apinames.WebshopCreate))

	// The release hasn't opened, so a member's own actions are refused - but
	// not by the authorization check.
	for _, op := range []struct{ method, path string }{
		{http.MethodPost, path + "/request"},
		{http.MethodGet, path + "/request"},
		{http.MethodDelete, path + "/request"},
		{http.MethodPost, path + "/accept"},
	} {
		env.check(t, []accessCase{
			{anonymous, op.method, op.path, nil, denied},
			{env.as(2), op.method, op.path, nil, allowed},
		})
	}
}

// TestNoAnonymousWrites sends every write operation, with placeholder path
// parameters and an empty body, as an anonymous caller: none may succeed or
// fail with a server error. It catches a new operation that forgets its
// authorization check; the cases above check each one properly.
func TestNoAnonymousWrites(t *testing.T) {
	env := requireDB(t)
	for path, item := range openAPI(t).Paths {
		for method, op := range map[string]any{
			http.MethodPost: item.Post, http.MethodPut: item.Put, http.MethodDelete: item.Delete,
		} {
			if isNil(op) {
				continue
			}
			concrete := placeholderPath(path)
			response := env.call(t, anonymous, method, concrete, map[string]any{})
			if response.status < 300 || response.status >= 500 {
				t.Errorf("%s %s as anonymous: got %d: %s", method, concrete, response.status,
					truncate(response.body))
			}
		}
	}
}

func isNil(op any) bool {
	switch o := op.(type) {
	case nil:
		return true
	default:
		return fmt.Sprint(o) == "<nil>"
	}
}

// placeholderPath fills every {param} with a value of the right shape.
func placeholderPath(path string) string {
	replacements := map[string]string{
		"{year}": "2030", "{week}": "10", "{page}": "1", "{numberOnPage}": "1",
		"{studentId}": "ab1234cd-s",
	}
	for k, v := range replacements {
		path = strings.ReplaceAll(path, k, v)
	}
	for strings.Contains(path, "{") {
		start := strings.Index(path, "{")
		end := strings.Index(path, "}")
		path = path[:start] + "00000000-0000-0000-0000-000000000000" + path[end+1:]
	}
	return path
}

// TestPublicReads checks that what anyone may read stays readable without
// signing in.
func TestPublicReads(t *testing.T) {
	env := requireDB(t)
	article := env.one(
		t,
		`SELECT slug FROM articles WHERE removed_at IS NULL AND published_datetime <= now() LIMIT 1`,
	)
	event := env.one(t, `SELECT slug FROM events WHERE removed_at IS NULL LIMIT 1`)
	committee := env.one(
		t,
		`SELECT short_name FROM committees WHERE short_name IS NOT NULL LIMIT 1`,
	)
	position := env.one(t, `SELECT id FROM positions LIMIT 1`)
	for _, p := range []string{
		"/alarm", "/alerts", "/articles", "/articles/" + article, "/board", "/cafe/opening-hours",
		"/committees", "/committees/" + committee, "/custom-authors", "/elections", "/events",
		"/events/" + event, "/events.ics", "/nollning/current", "/nollning/events.ics",
		"/nollning/phadder-groups", "/nollning/seasons", "/positions", "/positions/" + position,
		"/tags", "/ticket-releases", "/me",
	} {
		env.check(t, []accessCase{{anonymous, http.MethodGet, p, nil, ok}})
	}
}

// GET /positions carries each position's committee, which /positions groups
// by.
func TestPositionsListCarriesCommittee(t *testing.T) {
	env := requireDB(t)
	id := env.one(t, `SELECT id FROM positions WHERE committee_id IS NOT NULL LIMIT 1`)
	shortName := env.one(
		t,
		`SELECT c.short_name FROM positions p JOIN committees c ON c.id = p.committee_id WHERE p.id = $1`,
		id,
	)
	var positions []struct {
		ID        string `json:"id"`
		Committee *struct {
			Name      string `json:"name"`
			ShortName string `json:"shortName"`
		} `json:"committee"`
	}
	env.mustCall(t, anonymous, http.MethodGet, "/positions", nil).decode(t, &positions)
	for _, p := range positions {
		if p.ID != id {
			continue
		}
		if p.Committee == nil || p.Committee.ShortName != shortName || p.Committee.Name == "" {
			t.Fatalf("position %s: committee %+v, want %s", id, p.Committee, shortName)
		}
		return
	}
	t.Fatalf("position %s not listed", id)
}
