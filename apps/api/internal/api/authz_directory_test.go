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

func profileBody() map[string]any {
	return map[string]any{"firstName": "Test", "lastName": "Person", "birthDate": "2001-05-04"}
}

func TestMemberAccess(t *testing.T) {
	env := requireDB(t)
	self := env.members[2].StudentID
	path := "/members/" + self

	// Writes: the member themselves, or core:member:update.
	for _, operation := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, path, profileBody()},
		{http.MethodPut, path + "/food-preference", map[string]any{"foodPreference": "Vegan"}},
		{http.MethodPut, path + "/language", map[string]any{"language": "en"}},
		{http.MethodPut, path + "/picture", form{files: map[string][]formFile{"image": {pngFile}}}},
		{http.MethodDelete, path + "/picture", nil},
	} {
		env.check(t, []accessCase{
			{anonymous, operation.method, operation.path, operation.body, denied},
			{env.as(1), operation.method, operation.path, operation.body, denied},
			{env.as(2), operation.method, operation.path, operation.body, ok},
			{
				env.as(1, apinames.MemberUpdate),
				operation.method,
				operation.path,
				operation.body,
				ok,
			},
		})
	}

	// Reads are for signed-in members.
	for _, p := range []string{"/members", path, "/medals"} {
		env.check(t, []accessCase{
			{anonymous, http.MethodGet, p, nil, denied},
			{env.as(1), http.MethodGet, p, nil, ok},
		})
	}
	// The medal CSV is for whoever reports medals.
	env.check(t, env.gate(http.MethodGet, "/medals.csv", nil, ok, apinames.MedalsManage))

	// Email, birth date and food preference only for the member themselves
	// or with the policy that reveals them. The writes above left a food
	// preference set.
	for _, tc := range []struct {
		as                caller
		email, born, food bool
	}{
		{env.as(1), false, false, false},
		{env.as(1, apinames.MemberSeeEmail), true, false, false},
		{env.as(1, apinames.MemberUser), false, true, false},
		{env.as(1, apinames.MemberUpdate), false, false, true},
		{env.as(2), true, true, true},
	} {
		var profile map[string]any
		env.mustCall(t, tc.as, http.MethodGet, path, nil).decode(t, &profile)
		_, hasEmail := profile["email"]
		_, hasBirth := profile["birthDate"]
		_, hasFood := profile["foodPreference"]
		if hasEmail != tc.email || hasBirth != tc.born || hasFood != tc.food {
			t.Errorf("GET %s as %s: email %v, birthDate %v, foodPreference %v; want %v, %v, %v",
				path, tc.as.label, hasEmail, hasBirth, hasFood, tc.email, tc.born, tc.food)
		}
	}

	// Birthdays on the home page need member:user.
	var none, some []map[string]any
	env.mustCall(t, env.as(1), http.MethodGet, "/members?birthdayToday=true", nil).decode(t, &none)
	if len(none) != 0 {
		t.Errorf("birthdays without member:user: got %d, want none", len(none))
	}
	env.mustCall(t, env.as(1, apinames.MemberUser), http.MethodGet, "/members?birthdayToday=true", nil).
		decode(t, &some)
	if len(some) == 0 {
		t.Errorf("birthdays with member:user: got none (the seed gives some members today)")
	}

	// Door access is only shown to the member themselves.
	var doors []any
	env.mustCall(t, env.as(1, apinames.DoorRead), http.MethodGet, path+"/door-access", nil).
		decode(t, &doors)
	if len(doors) != 0 {
		t.Errorf("someone else's door access: got %d entries, want none", len(doors))
	}

	env.check(t, env.gate(http.MethodPost, path+"/ping", nil, ok, apinames.MemberPing))
}

