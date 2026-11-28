package gateway

import (
	"slices"
	"strings"
)

// NormalizeGroups turns the groups claim into one canonical form. Keycloak
// sends either bare names ("hub-admins") or full paths ("/hub-admins",
// "/org/hub-admins") depending on the mapper, and both must compare equal to
// what admins type in the Hub.
func NormalizeGroups(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, g := range raw {
		g = strings.Trim(strings.TrimSpace(g), "/")
		if g != "" {
			out = append(out, g)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
