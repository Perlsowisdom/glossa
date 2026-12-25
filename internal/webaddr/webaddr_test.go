package webaddr

import "testing"

func TestResolve(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		" https://faith.tools/ ": "https://faith.tools/",
		"faith.tools":            "https://faith.tools",
		"www.stepbible.org/?q=a": "https://www.stepbible.org/?q=a",
		"localhost:8080":         "https://localhost:8080",
		"grace":                  Search + "grace",
		"John 3.16":              Search + "John+3.16",
		"3.16":                   Search + "3.16",
		"file:///C:/Windows":     Search + "file%3A%2F%2F%2FC%3A%2FWindows",
		"javascript:alert(1)":    Search + "javascript%3Aalert%281%29",
		"user@example.com":       Search + "user%40example.com",
	} {
		if got := Resolve(in); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", in, got, want)
		}
	}
}