func TestMemberNamesAreNormalized(t *testing.T) {
	env := requireDB(t)
	path := "/members/" + env.members[3].StudentID
	body := profileBody()
	body["firstName"] = " Anna  Maria "
	body["lastName"] = "Berg Ek\t"
	body["nickname"] = "Annis "

	var saved, read map[string]any
	env.mustCall(t, env.as(3), http.MethodPut, path, body).decode(t, &saved)
	env.mustCall(t, env.as(3), http.MethodGet, path, nil).decode(t, &read)
	for _, profile := range []map[string]any{saved, read} {
		for field, want := range map[string]string{
			"firstName": "Anna Maria", "lastName": "Berg Ek", "nickname": "Annis",
		} {
			if profile[field] != want {
				t.Errorf("%s: got %q, want %q", field, profile[field], want)
			}
		}
	}
}

func TestBirthdayWishAccess(t *testing.T) {
	env := requireDB(t)
	receiver := env.members[2]
	path := "/members/" + receiver.StudentID + "/birthday-wish"

	previous := env.one(
		t,
		`SELECT coalesce(birth_date::text, '') FROM members WHERE id = $1`,
		receiver.ID,
	)
	t.Cleanup(func() {
		_, err := env.pool.Exec(
			context.Background(),
			`UPDATE members SET birth_date = nullif($2, '')::date WHERE id = $1`,
			receiver.ID,
			previous,
		)
		if err != nil {
			t.Errorf("restore birth date: %v", err)
		}
	})
	// setBirthday moves the receiver's birthday daysFromToday from today in
	// Sweden. 24 years back is a leap year too, so 29 February survives.
	setBirthday := func(daysFromToday int) {
		t.Helper()
		_, err := env.pool.Exec(context.Background(),
			`UPDATE members SET birth_date = (now() AT TIME ZONE 'Europe/Stockholm')::date
				- interval '24 years' + make_interval(days => $2) WHERE id = $1`,
			receiver.ID, daysFromToday)
		if err != nil {
			t.Fatalf("set birth date: %v", err)
		}
	}

	// The receiver gets pings, so a wish that's sent shows up as a
	// notification; a previous run's wishes and notifications are cleared.
	hadPing := env.one(t, `SELECT (count(*) > 0)::text FROM subscription_settings
		WHERE member_id = $1 AND type = 'PING'`, receiver.ID)
	clearWishes := func() {
		_, err := env.pool.Exec(context.Background(),
			`WITH wishes AS (DELETE FROM birthday_wishes WHERE receiver_member_id = $1)
			DELETE FROM notifications WHERE member_id = $1 AND type = 'BIRTHDAY_WISH'`,
			receiver.ID)
		if err != nil {
			t.Fatalf("clear birthday wishes: %v", err)
		}
	}
	clearWishes()
	_, err := env.pool.Exec(context.Background(),
		`INSERT INTO subscription_settings (member_id, type) VALUES ($1, 'PING')
		ON CONFLICT (member_id, type) DO NOTHING`, receiver.ID)
	if err != nil {
		t.Fatalf("subscribe receiver to pings: %v", err)
	}
	t.Cleanup(func() {
		clearWishes()
		if hadPing == "false" {
			_, err := env.pool.Exec(context.Background(),
				`DELETE FROM subscription_settings WHERE member_id = $1 AND type = 'PING'`,
				receiver.ID)
			if err != nil {
				t.Errorf("restore ping setting: %v", err)
			}
		}
	})

	notified := func() string {
		t.Helper()
		return env.one(t, `SELECT count(*)::text FROM notifications
			WHERE member_id = $1 AND type = 'BIRTHDAY_WISH'`, receiver.ID)
	}
	wish := func(as caller) (status int, sent bool) {
		t.Helper()
		response := env.call(t, as, http.MethodPost, path, nil)
		if response.status == http.StatusOK {
			var result struct {
				Sent bool `json:"sent"`
			}
			response.decode(t, &result)
			sent = result.Sent
		}
		return response.status, sent
	}
	canWish := func(as caller) bool {
		t.Helper()
		var profile struct {
			CanSendBirthdayWish bool `json:"canSendBirthdayWish"`
		}
		env.mustCall(t, as, http.MethodGet, "/members/"+receiver.StudentID, nil).
			decode(t, &profile)
		return profile.CanSendBirthdayWish
	}
	sender := env.as(1, apinames.MemberPing)

	setBirthday(0)
	for _, tc := range []struct {
		as   caller
		want bool
	}{
		{sender, true},
		{env.as(1), false},
		{env.as(2, apinames.MemberPing), false},
	} {
		if got := canWish(tc.as); got != tc.want {
			t.Errorf("canSendBirthdayWish as %s: got %v, want %v", tc.as.label, got, tc.want)
		}
	}

	env.check(t, env.gate(http.MethodPost, path, nil, ok, apinames.MemberPing))
	if got := notified(); got != "1" {
		t.Errorf("wish notifications: got %s, want 1", got)
	}
	if status, sent := wish(sender); status != http.StatusOK || sent {
		t.Errorf("repeat wish: got %d sent %v, want 200 sent false", status, sent)
	}
	if got := notified(); got != "1" {
		t.Errorf("repeat wish notifications: got %s, want 1", got)
	}

	// Deleting the notification doesn't let the same sender wish again.
	id := env.one(t, `SELECT id::text FROM notifications
		WHERE member_id = $1 AND type = 'BIRTHDAY_WISH'`, receiver.ID)
	env.mustCall(t, env.as(2), http.MethodDelete, "/notifications?ids="+id, nil)
	if status, sent := wish(sender); status != http.StatusOK || sent {
		t.Errorf("wish after delete: got %d sent %v, want 200 sent false", status, sent)
	}
	if got := notified(); got != "0" {
		t.Errorf("wish after delete notifications: got %s, want 0", got)
	}
	if got := env.one(t, `SELECT count(*)::text FROM birthday_wishes
		WHERE sender_member_id = $1 AND receiver_member_id = $2`,
		sender.identity.MemberID, receiver.ID); got != "1" {
		t.Errorf("birthday wishes recorded: got %s, want 1", got)
	}

	if status, _ := wish(env.as(2, apinames.MemberPing)); status != http.StatusUnprocessableEntity {
		t.Errorf("wishing yourself: got %d, want 422", status)
	}

	setBirthday(1)
	if canWish(sender) {
		t.Error("canSendBirthdayWish on another day: got true, want false")
	}
	if status, _ := wish(sender); status != http.StatusUnprocessableEntity {
		t.Errorf("wishing on another day: got %d, want 422", status)
	}
}

