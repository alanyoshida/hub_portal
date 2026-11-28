package gateway

import (
	"slices"
	"testing"
)

func TestNormalizeGroups(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"nomes", []string{"time-pets", "hub-admins"}, []string{"hub-admins", "time-pets"}},
		{"caminhos", []string{"/hub-admins", "/org/time-pets"}, []string{"hub-admins", "org/time-pets"}},
		{"misturado e repetido", []string{"/hub-admins", "hub-admins", " /x/ "}, []string{"hub-admins", "x"}},
		{"vazios", []string{"", "/", "  "}, []string{}},
		{"ausente", nil, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := NormalizeGroups(c.in); !slices.Equal(got, c.want) {
				t.Errorf("NormalizeGroups(%q) = %q, esperava %q", c.in, got, c.want)
			}
		})
	}
}
