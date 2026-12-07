package main

import (
	"reflect"
	"testing"
)

func TestSpellLanguages(t *testing.T) {
	cases := []struct {
		in, want []string
	}{
		{[]string{"en_US.UTF-8", "en_US", "en.UTF-8", "en", "C"}, []string{"en_US"}},
		{[]string{"de_DE.UTF-8", "de_DE", "de", "en_GB@euro", "en", "C"}, []string{"de_DE", "en_GB"}},
		{[]string{"fr", "C"}, []string{"fr"}},
		{[]string{"C"}, []string{"en_US"}},
		{[]string{"POSIX", "C.UTF-8", ""}, []string{"en_US"}},
		{nil, []string{"en_US"}},
	}
	for _, c := range cases {
		if got := spellLanguages(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("spellLanguages(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