func TestCommitteeAccess(t *testing.T) {
	env := requireDB(t)
	shortName := env.one(
		t,
		`SELECT short_name FROM committees WHERE short_name IS NOT NULL ORDER BY short_name LIMIT 1`,
	)
	committee := "/committees/" + shortName
	env.check(
		t,
		env.gate(
			http.MethodPut,
			committee,
			map[string]any{"nameSv": "Authz", "isBannerTextLight": false},
			ok,
			apinames.CommitteeUpdate,
		),
	)
	markdown := map[string]any{"markdownSv": "Text"}
	env.check(
		t,
		env.gate(http.MethodPut, committee+"/about", markdown, ok, apinames.CommitteeUpdate),
	)
	env.check(
		t,
		env.gate(http.MethodPut, committee+"/links", markdown, ok, apinames.CommitteeUpdate),
	)

	position := "/positions/" + env.one(t, `SELECT id FROM positions ORDER BY id LIMIT 1`)
	env.check(t, env.gate(http.MethodPut, position,
		map[string]any{"nameSv": "Authz", "active": true, "boardMember": false}, ok,
		apinames.PositionUpdate))

	year := time.Now().Year()
	env.check(t, env.gate(http.MethodPost, position+"/mandates", map[string]any{
		"memberIds": []string{env.members[3].ID},
		"startDate": time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
		"endDate":   time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
	}, ok, apinames.MandateCreate))
	mandate := "/mandates/" + env.one(t,
		`SELECT id::text FROM mandates WHERE member_id = $1 AND position_id = $2`,
		env.members[3].ID, position[len("/positions/"):])
	env.check(t, env.gate(http.MethodPut, mandate, map[string]any{
		"startDate": time.Date(year, 2, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
		"endDate":   time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC).Format(time.DateOnly),
	}, ok, apinames.MandateUpdate))
	env.check(t, env.gate(http.MethodDelete, mandate, nil, ok, apinames.MandateDelete))
}

