package authz

import (
	"fmt"
	"net/url"
	"strings"
)

// IDs in OpenFGA cannot hold whitespace, '#' or ':', but directory group names
// and the ids systems use can. EscapeID percent-encodes everything outside a
// safe set so any id maps to one stable, readable OpenFGA id.
func EscapeID(s string) string { return escapeID(s) }

// UnescapeID reverses EscapeID.
func UnescapeID(s string) string {
	out, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	return out
}

func escapeID(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '/', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func SystemObject(route string) string { return "system:" + route }
func RoleObject(roleID string) string  { return "role:" + roleID }
func User(subject string) string       { return "user:" + escapeID(subject) }
func Group(name string) string         { return "group:" + escapeID(name) }

// RolePermission: members of the role have perm on the system.
func RolePermission(roleID, perm, route string) Tuple {
	return Tuple{User: RoleObject(roleID) + "#assignee", Relation: perm, Object: SystemObject(route)}
}

// RoleAccess: any role of a system gives access to it.
func RoleAccess(roleID, route string) Tuple {
	return Tuple{User: RoleObject(roleID) + "#assignee", Relation: AccessRelation, Object: SystemObject(route)}
}

// RoleGrant: members of the group are assignees of the role.
func RoleGrant(group, roleID string) Tuple {
	return Tuple{User: Group(group) + "#member", Relation: "assignee", Object: RoleObject(roleID)}
}

// Membership is a contextual tuple saying the person belongs to the group.
func Membership(subject, group string) Tuple {
	return Tuple{User: User(subject), Relation: "member", Object: Group(group)}
}
