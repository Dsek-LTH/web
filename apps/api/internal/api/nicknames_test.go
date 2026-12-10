package api

import (
	"bytes"
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/search"
)

func ptr[T any](v T) *T { return &v }

func TestNicknamesForHidesThemFromSignedOutCallers(t *testing.T) {
	type comment struct {
		Author apitypes.Member `json:"author"`
		Text   string          `json:"text"`
	}
	type article struct {
		Author   *apitypes.Member  `json:"author,omitempty"`
		Likers   []apitypes.Member `json:"likers"`
		Comments []*comment        `json:"comments"`
		Extra    any               `json:"extra,omitempty"`
		hidden   *string
	}
	nick := func() *string { return ptr("Nicke") }
	original := &article{
		Author:   &apitypes.Member{ID: "1", Nickname: nick()},
		Likers:   []apitypes.Member{{ID: "2", Nickname: nick()}},
		Comments: []*comment{{Author: apitypes.Member{ID: "3", Nickname: nick()}, Text: "hej"}},
		Extra: map[string]any{
			"nickname": "Nicke",
			"inner":    []any{map[string]any{"nickname": "x"}},
		},
		hidden: ptr("kept"),
	}
	hit := search.Hit{Type: search.IndexArticles, Data: map[string]any{
		"slug":   "a",
		"author": map[string]any{"firstName": "Anna", "nickname": "Nicke"},
	}}

	signedOut := auth.ContextWithIdentity(
		context.Background(),
		&auth.Identity{Roles: []string{"*"}},
	)
	member := auth.ContextWithIdentity(context.Background(), &auth.Identity{MemberID: "m"})

	got := nicknamesFor(signedOut, original).(*article)
	if got.Author.Nickname != nil || got.Likers[0].Nickname != nil ||
		got.Comments[0].Author.Nickname != nil {
		t.Errorf("signed out: struct nicknames kept: %+v", got)
	}
	if got.Author.ID != "1" || got.Comments[0].Text != "hej" || *got.hidden != "kept" {
		t.Errorf("signed out: other fields changed: %+v", got)
	}
	extra := got.Extra.(map[string]any)
	if _, ok := extra["nickname"]; ok {
		t.Errorf("signed out: map nickname kept: %v", extra)
	}
	if _, ok := extra["inner"].([]any)[0].(map[string]any)["nickname"]; ok {
		t.Errorf("signed out: nested map nickname kept: %v", extra)
	}
	if original.Author.Nickname == nil || original.Extra.(map[string]any)["nickname"] == nil {
		t.Errorf("the response's own values were changed, not copied")
	}

	hits := nicknamesFor(signedOut, []search.Hit{hit}).([]search.Hit)
	if _, ok := hits[0].Data["author"].(map[string]any)["nickname"]; ok {
		t.Errorf("signed out: search hit author nickname kept: %v", hits[0].Data)
	}

	if nicknamesFor(member, original) != any(original) {
		t.Errorf("member: response changed")
	}
	if *nicknamesFor(member, original).(*article).Author.Nickname != "Nicke" {
		t.Errorf("member: nickname hidden")
	}

	// Types that can't hold a nickname pass through as they are.
	plain := &struct{ Name string }{"x"}
	if nicknamesFor(signedOut, plain) != any(plain) {
		t.Errorf("a type without nicknames was copied")
	}
}

func TestMayHoldNicknameHandlesRecursiveTypes(t *testing.T) {
	type node struct {
		Children []node `json:"children"`
		Name     string `json:"name"`
	}
	if mayHoldNickname(reflect.TypeFor[node]()) {
		t.Errorf("a recursive type without nicknames may hold one")
	}
	type member struct {
		Friends  []*member `json:"friends"`
		Nickname string    `json:"nickname"`
	}
	if !mayHoldNickname(reflect.TypeFor[member]()) {
		t.Errorf("a recursive type with a nickname may not hold one")
	}
}

// TestNoNicknamesWhenSignedOut calls every GET without path parameters,
// and the pages that show members, as a caller without a member holding
// every policy (a grant to everyone must not reveal nicknames either): no
// response may carry a nickname. The pages that show members do carry one
// for a member, so the check can't pass by accident.
func TestNoNicknamesWhenSignedOut(t *testing.T) {
	env := requireDB(t)
	signedOut := caller{
		label:    "signed out with every policy",
		identity: &auth.Identity{Roles: []string{"*"}, Policies: apinames.All()},
	}
	member := env.admin()

	article := env.one(t, `
		SELECT a.slug FROM articles a
		JOIN authors au ON au.id = a.author_id
		JOIN members m ON m.id = au.member_id
		WHERE m.nickname IS NOT NULL AND au.custom_id IS NULL AND a.removed_at IS NULL
			AND a.published_datetime <= now() AND a.nollning_season_id IS NULL
		ORDER BY a.slug LIMIT 1`)
	event := env.one(t, `
		SELECT e.slug FROM events e JOIN members m ON m.id = e.author_id
		WHERE m.nickname IS NOT NULL AND e.removed_at IS NULL AND e.slug IS NOT NULL
		ORDER BY e.slug LIMIT 1`)
	committee := env.one(t, `
		SELECT c.short_name FROM mandates md
		JOIN members m ON m.id = md.member_id
		JOIN positions p ON p.id = md.position_id
		JOIN committees c ON c.id = p.committee_id
		WHERE m.nickname IS NOT NULL AND md.start_date <= now() AND md.end_date >= now()
			AND c.short_name IS NOT NULL
		ORDER BY c.short_name LIMIT 1`)
	position := env.one(t, `
		SELECT md.position_id FROM mandates md JOIN members m ON m.id = md.member_id
		WHERE m.nickname IS NOT NULL ORDER BY md.position_id LIMIT 1`)
	showsMembers := []string{
		"/articles/" + article,
		"/events/" + event,
		"/committees/" + committee,
		"/positions/" + position,
	}

	paths := append([]string{}, showsMembers...)
	for path, item := range openAPI(t).Paths {
		if item.Get != nil && !strings.Contains(path, "{") {
			paths = append(paths, path)
		}
	}
	nickname := []byte(`"nickname"`)
	for _, path := range paths {
		response := env.call(t, signedOut, http.MethodGet, path, nil)
		if response.status >= 500 {
			t.Errorf(
				"GET %s as %s: %d %s",
				path,
				signedOut.label,
				response.status,
				truncate(response.body),
			)
		}
		if bytes.Contains(response.body, nickname) {
			t.Errorf(
				"GET %s as %s: has a nickname: %s",
				path,
				signedOut.label,
				truncate(response.body),
			)
		}
	}
	for _, p := range showsMembers {
		response := env.mustCall(t, member, http.MethodGet, p, nil)
		if !bytes.Contains(response.body, nickname) {
			t.Errorf("GET %s as a member: no nickname, so the check above proves nothing", p)
		}
	}
}