func TestAccessPolicyAccess(t *testing.T) {
	env := requireDB(t)
	env.check(t, env.gate(http.MethodGet, "/access-policies", nil, ok, apinames.AccessPolicyRead))
	env.check(
		t,
		env.gate(http.MethodGet, "/access-policies/api-names", nil, ok, apinames.AccessPolicyRead),
	)
	env.check(t, env.gate(
		http.MethodPost,
		"/access-policies",
		map[string]any{
			"apiName": "authz:test",
			"role":    "dsek.authz",
		},
		ok,
		apinames.AccessPolicyCreate,
	))
	env.check(t, env.gate(
		http.MethodPost,
		"/access-policies/bulk",
		map[string]any{
			"apiName":    "authz:bulk",
			"roles":      []string{"dsek.authz"},
			"studentIds": []string{},
		},
		ok,
		apinames.AccessPolicyCreate,
	))
	id := env.one(t, `SELECT id::text FROM api_access_policies WHERE api_name = 'authz:test'`)
	env.check(
		t,
		env.gate(http.MethodDelete, "/access-policies/"+id, nil, ok, apinames.AccessPolicyDelete),
	)
	env.check(t, []accessCase{{
		env.as(1, apinames.AccessPolicyDelete), http.MethodDelete, "/access-policies/" + id, nil,
		hidden,
	}})
}

