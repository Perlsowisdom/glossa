package plugin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/connect"
)

// The behaviour of the Go connection to Obsidian, run against the Obsidian plugin (T51a): the same cases, kept where they test behaviour
// and merged where they repeated one another. Every case uses a temporary vault and a temporary library.

func TestExportLayoutAndFrontMatter(t *testing.T) {
	g := newObRig(t)
	n := g.note("Love in John 3", "God so loved the world. [@lib:01HXABC, p. 12]\n\n- one\n- two", "John 3:16", "gospel", "love of god")
	s := g.sermon("Grace alone", "Grace, grace.", "Romans 8:28-30", "Ephesians 2:8-9")
	g.mustSend("note", n)
	g.mustSend("sermon", s)
	got := g.file("Glossa/Love in John 3.md")
	for _, want := range []string{"---\ntitle: Love in John 3\n", "glossa_id: " + n + "\n", "glossa_kind: note\n", "passages:\n  - John 3:16\n",
		"tags:\n  - gospel\n  - love-of-god\n", "created: 20", "updated: 20", "---\nGod so loved the world. [@lib:01HXABC, p. 12]\n\n- one\n- two\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the note's file lacks %q:\n%s", want, got)
		}
	}
	sg := g.file("Glossa/Grace alone.md")
	for _, want := range []string{"glossa_kind: sermon\n", "  - Romans 8:28-30\n", "  - Ephesians 2:8-9\n", "---\nGrace, grace.\n"} {
		if !strings.Contains(sg, want) {
			t.Errorf("the sermon's file lacks %q:\n%s", want, sg)
		}
	}
	if strings.Contains(got, "# Love in John 3") {
		t.Error("the title is repeated as a heading in the text")
	}
	if names := g.names("Glossa"); len(names) != 2 {
		t.Errorf("stray files in the folder: %v", names)
	}
	// Once it has a file, its menu says so.
	if l := g.labels("note", n); !strings.Contains(l, "Update in Obsidian") {
		t.Errorf("menu: %s", l)
	}
}

func TestExportAllAndChangeSubfolder(t *testing.T) {
	g := newObRig(t)
	g.note("One", "a", "")
	g.note("Two", "b", "")
	g.sermon("Three", "c")
	g.setSub("Bible/Study")
	o := g.mustSync("all")
	if o.UpdatedThere != 3 {
		t.Fatalf("export all: %+v", o)
	}
	for _, f := range []string{"Bible/Study/One.md", "Bible/Study/Two.md", "Bible/Study/Three.md"} {
		g.file(f)
	}
	if o := g.mustSync("all"); o.UpdatedThere != 0 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 {
		t.Fatalf("again: %+v", o)
	}
	if len(g.notes()) != 2 {
		t.Fatal("an export made notes")
	}
}

func TestNamesAreSafeAndDuplicatesGetOwnFiles(t *testing.T) {
	g := newObRig(t)
	cases := []struct{ title, want string }{
		{`What is "truth"?`, "What is -truth--"},
		{"a/b\\c:d*e|f<g>h", "a-b-c-d-e-f-g-h"},
		{"CON", "_CON"},
		{"nul.txt", "_nul.txt"},
		{"   spaced   out  ", "spaced out"},
		{"trailing dots...", "trailing dots"},
		{".hidden", "hidden"},
		{"[[link]] #tag ^block", "--link-- -tag -block"},
		{strings.Repeat("é", 300), strings.Repeat("é", 100)},
		{"Same", "Same"}, {"Same", "Same (2)"}, {"same", "same (3)"},
	}
	for _, c := range cases {
		id := g.note(c.title, "body", "")
		g.mustSend("note", id)
		if !g.has("Glossa/" + c.want + ".md") {
			t.Errorf("%q should be Glossa/%s.md, the folder has %v", c.title, c.want, g.names("Glossa"))
		}
	}
	// An untitled note is named from its first line; a file that is there and not Glossa's is never overwritten.
	g.mustSend("note", g.note("", "Just a thought about grace", ""))
	g.put("Glossa/Mine.md", "my own text\n")
	g.mustSend("note", g.note("Mine", "from glossa", ""))
	if !g.has("Glossa/Just a thought about grace.md") || g.file("Glossa/Mine.md") != "my own text\n" || !g.has("Glossa/Mine (2).md") {
		t.Errorf("files: %v", g.names("Glossa"))
	}
}

