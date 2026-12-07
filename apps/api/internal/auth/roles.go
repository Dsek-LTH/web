package auth

import (
	"strconv"
	"strings"
)

// DerivedRoles expands the caller's Authentik groups (e.g. "dsek.infu.mdlm")
// into every dot-separated prefix, in first-seen order, plus "*" (everyone),
// "_" (signed in), and year/programme-based roles, which access policies
// (see ListPoliciesForRolesOrStudentID) can be granted to.
//
// nollaYear is the class year that counts as "nolla":
// internal/nollning.Service.NollaYear, so it agrees with the nollning
// season even when that crosses a new year.
func DerivedRoles(
	groupList []string,
	signedIn bool,
	classYear *int,
	classProgramme *string,
	nollaYear int,
) []string {
	seen := make(map[string]bool)
	var roles []string
	add := func(role string) {
		if seen[role] {
			return
		}
		seen[role] = true
		roles = append(roles, role)
	}

	for _, group := range groupList {
		parts := strings.Split(group, ".")
		for i := range parts {
			add(strings.Join(parts[:i+1], "."))
		}
	}

	add("*")
	if len(groupList) > 0 || signedIn {
		add("_")
	}
	if classYear != nil && *classYear == nollaYear {
		add("nolla")
	}
	if classYear != nil {
		// Without a programme this is "undefined" plus the year, which
		// is what the old TypeScript app derived; kept so grants naming
		// such a role keep working.
		programme := "undefined"
		if classProgramme != nil {
			programme = *classProgramme
		}
		add(programme + strconv.Itoa(*classYear%100))
	}
	if classProgramme != nil {
		add(*classProgramme)
	}

	return roles
}