func TestDoorAccess(t *testing.T) {
	env := requireDB(t)
	door := env.one(t, `SELECT name FROM doors ORDER BY name LIMIT 1`)
	path := "/doors/" + door + "/access-policies"
	env.check(t, env.gate(http.MethodGet, "/doors", nil, ok, apinames.DoorRead))
	env.check(t, env.gate(http.MethodGet, path, nil, ok, apinames.DoorRead))
	env.check(t, env.gate(
		http.MethodPost,
		path,
		map[string]any{
			"subject": "dsek",
			"type":    "role",
			"mode":    "allow",
		},
		ok,
		apinames.DoorCreate,
	))
	var policies []struct {
		ID   string `json:"id"`
		Role string `json:"role"`
	}
	env.mustCall(t, env.admin(), http.MethodGet, path, nil).decode(t, &policies)
	var id string
	for _, p := range policies {
		if p.Role == "dsek" {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatalf("the new door policy isn't listed")
	}
	env.check(t, env.gate(http.MethodDelete, path+"/"+id, nil, ok, apinames.DoorDelete))
}

func TestNollningAccess(t *testing.T) {
	env := requireDB(t)
	year := time.Now().Year() + 5
	start := time.Date(year, 8, 1, 0, 0, 0, 0, time.UTC)
	season := map[string]any{
		"year": year, "nollaStartAt": start, "revealAt": start.AddDate(0, 0, 20),
		"endAt": start.AddDate(0, 2, 0), "organizingCommitteeId": nil,
	}
	env.check(
		t,
		env.gate(http.MethodPost, "/nollning/seasons", season, ok, apinames.NollningSeasonManage),
	)
	seasonID := env.one(t, `SELECT id::text FROM nollning_seasons WHERE year = $1`, year)
	env.check(t, env.gate(http.MethodPut, "/nollning/seasons/"+seasonID, season, ok,
		apinames.NollningSeasonManage))

	group := map[string]any{
		"name":        "Authz group",
		"description": nil,
		"imageUrl":    nil,
		"seasonId":    seasonID,
	}
	env.check(t, env.gate(http.MethodPost, "/nollning/phadder-groups", group, ok,
		apinames.NollningPhadderGroupsManage))
	path := "/nollning/phadder-groups/" + env.one(t,
		`SELECT id::text FROM phadder_groups WHERE name = 'Authz group'`)
	env.check(t, env.gate(http.MethodPut, path, group, ok, apinames.NollningPhadderGroupsManage))
	// A group's members and anyone's phadder role name members, so they
	// are for signed-in members only, like the member directory.
	for _, p := range []string{path, "/members/" + env.members[4].StudentID + "/phadder-role"} {
		env.check(t, []accessCase{
			{anonymous, http.MethodGet, p, nil, denied},
			{env.as(1), http.MethodGet, p, nil, ok},
		})
	}
	nolla := map[string]any{"studentIds": []string{env.members[4].StudentID}}
	env.check(t, env.gate(http.MethodPost, path+"/nollor", nolla, ok,
		apinames.NollningPhadderGroupsManage))
	env.check(t, env.gate(http.MethodDelete, path+"/nollor/"+env.members[4].StudentID, nil, ok,
		apinames.NollningPhadderGroupsManage))
	// Member 4 holds no phadder mandate, so adding them is refused - but
	// only after the policy check.
	env.check(t, env.gate(http.MethodPost, path+"/phaddrar", nolla, allowed,
		apinames.NollningPhadderGroupsManage))
	env.check(
		t,
		env.gate(http.MethodDelete, path+"/phaddrar/"+env.members[4].StudentID, nil, allowed,
			apinames.NollningPhadderGroupsManage),
	)
	env.check(t, env.gate(http.MethodDelete, path, nil, ok, apinames.NollningPhadderGroupsManage))
}

// TestStabenAccess: who holds staben's positions is hidden from callers
// without member:see_staben (everyone, during a season), except from the
// member themselves. Test callers get no injected policies, so a caller
// without it here is a caller during a season.
func TestStabenAccess(t *testing.T) {
	env := requireDB(t)
	ctx := context.Background()
	stab := env.members[3]
	const position = "dsek.noll.stab.authz"
	today := time.Now().UTC()
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO positions (id, name_sv, committee_id, active, board_member)
		SELECT $1, 'Authz stab', id, true, false FROM committees WHERE short_name = 'nollu'`,
		position); err != nil {
		t.Fatal(err)
	}
	var mandateID string
	if err := env.pool.QueryRow(ctx, `
		INSERT INTO mandates (member_id, position_id, start_date, end_date, last_synced)
		VALUES ($1, $2, $3, $4, $3) RETURNING id::text`,
		stab.ID, position, today.AddDate(0, -1, 0), today.AddDate(0, 1, 0),
	).Scan(&mandateID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM articles WHERE header_sv LIKE 'Authz staben%'`)
		_, _ = env.pool.Exec(ctx, `DELETE FROM authors WHERE mandate_id = $1`, mandateID)
		_, _ = env.pool.Exec(ctx, `DELETE FROM mandates WHERE id = $1`, mandateID)
		_, _ = env.pool.Exec(ctx, `DELETE FROM positions WHERE id = $1`, position)
	})

	// Member 3 writes one article as the staben mandate and one as
	// themselves (hidden too, since they're in staben today).
	past := time.Now().Add(-time.Hour)
	asMandate := articleBody("Authz staben mandate", &past)
	asMandate["author"] = map[string]any{"mandateId": mandateID}
	writer := env.as(3, apinames.NewsArticleCreate)
	env.mustCall(t, writer, http.MethodPost, "/articles", asMandate)
	env.mustCall(t, writer, http.MethodPost, "/articles", articleBody("Authz staben member", &past))
	articles := []string{
		"/articles/" + env.one(
			t,
			`SELECT slug FROM articles WHERE header_sv = 'Authz staben mandate'`,
		),
		"/articles/" + env.one(
			t,
			`SELECT slug FROM articles WHERE header_sv = 'Authz staben member'`,
		),
	}

	// New-article notifications from both bylines, to the two members the
	// callers below are.
	for _, header := range []string{"Authz staben mandate", "Authz staben member"} {
		for _, to := range []string{env.members[1].ID, stab.ID} {
			if _, err := env.pool.Exec(ctx, `
				INSERT INTO notifications (title, message, type, link, member_id, from_author_id)
				SELECT header_sv, 'Text', 'NEW_ARTICLE', '/news/' || slug, $2, author_id
				FROM articles WHERE header_sv = $1`, header, to); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(ctx, `DELETE FROM notifications WHERE title LIKE 'Authz staben%'`)
	})

	year := today.Year()
	for _, tc := range []struct {
		as   caller
		sees bool
	}{
		{env.as(1, apinames.MemberSeeEmail), false},
		{env.as(1, apinames.MemberSeeEmail, apinames.MemberSeeStaben), true},
		{env.as(3), true},
	} {
		var profile struct {
			Email    *string `json:"email"`
			Mandates []struct {
				ID string `json:"id"`
			} `json:"mandates"`
		}
		env.mustCall(t, tc.as, http.MethodGet, "/members/"+stab.StudentID, nil).decode(t, &profile)
		if got := slices.ContainsFunc(profile.Mandates, func(m struct {
			ID string `json:"id"`
		},
		) bool {
			return m.ID == mandateID
		}); got != tc.sees {
			t.Errorf("profile as %s: staben mandate shown %v, want %v", tc.as.label, got, tc.sees)
		}
		if got := profile.Email != nil; got != tc.sees {
			t.Errorf("profile as %s: email shown %v, want %v", tc.as.label, got, tc.sees)
		}

		var detail struct {
			Mandates []struct {
				ID string `json:"id"`
			} `json:"mandates"`
		}
		env.mustCall(t, tc.as, http.MethodGet, "/positions/"+position, nil).decode(t, &detail)
		if got := len(detail.Mandates) > 0; got != tc.sees {
			t.Errorf("position as %s: mandates shown %v, want %v", tc.as.label, got, tc.sees)
		}

		var committee struct {
			Positions []struct {
				ID       string `json:"id"`
				Mandates []any  `json:"mandates"`
			} `json:"positions"`
		}
		env.mustCall(t, tc.as, http.MethodGet, fmt.Sprintf("/committees/nollu?year=%d", year), nil).
			decode(t, &committee)
		shown := false
		for _, p := range committee.Positions {
			if p.ID == position {
				shown = len(p.Mandates) > 0
			}
		}
		if shown != tc.sees {
			t.Errorf(
				"nollu committee as %s: mandates shown %v, want %v",
				tc.as.label,
				shown,
				tc.sees,
			)
		}

		for _, path := range articles {
			var article struct {
				Author struct {
					Member struct {
						ID string `json:"id"`
					} `json:"member"`
					Position *struct{} `json:"position"`
				} `json:"author"`
			}
			env.mustCall(t, tc.as, http.MethodGet, path, nil).decode(t, &article)
			if got := article.Author.Member.ID == stab.ID; got != tc.sees {
				t.Errorf("%s as %s: author shown %v, want %v", path, tc.as.label, got, tc.sees)
			}
			if !tc.sees && article.Author.Position != nil {
				t.Errorf("%s as %s: staben position shown", path, tc.as.label)
			}
		}

		var active []struct {
			ID string `json:"id"`
		}
		env.mustCall(t, tc.as, http.MethodGet, "/members/"+stab.StudentID+"/mandates", nil).
			decode(t, &active)
		if got := slices.ContainsFunc(active, func(m struct {
			ID string `json:"id"`
		},
		) bool {
			return m.ID == mandateID
		}); got != tc.sees {
			t.Errorf("active mandates as %s: staben mandate shown %v, want %v",
				tc.as.label, got, tc.sees)
		}

		var bell struct {
			Notifications []struct {
				Title   string `json:"title"`
				Authors []any  `json:"authors"`
			} `json:"notifications"`
		}
		env.mustCall(t, tc.as, http.MethodGet, "/notifications?pageSize=50", nil).decode(t, &bell)
		found := 0
		for _, n := range bell.Notifications {
			if !strings.HasPrefix(n.Title, "Authz staben") {
				continue
			}
			found++
			if got := len(n.Authors) > 0; got != tc.sees {
				t.Errorf("notification %q as %s: sender shown %v, want %v",
					n.Title, tc.as.label, got, tc.sees)
			}
		}
		if found != 2 {
			t.Errorf("notifications as %s: found %d of the test's, want 2", tc.as.label, found)
		}

		var list struct {
			Articles []struct {
				Slug string `json:"slug"`
			} `json:"articles"`
		}
		env.mustCall(t, tc.as, http.MethodGet,
			"/articles?pageSize=100&authorStudentId="+stab.StudentID, nil).decode(t, &list)
		listed := 0
		for _, a := range list.Articles {
			for _, path := range articles {
				if "/articles/"+a.Slug == path {
					listed++
				}
			}
		}
		if want := map[bool]int{true: 2, false: 0}[tc.sees]; listed != want {
			t.Errorf("articles by member 3 as %s: %d of theirs listed, want %d",
				tc.as.label, listed, want)
		}
	}
}