func TestPathsOutsideTheVaultAreRefused(t *testing.T) {
	g := newObRig(t)
	n := g.note("Escape", "x", "")
	for _, sub := range []string{"..", "../x", "a/../../x", `..\x`, "C:/x", "/abs", "a:b", "x/.git", ".obsidian"} {
		g.setSub(sub)
		if _, err := g.send("note", n, nil); err == nil {
			t.Errorf("subfolder %q was accepted", sub)
		}
	}
	if names := g.names("."); len(names) != 0 {
		t.Errorf("the vault was written to: %v", names)
	}
	// A link whose path was tampered with (a damaged or hostile library) is not followed out of the vault.
	g.setSub("")
	outside := t.TempDir()
	bad := "../" + filepath.Base(outside) + "/evil.md"
	if err := (StoreLinks{Store: g.env.Store}).Set(context.Background(), "device", "obsidian", Link{Kind: "note", ItemID: n, OutsideID: bad, Fingerprint: "x", Extra: []byte(`{"f":"y"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.send("note", n, nil); err == nil {
		t.Error("a link out of the vault was followed")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("something was written outside the vault: %v", entries)
	}
}

// linkDir makes a symbolic link, or on Windows a junction, from vault/rel to target. It skips the test when neither can be made.
func linkDir(t *testing.T, vault, rel, target string) {
	t.Helper()
	link := filepath.Join(vault, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err == nil {
		return
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err == nil {
			return
		} else {
			t.Skipf("cannot make a junction: %v %s", err, out)
		}
	}
	t.Skip("cannot make a link here")
}

func TestAFolderThatIsALinkCannotLeadOutOfTheVault(t *testing.T) {
	g := newObRig(t)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.md"), []byte("---\ntitle: Secret\n---\nnot yours\n"), 0o644)
	linkDir(t, g.vault, "Glossa", outside) // the default folder is a link to somewhere else
	n := g.note("Trying", "x", "")
	if _, err := g.send("note", n, nil); err == nil {
		t.Fatal("a note was written through a link")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Fatalf("something was written through the link: %v", entries)
	}
	// Importing does not read through one either: a link is left out, not followed.
	g.put("Inbox/real.md", "hello\n")
	linkDir(t, g.vault, "Inbox/out", outside)
	g.button("importAll", nil)
	if g.findNote("Secret") != nil {
		t.Fatal("a file outside the vault was imported through a link")
	}
	if g.findNote("real") == nil {
		t.Error("the real file was not imported")
	}
}

func TestAFileThatIsALinkIsNeverWrittenThrough(t *testing.T) {
	g := newObRig(t)
	outside := filepath.Join(t.TempDir(), "target.md")
	os.WriteFile(outside, []byte("precious\n"), 0o644)
	os.MkdirAll(filepath.Join(g.vault, "Glossa"), 0o755)
	if err := os.Symlink(outside, filepath.Join(g.vault, "Glossa", "Sneaky.md")); err != nil {
		t.Skip("cannot make a symbolic link here")
	}
	g.mustSend("note", g.note("Sneaky", "x", ""))
	if b, _ := os.ReadFile(outside); string(b) != "precious\n" {
		t.Fatalf("written through a file link: %q", b)
	}
	if !g.has("Glossa/Sneaky (2).md") {
		t.Errorf("did not pick another name: %v", g.names("Glossa"))
	}
}

func TestNeverDeletesFiles(t *testing.T) {
	g := newObRig(t)
	n := g.note("Keep me", "x", "")
	g.mustSend("note", n)
	g.put("Glossa/Other.md", "mine\n")
	g.run("note.delete", map[string]string{"id": n}, nil)
	g.mustSync("all")
	g.button("importAll", nil)
	g.file("Glossa/Keep me.md")
	g.file("Glossa/Other.md")
	if g.findNote("Keep me") != nil {
		t.Error("a sync brought back a note that was deleted in Glossa")
	}
}

func TestSyncingAgainChangesNothing(t *testing.T) {
	g := newObRig(t)
	n := g.note("Stable", "Body text", "Rom 8:1", "tag one")
	s := g.sermon("Sermon", "Words", "John 1:1")
	g.mustSend("note", n)
	g.mustSend("sermon", s)
	old := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	for _, f := range []string{"Stable.md", "Sermon.md"} {
		os.Chtimes(filepath.Join(g.vault, "Glossa", f), old, old)
	}
	before := g.file("Glossa/Stable.md")
	nb := g.getNote(n)
	o := g.mustSync("all")
	if o.UpdatedThere != 0 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 || len(g.notes()) != 1 {
		t.Fatalf("sync: %+v", o)
	}
	for _, f := range []string{"Stable.md", "Sermon.md"} {
		if st, _ := os.Stat(filepath.Join(g.vault, "Glossa", f)); !st.ModTime().Equal(old) {
			t.Errorf("%s was rewritten", f)
		}
	}
	if g.file("Glossa/Stable.md") != before {
		t.Error("the file's text changed")
	}
	if after := g.getNote(n); after.UpdatedAt != nb.UpdatedAt || after.Body != nb.Body {
		t.Error("syncing an unchanged file changed the note")
	}
	g.button("importAll", nil)
	if c, u, un := g.lastImport(); c != 0 || u != 0 || un != 2 {
		t.Fatalf("import: %d %d %d", c, u, un)
	}
}

func TestARenamedFileIsFoundByItsID(t *testing.T) {
	g := newObRig(t)
	n := g.note("Original name", "first", "")
	g.mustSend("note", n)
	os.MkdirAll(filepath.Join(g.vault, "Archive"), 0o755)
	if err := os.Rename(filepath.Join(g.vault, "Glossa", "Original name.md"), filepath.Join(g.vault, "Archive", "Moved and renamed.md")); err != nil {
		t.Fatal(err)
	}
	g.button("importAll", nil)
	if c, _, un := g.lastImport(); c != 0 || un != 1 || len(g.notes()) != 1 {
		t.Fatalf("import after the rename: %d %d", c, un)
	}
	g.put("Archive/Moved and renamed.md", strings.Replace(g.file("Archive/Moved and renamed.md"), "first", "second", 1))
	g.button("importAll", nil)
	if _, u, _ := g.lastImport(); u != 1 || g.getNote(n).Body != "second" {
		t.Fatalf("edit after the rename: %d %q", u, g.getNote(n).Body)
	}
	// And sending follows the file to where it is now, not back to the old place.
	g.setNote(n, map[string]any{"body": "third"})
	g.mustSend("note", n)
	if !strings.Contains(g.file("Archive/Moved and renamed.md"), "third") || g.has("Glossa/Original name.md") {
		t.Errorf("export after the rename: %v", g.names("Glossa"))
	}
}

func TestARenameInsideTheFolderIsFoundBySendingToo(t *testing.T) {
	g := newObRig(t)
	n := g.note("Before", "text", "")
	g.mustSend("note", n)
	os.Rename(filepath.Join(g.vault, "Glossa", "Before.md"), filepath.Join(g.vault, "Glossa", "After.md"))
	g.setNote(n, map[string]any{"body": "text 2"})
	g.mustSend("note", n)
	if !strings.Contains(g.file("Glossa/After.md"), "text 2") || len(g.names("Glossa")) != 1 {
		t.Fatalf("files: %v", g.names("Glossa"))
	}
}

func TestARenamedFileWithoutAnIDIsFoundByItsText(t *testing.T) {
	g := newObRig(t)
	g.put("Inbox/Plain.md", "Just some words.\n")
	g.importFolder("Inbox")
	if c, _, _ := g.lastImport(); c != 1 {
		t.Fatal("first import")
	}
	os.Rename(filepath.Join(g.vault, "Inbox", "Plain.md"), filepath.Join(g.vault, "Inbox", "Plainer.md"))
	g.importFolder("Inbox")
	if c, _, _ := g.lastImport(); c != 0 || len(g.notes()) != 1 {
		t.Fatalf("a renamed file made a second note: %d", c)
	}
}

func TestOneSideChangedThatSideWins(t *testing.T) {
	g := newObRig(t)
	n := g.note("Two ways", "start", "")
	g.mustSend("note", n)
	// Obsidian edits the file and adds properties of its own; Glossa does nothing. Sending leaves the file for an import.
	f := g.file("Glossa/Two ways.md")
	g.put("Glossa/Two ways.md", strings.Replace(strings.Replace(f, "start", "start, then more", 1), "---\ntitle:", "---\naliases: [Duo]\ncssclasses:\n  - wide\ntitle:", 1))
	if msg := g.mustSend("note", n); !strings.Contains(msg, "newer changes") || g.getNote(n).Body != "start" {
		t.Fatalf("send with only the file changed: %s", msg)
	}
	o := g.mustSync("now")
	if o.UpdatedHere != 1 || g.getNote(n).Body != "start, then more" || len(o.Changed) != 1 {
		t.Fatalf("sync: %+v %q", o, g.getNote(n).Body)
	}
	// Now Glossa edits and the file does not: the sync sends it, and Obsidian's own properties survive.
	g.setNote(n, map[string]any{"body": "start, then more, and Glossa's"})
	if o := g.mustSync("now"); o.UpdatedThere != 1 || o.UpdatedHere != 0 {
		t.Fatalf("sync: %+v", o)
	}
	out := g.file("Glossa/Two ways.md")
	if !strings.Contains(out, "and Glossa's") || !strings.Contains(out, "aliases: [Duo]\n") || !strings.Contains(out, "cssclasses:\n  - wide\n") {
		t.Errorf("rewritten file: %s", out)
	}
	if o := g.mustSync("now"); o.UpdatedThere != 0 || o.UpdatedHere != 0 {
		t.Errorf("settled state: %+v", o)
	}
}

func TestBothChangedAsksAndEachChoiceWorks(t *testing.T) {
	for _, choice := range []string{"theirs", "glossa", "both"} {
		t.Run(choice, func(t *testing.T) {
			g := newObRig(t)
			n := g.note("Both", "line one\nline two", "John 1:1", "a")
			g.mustSend("note", n)
			g.put("Glossa/Both.md", strings.Replace(g.file("Glossa/Both.md"), "line two", "line two from Obsidian", 1))
			g.setNote(n, map[string]any{"body": "line one\nline two from Glossa"})
			fileBefore := g.file("Glossa/Both.md")

			o := g.mustSync("now")
			if len(o.Conflicts) != 1 || o.UpdatedThere != 0 || o.UpdatedHere != 0 {
				t.Fatalf("sync: %+v", o)
			}
			c := o.Conflicts[0]
			if c.ItemID != n || !strings.Contains(c.GlossaExcerpt, "Glossa") || !strings.Contains(c.TheirsExcerpt, "Obsidian") || strings.Contains(c.GlossaExcerpt, "line one") {
				t.Errorf("conflict: %+v", c)
			}
			if c.Choices["theirs"].Label != "Use Obsidian’s text" || c.Choices["glossa"].Label != "Keep Glossa’s text" || c.Choices["both"].Label != "Keep both" {
				t.Errorf("choices: %+v", c.Choices)
			}
			if g.file("Glossa/Both.md") != fileBefore || g.getNote(n).Body != "line one\nline two from Glossa" {
				t.Fatal("something changed before the person chose")
			}
			g.resolve("note", n, choice)
			switch choice {
			case "theirs":
				if g.getNote(n).Body != "line one\nline two from Obsidian" || g.file("Glossa/Both.md") != fileBefore {
					t.Errorf("use Obsidian's: %q", g.getNote(n).Body)
				}
			case "glossa":
				if g.getNote(n).Body != "line one\nline two from Glossa" || !strings.Contains(g.file("Glossa/Both.md"), "two from Glossa") || strings.Contains(g.file("Glossa/Both.md"), "Obsidian") {
					t.Errorf("keep Glossa's: %s", g.file("Glossa/Both.md"))
				}
			case "both":
				cp := g.findNote("Both (from Obsidian)")
				if cp == nil || cp.Body != "line one\nline two from Obsidian" {
					t.Fatalf("keep both: %+v", cp)
				}
				if g.getNote(n).Body != "line one\nline two from Glossa" || !strings.Contains(g.file("Glossa/Both.md"), "two from Glossa") {
					t.Error("keep both: Glossa's text is not in the note and the file")
				}
			}
			// Settled: nothing is asked again, and nothing is changed again.
			if o := g.mustSync("now"); len(o.Conflicts) != 0 || o.UpdatedThere != 0 || (choice != "both" && len(g.notes()) != 1) {
				t.Errorf("sync after resolving: %+v", o)
			}
		})
	}
}

func TestSendingAsksRightAwayWhenBothChanged(t *testing.T) {
	g := newObRig(t)
	n := g.note("Ask", "one", "")
	g.mustSend("note", n)
	g.put("Glossa/Ask.md", strings.Replace(g.file("Glossa/Ask.md"), "one", "one from the file", 1))
	g.setNote(n, map[string]any{"body": "one from glossa"})
	var asked DialogSpec
	notices, err := g.send("note", n, func(d DialogSpec) map[string]any { asked = d; return map[string]any{"keep": "glossa"} })
	if err != nil || len(asked.Fields) != 1 || len(asked.Fields[0].Options) != 3 || !strings.Contains(strings.Join(notices, " "), "file now has Glossa") {
		t.Fatalf("%v %+v %v", err, asked, notices)
	}
	if g.getNote(n).Body != "one from glossa" || strings.Contains(g.file("Glossa/Ask.md"), "from the file") {
		t.Error("the choice was not carried out")
	}
}

func TestAFileFoundByIDWithOtherTextAsksFirst(t *testing.T) {
	// A library copy has the note, the vault has the file, and no link between them yet: no baseline, so a difference is asked about.
	g := newObRig(t)
	n := g.note("Found", "Glossa says this", "")
	g.put("Glossa/Found.md", "---\ntitle: Found\nglossa_id: "+n+"\nglossa_kind: note\n---\nThe file says that\n")
	if o := g.mustSync("now"); len(o.Conflicts) != 1 || o.UpdatedHere != 0 {
		t.Fatalf("sync: %+v", o)
	}
	g.put("Glossa/Found.md", "---\ntitle: Found\nglossa_id: "+n+"\nglossa_kind: note\n---\nGlossa says this\n")
	if o := g.mustSync("now"); len(o.Conflicts) != 0 {
		t.Fatalf("same text, no conflict: %+v", o)
	}
}

func TestImportTurnsWikilinksIntoWordsAndLeavesEmbedsAndCode(t *testing.T) {
	g := newObRig(t)
	g.put("Study/Hub.md", "---\ntitle: The hub note\ntags: [study, \"deep dive\"]\npassages: [John 3:16]\n---\n"+
		"See [[Spoke]] and [[Spoke|the spoke]] and [[Study/Spoke#Heading]] and [[Elsewhere/Ghost]] and [[Missing note|alias]].\n"+
		"Embed: ![[diagram.png]] and ![[Spoke]]\n"+
		"Tag in text #grace stays. `[[code]]` stays.\n\n```\n[[fenced]]\n```\n")
	g.put("Study/Spoke.md", "---\ntitle: Spoke title\n---\nspoke body\n")
	g.importFolder("Study")
	if c, _, _ := g.lastImport(); c != 2 {
		t.Fatalf("created %d", c)
	}
	if r := g.report(); !strings.Contains(r, "5 [[links]] were turned") || !strings.Contains(r, "2 embeds") {
		t.Errorf("report: %s", r)
	}
	hub := g.findNote("The hub note")
	if hub == nil {
		t.Fatal("no hub note")
	}
	want := "See Spoke title and the spoke and Spoke title and Ghost and alias.\n" +
		"Embed: ![[diagram.png]] and ![[Spoke]]\n" +
		"Tag in text #grace stays. `[[code]]` stays.\n\n```\n[[fenced]]\n```"
	if hub.Body != want {
		t.Errorf("body:\n%s\nwant:\n%s", hub.Body, want)
	}
	if !reflect.DeepEqual(hub.Tags, []string{"deep-dive", "study"}) || hub.Ref == nil || hub.Ref.Display != "John 3:16" {
		t.Errorf("tags and passage: %v %+v", hub.Tags, hub.Ref)
	}
	if !strings.Contains(g.file("Study/Hub.md"), "[[Spoke]]") || strings.Contains(g.file("Study/Hub.md"), "glossa_id") {
		t.Error("the file was changed by importing it")
	}
	g.importFolder("Study")
	if c, u, un := g.lastImport(); c != 0 || u != 0 || un != 2 || len(g.notes()) != 2 {
		t.Errorf("second import: %d %d %d", c, u, un)
	}
}

func TestFilesWithoutFrontMatterUseTheFileName(t *testing.T) {
	g := newObRig(t)
	raw := "# A heading\n\nThree words here.\r\nSecond line.\r\n"
	g.put("Notes/Meeting notes 2026.md", raw)
	g.put("Notes/Dashes.md", "---\nthis is a rule, not front matter\n\nstill text\n")
	g.put("Notes/BOM.md", "\xef\xbb\xbf---\ntitle: With a BOM\n---\nbody\n")
	g.put("Notes/Empty.md", "")
	g.put("Notes/Not markdown.txt", "ignored\n")
	g.put(".obsidian/hidden.md", "ignored\n")
	g.button("importAll", nil)
	if c, _, _ := g.lastImport(); c != 4 {
		t.Fatalf("created %d", c)
	}
	n := g.findNote("Meeting notes 2026")
	if n == nil || n.Body != "# A heading\n\nThree words here.\nSecond line." {
		t.Fatalf("note: %+v", n)
	}
	if d := g.findNote("Dashes"); d == nil || !strings.HasPrefix(d.Body, "---\nthis is a rule") {
		t.Errorf("a file that starts with a rule: %+v", d)
	}
	if g.findNote("With a BOM") == nil || g.findNote("Empty") == nil {
		t.Error("BOM or empty file not imported")
	}
	if b, _ := os.ReadFile(filepath.Join(g.vault, "Notes", "Meeting notes 2026.md")); string(b) != raw {
		t.Error("the file was rewritten")
	}
}

func TestBadAndHugeFilesAreSkippedWithAMessage(t *testing.T) {
	g := newObRig(t)
	g.put("In/good.md", "fine\n")
	g.put("In/latin1.md", "caf\xe9 not utf-8\n")
	g.put("In/huge.md", strings.Repeat("x", 5<<20+1))
	g.importFolder("In")
	r := g.report()
	if c, _, _ := g.lastImport(); c != 1 || !strings.Contains(r, "2 files were skipped") || !strings.Contains(r, "UTF-8") && !strings.Contains(g.statusText(), "UTF-8") {
		t.Fatalf("report: %s", r)
	}
	if len(g.notes()) != 1 {
		t.Error("a skipped file made a note")
	}
	// Sending does not overwrite a file it cannot read as its own.
	n := g.note("latin1", "x", "")
	g.put("Glossa/latin1.md", "caf\xe9\n")
	g.mustSend("note", n)
	if !g.has("Glossa/latin1 (2).md") {
		t.Errorf("files: %v", g.names("Glossa"))
	}
}

func TestAStaleIDMakesOneNoteNotOnePerImport(t *testing.T) {
	g := newObRig(t)
	g.put("Glossa/From elsewhere.md", "---\ntitle: From elsewhere\nglossa_id: 01NOSUCHNOTE\nglossa_kind: note\ntags: [x]\n---\nbody\n")
	g.put("Glossa/A sermon.md", "---\ntitle: A sermon\nglossa_id: 01NOSUCHSERMON\nglossa_kind: sermon\nglossa_doc_kind: lesson\npassages:\n  - Psalm 23\n---\nlesson text\n")
	g.importFolder(".")
	if c, _, _ := g.lastImport(); c != 2 {
		t.Fatalf("first: %d", c)
	}
	for i := 0; i < 2; i++ {
		g.importFolder(".")
		if c, _, un := g.lastImport(); c != 0 || un != 2 {
			t.Fatalf("again: %d %d", c, un)
		}
	}
	var docs []struct {
		Kind, Title string
		Passages    []struct{ Display string }
	}
	g.run("document.list", map[string]any{}, &docs)
	if len(docs) != 1 || docs[0].Kind != "lesson" || docs[0].Title != "A sermon" || len(docs[0].Passages) != 1 || len(g.notes()) != 1 {
		t.Fatalf("documents: %+v", docs)
	}
}

func TestPassagesThatCannotBeAttachedAreSaidSo(t *testing.T) {
	g := newObRig(t)
	g.put("In/p.md", "---\ntitle: P\npassages: [\"Hezekiah 99:1\", John 1:1, Romans 8:1]\n---\nx\n")
	g.importFolder("In")
	n := g.findNote("P")
	if n == nil || n.Ref == nil || n.Ref.Display != "John 1:1" || !strings.Contains(g.report(), "2 passages were not attached") {
		t.Fatalf("%+v %s", n, g.report())
	}
}

func TestSermonsRoundTripAndTheirPassagesChange(t *testing.T) {
	g := newObRig(t)
	s := g.sermon("Round trip", "First draft", "Romans 8:28-30")
	g.mustSend("sermon", s)
	g.put("Glossa/Round trip.md", strings.Replace(strings.Replace(g.file("Glossa/Round trip.md"), "First draft", "Second draft", 1), "  - Romans 8:28-30\n", "  - Romans 8:28-30\n  - Jn 3:16\n", 1))
	o := g.mustSync("now")
	if o.UpdatedHere != 1 {
		t.Fatalf("sync: %+v", o)
	}
	var d struct {
		Body     string
		Passages []struct{ Display string }
	}
	g.run("document.get", map[string]string{"id": s}, &d)
	if d.Body != "Second draft" || len(d.Passages) != 2 || d.Passages[1].Display != "John 3:16" {
		t.Fatalf("sermon: %+v", d)
	}
	if o := g.mustSync("now"); o.UpdatedThere != 0 || o.UpdatedHere != 0 {
		t.Errorf("sync after: %+v", o)
	}
	// A note's passage changes too, and "Jn 3:16" in a file is the same passage as "John 3:16" in Glossa.
	n := g.note("Pass", "x", "John 3:16")
	g.mustSend("note", n)
	g.put("Glossa/Pass.md", strings.Replace(g.file("Glossa/Pass.md"), "John 3:16", "Rom 8:1", 1))
	g.mustSync("now")
	if g.getNote(n).Ref == nil || g.getNote(n).Ref.Display != "Romans 8:1" {
		t.Errorf("passage: %+v", g.getNote(n).Ref)
	}
	g.put("Glossa/Pass.md", strings.Replace(g.file("Glossa/Pass.md"), "Romans 8:1", "Rom 8:1", 1))
	if o := g.mustSync("now"); o.UpdatedHere != 0 || o.UpdatedThere != 0 || len(o.Conflicts) != 0 {
		t.Errorf("another spelling of one passage is a change: %+v", o)
	}
}

func TestNothingIsOfferedWithoutAVaultAndAProblemIsSaid(t *testing.T) {
	g := newObBare(t)
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "obsidian"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "obsidian"}); err != nil {
		t.Fatal(err)
	}
	n := g.note("N", "x", "")
	if l := g.labels("note", n); l != "" {
		t.Errorf("entries with no vault: %s", l)
	}
	if _, err := g.send("note", n, nil); err == nil || !strings.Contains(err.Error(), "Choose your Obsidian vault") {
		t.Errorf("send with no vault: %v", err)
	}
	if _, err := g.sync("now"); err == nil {
		t.Error("a sync with no vault")
	}
	if s := g.statusText(); !strings.Contains(s, "Choose your Obsidian vault folder") {
		t.Errorf("status: %s", s)
	}
	g.setVault(g.vault)
	if l := g.labels("note", n); l != "Send to Obsidian" {
		t.Errorf("entries: %s", l)
	}
	if notices := g.button("check", nil); len(notices) != 1 || !strings.Contains(notices[0], "“Glossa”") {
		t.Errorf("check: %v", notices)
	}
	if names := g.names("."); len(names) != 0 {
		t.Errorf("the check left files behind: %v", names)
	}
	g.mustSend("note", n)
	if err := os.RemoveAll(g.vault); err != nil {
		t.Fatal(err)
	}
	if s := g.statusText(); !strings.Contains(s, "not there any more") {
		t.Errorf("status after the vault went: %s", s)
	}
	if _, err := g.sync("now"); err == nil || !strings.Contains(err.Error(), "not there any more") {
		t.Errorf("sync after the vault went: %v", err)
	}
	// Turned off, it takes no part in Sync now.
	g.m.setEnabled(ctx, g.env, "obsidian", false)
	for _, s := range g.m.SyncSources() {
		if s.ID == "obsidian" {
			t.Error("a plugin that is off is offered to the sync")
		}
	}
}

func TestChoosingAnotherVaultForgetsTheLinks(t *testing.T) {
	g := newObRig(t)
	n := g.note("Moves", "x", "")
	g.mustSend("note", n)
	if len(g.links()) != 1 || !strings.Contains(g.statusText(), "1 note or sermon is linked") {
		t.Fatalf("links: %v %s", g.links(), g.statusText())
	}
	first := g.vault
	g.setVault(t.TempDir())
	if strings.Contains(g.statusText(), "linked to files") {
		t.Error("the card still counts links of the old vault")
	}
	g.mustSend("note", n)
	if !g.has("Glossa/Moves.md") || len(g.links()) != 1 {
		t.Errorf("send to the new vault: %v", g.names("Glossa"))
	}
	if _, err := os.Stat(filepath.Join(first, "Glossa", "Moves.md")); err != nil {
		t.Error("the old file went")
	}
}

func TestMovingTheVaultFolderKeepsTheNotesMatched(t *testing.T) {
	g := newObRig(t)
	n := g.note("Relative", "x", "")
	g.mustSend("note", n)
	moved := filepath.Join(t.TempDir(), "renamed vault")
	if err := os.Rename(g.vault, moved); err != nil {
		t.Fatal(err)
	}
	g.setVault(moved)
	// A different vault path forgets links, so this is a fresh start, and the existing file is found by its id.
	o := g.mustSync("now")
	if o.UpdatedThere != 0 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 || len(g.names("Glossa")) != 1 || len(g.notes()) != 1 {
		t.Fatalf("sync: %+v %v", o, g.names("Glossa"))
	}
}

func TestFrontMatterRoundTripsAwkwardText(t *testing.T) {
	titles := []string{"Plain", "Colon: in the middle", "ends with colon:", "# hash", "has #hash", "\"quoted\"", "it's", "true", "123", "2026-01-02", "- dash", "[brackets]", "{braces}", "tab\there",
		" leading", "trailing ", "unicode é ñ 日本", "back\\slash", "a: b: c", "null", "~", "*star", "&amp", "!bang", "%pct", "@at", "`tick`", "https://example.com/x?y=1#z"}
	g := newObRig(t)
	ids := map[string]string{}
	for i, in := range titles {
		id := g.note(in, "b"+fmt.Sprint(i), "John 3:16", "a b", "c")
		ids[id] = in
		g.mustSend("note", id)
	}
	// Reading each file back gives the note it was written from: nothing is a change, and the titles are unchanged.
	g.button("importAll", nil)
	if c, u, un := g.lastImport(); c != 0 || u != 0 || un != len(titles) {
		t.Fatalf("import: %d %d %d", c, u, un)
	}
	o := g.mustSync("now")
	if o.UpdatedThere != 0 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 {
		t.Fatalf("sync: %+v", o)
	}
	for id, in := range ids {
		if got := g.getNote(id).Title; got != in {
			t.Errorf("%q came back as %q", in, got)
		}
	}
}

func TestFrontMatterReadsWhatObsidianWrites(t *testing.T) {
	g := newObRig(t)
	src := "---\r\ntitle: 'It''s here'\r\ntags:\r\n  - one\r\n  - \"two words\"\r\n  - \"#three\"\r\npassages: [John 3:16, \"Rom 8:28-30\"]\r\nstatus: draft # a comment\r\nlinks:\r\n  - a\r\n  - b\r\nsummary: |\r\n  multi\r\n  line\r\n---\r\nbody\r\n"
	g.put("Glossa/It.md", src)
	g.mustSync("now")
	n := g.findNote("It's here")
	if n == nil || !reflect.DeepEqual(n.Tags, []string{"one", "three", "two-words"}) || n.Ref == nil || n.Ref.Display != "John 3:16" || n.Body != "body" {
		t.Fatalf("%+v", n)
	}
	// A rewrite keeps the keys Glossa does not write, as they were.
	g.setNote(n.ID, map[string]any{"body": "body 2"})
	g.mustSync("now")
	out := g.file("Glossa/It.md")
	for _, want := range []string{"status: draft # a comment\n", "links:\n  - a\n  - b\n", "summary: |\n  multi\n  line\n", "body 2\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("the file lacks %q:\n%s", want, out)
		}
	}
	// Not front matter: a rule and some text, an unclosed block, a block of prose.
	g.put("Glossa/Rule.md", "---\nnot: ok: really\n- x\nprose line here\n---\nafter")
	g.put("Glossa/Unclosed.md", "---\ntitle: x\nno closing line")
	g.mustSync("now")
	if g.findNote("Rule") == nil || g.findNote("Unclosed") == nil || g.findNote("x") != nil {
		t.Error("text that is not front matter was read as front matter")
	}
}

func TestAJunctionCannotLeadOutOfTheVault(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions exist on Windows only")
	}
	g := newObRig(t)
	outside := t.TempDir()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(g.vault, "Glossa"), outside).CombinedOutput(); err != nil {
		t.Skipf("cannot make a junction: %v %s", err, out)
	}
	n := g.note("Through a junction", "x", "")
	if _, err := g.send("note", n, nil); err == nil {
		t.Fatal("written through a junction")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("written through the junction: %v", entries)
	}
	os.WriteFile(filepath.Join(outside, "x.md"), []byte("secret\n"), 0o644)
	g.mustSync("now")
	if g.findNote("x") != nil {
		t.Fatal("read through the junction")
	}
}

func TestEveryNoteIsReachedBeyondTheFirstPage(t *testing.T) {
	if testing.Short() {
		t.Skip("makes 505 notes")
	}
	g := newObRig(t)
	for i := 0; i < 505; i++ {
		g.note(fmt.Sprintf("Note %03d", i), "x", "")
	}
	o := g.mustSync(connect.SyncAll)
	if o.UpdatedThere != 505 || len(g.names("Glossa")) != 505 {
		t.Fatalf("%+v, %d files", o, len(g.names("Glossa")))
	}
}
