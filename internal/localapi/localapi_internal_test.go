package localapi

import "testing"

// A name with an invisible or direction-changing character can look like an app already approved.
func TestCleanNameRefusesLookAlikeCharacters(t *testing.T) {
	for _, name := range []string{"Zotero\u200b", "\u202eoretoZ", "Zot\u2028ero"} {
		if _, err := cleanName(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, err := cleanName("Zotero 7"); err != nil {
		t.Errorf("refused a plain name: %v", err)
	}
}