// A member picks their own phadder group, and a manager anyone's, but only
// among the current season's groups.
func TestMemberPhadderGroupAccess(t *testing.T) {
	env := requireDB(t)
	now := time.Now()
	// A season running right now and one that's over, each with a group.
	current := env.one(t, `INSERT INTO nollning_seasons (year, nolla_start_at, reveal_at, end_at)
		VALUES ($1, $2, $2, $3) RETURNING id::text`,
		now.Year()+10, now.Add(-time.Hour), now.Add(time.Hour))
	past := env.one(t, `INSERT INTO nollning_seasons (year, nolla_start_at, reveal_at, end_at)
		VALUES ($1, $2, $2, $3) RETURNING id::text`,
		now.Year()+11, now.AddDate(0, 0, -30), now.AddDate(0, 0, -20))
	group := env.one(t, `INSERT INTO phadder_groups (name, season_id)
		VALUES ('Current authz group', $1) RETURNING id::text`, current)
	oldGroup := env.one(t, `INSERT INTO phadder_groups (name, season_id)
		VALUES ('Past authz group', $1) RETURNING id::text`, past)
	t.Cleanup(func() {
		// The running season would hide staben from the other tests.
		_, err := env.pool.Exec(context.Background(),
			`DELETE FROM phadder_groups WHERE season_id IN ($1, $2)`, current, past)
		if err == nil {
			_, err = env.pool.Exec(context.Background(),
				`DELETE FROM nollning_seasons WHERE id IN ($1, $2)`, current, past)
		}
		if err != nil {
			t.Errorf("clean up seasons: %v", err)
		}
	})

	self := env.members[2].StudentID
	path := "/members/" + self + "/phadder-group"
	join := map[string]any{"groupId": group}
	leave := map[string]any{}
	groupOf := func() string {
		return env.one(t, `SELECT coalesce(nollning_group_id::text, '') FROM members
			WHERE student_id = $1`, self)
	}

	env.check(t, []accessCase{
		{anonymous, http.MethodPut, path, join, denied},
		{env.as(1), http.MethodPut, path, join, denied},
		{env.as(1, apinames.MemberUpdate), http.MethodPut, path, join, denied},
		{env.as(2), http.MethodPut, path, join, ok},
	})
	if got := groupOf(); got != group {
		t.Errorf("after joining: group %q, want %q", got, group)
	}

	// The group is on the profile for those who may change it.
	for _, tc := range []struct {
		as   caller
		want bool
	}{
		{env.as(1), false},
		{env.as(1, apinames.MemberUpdate), false},
		{env.as(1, apinames.NollningPhadderGroupsManage), true},
		{env.as(2), true},
	} {
		var profile map[string]any
		env.mustCall(t, tc.as, http.MethodGet, "/members/"+self, nil).decode(t, &profile)
		if _, has := profile["nollningGroupId"]; has != tc.want {
			t.Errorf("GET /members/%s as %s: nollningGroupId %v, want %v",
				self, tc.as.label, has, tc.want)
		}
	}

	// Last season's group can't be picked, even by a manager.
	response := env.call(t, env.as(2), http.MethodPut, path, map[string]any{"groupId": oldGroup})
	if response.status != http.StatusUnprocessableEntity {
		t.Errorf("joining a past season's group: got %d, want 422", response.status)
	}
	response = env.call(t, env.as(1, apinames.NollningPhadderGroupsManage), http.MethodPut, path,
		map[string]any{"groupId": oldGroup})
	if response.status != http.StatusUnprocessableEntity {
		t.Errorf("a manager joining a past season's group: got %d, want 422", response.status)
	}

	env.check(t, []accessCase{
		{env.as(1, apinames.NollningPhadderGroupsManage), http.MethodPut, path, leave, ok},
	})
	if got := groupOf(); got != "" {
		t.Errorf("after leaving: group %q, want none", got)
	}
	env.check(t, []accessCase{
		{env.as(2), http.MethodPut, path, join, ok},
		{env.as(2), http.MethodPut, path, leave, ok},
	})
}

