package main

import "strings"

// spellLanguages turns the system's language names (the list GLib's g_get_language_names gives, such as
// "de_DE.UTF-8", "de_DE", "de.UTF-8", "de", "C") into the names the web view's spell checker takes
// ("de_DE", "de"). Encodings and modifiers are dropped, C and POSIX are skipped, repeats are removed,
// and a bare language ("de") is left out when a regional form of it ("de_DE") is already there, since the
// regional one is the one the user's system asked for first. With nothing left it returns en_US.
func spellLanguages(names []string) []string {
	var regional, bare []string
	seen := map[string]bool{}
	hasRegion := map[string]bool{}
	for _, n := range names {
		if i := strings.IndexAny(n, ".@"); i >= 0 {
			n = n[:i]
		}
		n = strings.TrimSpace(n)
		if n == "" || n == "C" || n == "POSIX" || seen[n] {
			continue
		}
		seen[n] = true
		if lang, _, ok := strings.Cut(n, "_"); ok {
			hasRegion[lang] = true
			regional = append(regional, n)
		} else {
			bare = append(bare, n)
		}
	}
	out := regional
	for _, b := range bare {
		if !hasRegion[b] {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return []string{"en_US"}
	}
	return out
}