// TestNollningValidation: bad season and phadder-group input answers 4xx,
// not a 500 from a foreign key, unique or ordering violation.
func TestNollningValidation(t *testing.T) {
	env := requireDB(t)
	year := time.Now().Year() + 7
	start := time.Date(year, 8, 1, 0, 0, 0, 0, time.UTC)
	season := func(year int, start time.Time) map[string]any {
		return map[string]any{
			"year": year, "nollaStartAt": start, "revealAt": start.AddDate(0, 0, 20),
			"endAt": start.AddDate(0, 2, 0), "organizingCommitteeId": nil,
		}
	}
	expect := func(method, path string, body any, want int) {
		t.Helper()
		if response := env.call(t, env.admin(), method, path, body); response.status != want {
			t.Errorf(
				"%s %s: got %d %s, want %d",
				method,
				path,
				response.status,
				response.body,
				want,
			)
		}
	}

	env.mustCall(t, env.admin(), http.MethodPost, "/nollning/seasons", season(year, start))
	seasonID := env.one(t, `SELECT id::text FROM nollning_seasons WHERE year = $1`, year)

	// Same year again: 409.
	expect(http.MethodPost, "/nollning/seasons", season(year, start.AddDate(1, 0, 0)), 409)
	// Overlapping another season: 422.
	expect(http.MethodPost, "/nollning/seasons", season(year+1, start.AddDate(0, 1, 0)), 422)
	// Dates out of order: 422.
	backwards := season(year+1, start.AddDate(1, 0, 0))
	backwards["revealAt"] = start.AddDate(0, 11, 0)
	expect(http.MethodPost, "/nollning/seasons", backwards, 422)
	backwards = season(year+1, start.AddDate(1, 0, 0))
	backwards["endAt"] = start.AddDate(1, 0, 10)
	expect(http.MethodPost, "/nollning/seasons", backwards, 422)
	// Unknown organizing committee: 422.
	unknownCommittee := season(year+1, start.AddDate(1, 0, 0))
	unknownCommittee["organizingCommitteeId"] = "00000000-0000-0000-0000-000000000000"
	expect(http.MethodPost, "/nollning/seasons", unknownCommittee, 422)
	// Updating a season keeps its own year and window without conflicting
	// with itself; an unknown season is 404.
	expect(http.MethodPut, "/nollning/seasons/"+seasonID, season(year, start), 200)
	expect(http.MethodPut, "/nollning/seasons/00000000-0000-0000-0000-000000000000",
		season(year+1, start.AddDate(1, 0, 0)), 404)

	group := map[string]any{
		"name": "Validation group", "description": nil, "imageUrl": nil,
		"seasonId": "00000000-0000-0000-0000-000000000000",
	}
	// Unknown season: 422 on create and update.
	expect(http.MethodPost, "/nollning/phadder-groups", group, 422)
	group["seasonId"] = seasonID
	env.mustCall(t, env.admin(), http.MethodPost, "/nollning/phadder-groups", group)
	path := "/nollning/phadder-groups/" + env.one(t,
		`SELECT id::text FROM phadder_groups WHERE name = 'Validation group'`)
	group["seasonId"] = "00000000-0000-0000-0000-000000000000"
	expect(http.MethodPut, path, group, 422)
	// Unknown group: 404.
	nolla := map[string]any{"studentIds": []string{env.members[4].StudentID}}
	expect(http.MethodPost,
		"/nollning/phadder-groups/00000000-0000-0000-0000-000000000000/nollor", nolla, 404)
	env.mustCall(t, env.admin(), http.MethodDelete, path, nil)
}
