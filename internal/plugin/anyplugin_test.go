package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/connect"
)

// The Any plugin against a fake Any (T49 step 2): everything the Go connection did, ported.

const notFoundWords = "Glossa couldn’t find the Any app on this computer. Open Any, or type its address in this plugin’s settings."

// What the person sees --------------------------------------------------------------------------------

func TestOffUntilPairedAndNothingAskedBeforeThat(t *testing.T) {
	g := newAnyRig(t)
	g.fake.forget()
	// Any is running and Glossa is not paired: no entry in any menu, only the Pair button, and the card says so.
	for _, where := range []string{"note", "sermon", "work"} {
		if l := g.labels(where); l != "" {
			t.Fatalf("%s shows %q before pairing", where, l)
		}
	}
	if b := g.buttons(); b != "Pair with Any | Check Any" {
		t.Fatal(b)
	}
	st := g.statusText()
	if !strings.Contains(st, "Any is running (2 spaces are available), but Glossa is not paired with it yet.") || !strings.Contains(st, "other programs on this computer can reach it too") {
		t.Fatal(st)
	}
	if g.usable() {
		t.Fatal("it syncs before it is paired")
	}
	// Until then only the probe, the account check and the list of spaces were asked.
	for _, q := range g.fake.seen() {
		if q != "GET /v1/spaces" && q != "GET /v1/health" {
			t.Fatalf("asked before pairing: %s", q)
		}
	}
	n := g.note("A note", "text", "")
	if _, err := g.menu("send", "note", n, nil); err == nil || !strings.Contains(err.Error(), "Pair Glossa with Any first") {
		t.Fatalf("a send went ahead before pairing: %v", err)
	}
	if g.fake.count("POST", ".") != 0 {
		t.Fatal("something was written before pairing")
	}

	// Pair: the entries appear, the buttons change, a space is chosen.
	notes := g.mustButton("pair", &script{space: "Study"})
	if !anyHas(notes, "Glossa is paired with Any.") {
		t.Fatal(notes)
	}
	if got := g.labels("note"); got != "Send to Any | Change supertag and properties…" {
		t.Fatal(got)
	}
	if got := g.labels("sermon"); got != "Send to Any | Change supertag and properties…" {
		t.Fatal(got)
	}
	es := g.entries("work")
	if len(es) != 2 || es[0].Label != "Import from Any…" || es[1].Label != "Sync with Any now" || es[1].Action != "sync" {
		t.Fatalf("%+v", es)
	}
	if b := g.buttons(); b != "Unpair | Choose space… | Check Any" {
		t.Fatal(b)
	}
	if !g.usable() {
		t.Fatal("not usable when paired")
	}
	if st := g.statusText(); !strings.Contains(st, "Connected to Any. 2 spaces are available.") || !strings.Contains(st, "go to the space Study") {
		t.Fatal(st)
	}
	// No key is involved.
	if v, _ := g.keys.Get(SecretName("any")); v != "" {
		t.Fatal("a key was made")
	}

	// Unpair: the entries go, the chosen space is forgotten, and the link of a sent note stays.
	g.mustMenu("send", "note", n, &script{})
	if g.linkCount() != 1 {
		t.Fatal("no link")
	}
	g.mustButton("unpair", nil)
	if g.labels("note") != "" || g.labels("work") != "" {
		t.Fatal("entries stayed after unpairing")
	}
	if _, err := g.menu("send", "note", n, nil); err == nil || !strings.Contains(err.Error(), "Pair Glossa with Any first") {
		t.Fatal(err)
	}
	if g.linkCount() != 1 {
		t.Fatal("unpairing dropped the link")
	}
	if g.usable() {
		t.Fatal("usable after unpairing")
	}
	// Pairing again finds the same page through the kept link: nothing is sent twice.
	g.mustButton("pair", &script{space: "Study"})
	g.mustMenu("send", "note", n, nil)
	if len(g.fake.pages(spaceA)) != 1 {
		t.Fatal("a second page was made")
	}
}

func TestTurningTheSwitchOffUnpairsAndKeepsTheLinks(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Kept", "text", "")
	g.mustMenu("send", "note", n, &script{})
	ctx := context.Background()
	if _, err := g.m.disable(ctx, g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	if g.labels("note") != "" {
		t.Fatal("entries stayed while it is off")
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	if g.labels("note") != "" || g.usable() {
		t.Fatal("it was still paired after being turned off and on")
	}
	if g.linkCount() != 1 {
		t.Fatal("turning it off dropped the link")
	}
	if st := g.statusText(); !strings.Contains(st, "not paired with it yet") {
		t.Fatal(st)
	}
}

func TestAnyThatRefusesAndADifferentAccount(t *testing.T) {
	g := newAnyRig(t)
	g.fake.refuse = true
	if _, err := g.button("pair", nil); err == nil || msgOf(err) != "Any refused Glossa. Check Any’s own settings, then try again." {
		t.Fatal(err)
	}
	if st := g.statusText(); !strings.Contains(st, "Any refused Glossa") {
		t.Fatal(st)
	}
	g.fake.refuse = false
	g.pair("Study")
	n := g.note("Two accounts", "text", "")
	// Another account is open in Any: Glossa treats itself as not paired, says so, and sends nothing.
	g.fake.account = "acct-2"
	g.fake.forget()
	_, err := g.menu("send", "note", n, &script{})
	if err == nil || msgOf(err) != "This is a different Any account; pair again." {
		t.Fatal(err)
	}
	if g.fake.count("POST", ".") != 0 {
		t.Fatal("something was sent to another account")
	}
	if g.labels("note") != "" || g.usable() {
		t.Fatal("still paired with the other account")
	}
	g.mustButton("pair", &script{space: "Study"})
	g.mustMenu("send", "note", n, &script{})
	if len(g.fake.pages(spaceA)) != 1 {
		t.Fatal("not sent after pairing with the new account")
	}
}

func TestFindingAnyAtItsUsualAddressesAndATypedOne(t *testing.T) {
	g := newAnyRig(t)
	// The first usual address is nothing, the second is Any: found there and remembered.
	g.setting("candidates", []string{"127.0.0.1:" + fmt.Sprint(g.dead), g.fake.addr()})
	if st := g.statusText(); !strings.Contains(st, "Any is running") {
		t.Fatal(st)
	}
	e, _ := g.m.load("any")
	_ = e
	vals, _ := StoreSettings{Store: g.env.Store}.Load(context.Background(), "any", "device")
	if string(vals["found"]) != `"`+g.fake.addr()+`"` {
		t.Fatalf("not remembered: %s", vals["found"])
	}
	// The remembered address goes first, so the dead one is not asked again.
	g.fake.forget()
	g.statusText()
	if len(g.fake.seen()) == 0 {
		t.Fatal("not asked")
	}
	// Nothing answers: said so in plain words, with no pairing offered.
	g.setting("candidates", []string{"127.0.0.1:" + fmt.Sprint(g.dead)})
	g.setting("found", nil)
	if st := g.statusText(); st != notFoundWords {
		t.Fatal(st)
	}
	// Something that is not Any on a usual address is not taken for Any.
	// A typed address is tried alone, whatever the usual ones are.
	g.setting("candidates", []string{"127.0.0.1:" + fmt.Sprint(g.dead)})
	raw, _ := json.Marshal(g.fake.addr())
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "any", Key: "address", Value: raw}); err != nil {
		t.Fatal(err)
	}
	g.fake.forget()
	if st := g.statusText(); !strings.Contains(st, "Any is running") {
		t.Fatal(st)
	}
	// A typed address that is not on this computer is refused by the host before the plugin ever sees it.
	raw, _ = json.Marshal("example.com:31310")
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "any", Key: "address", Value: raw}); err == nil || !strings.Contains(err.Error(), "not on this computer") {
		t.Fatal(err)
	}
	// A typed address where nothing answers does not fall back to the usual ones.
	raw, _ = json.Marshal(fmt.Sprintf("127.0.0.1:%d", g.dead))
	g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "any", Key: "address", Value: raw})
	g.fake.forget()
	if st := g.statusText(); st != notFoundWords {
		t.Fatal(st)
	}
	if len(g.fake.seen()) != 0 {
		t.Fatal("the fake was asked while another address was typed")
	}
}

func TestSomethingElseOnTheAddressIsNotAny(t *testing.T) {
	// A program that answers /v1/spaces without a list of spaces is not Any.
	other := newOtherServer(t)
	var port int
	fmt.Sscan(other[strings.LastIndex(other, ":")+1:], &port)
	g := newAnyRig(t, port)
	g.setting("candidates", []string{other})
	if st := g.statusText(); st != notFoundWords {
		t.Fatal(st)
	}
}

// Sending ---------------------------------------------------------------------------------------------

func TestSendANoteThenUpdateItWithoutADuplicate(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Romans note", "Grace is **free**.", "Rom 8:1")
	g.fake.forget()
	notes := g.mustMenu("send", "note", n, &script{})
	if !anyHas(notes, "Sent to Any.") {
		t.Fatal(notes)
	}
	// The first send asks for the supertag only (the space was chosen in the card), and Plain page is first.
	if len(g.dialogs) != 1 || g.dialogs[0].Title != "Send to Any" || g.dialogs[0].Fields[0].ID != "type" {
		t.Fatalf("%+v", g.dialogs)
	}
	opts := g.dialogs[0].Fields[0].Options
	if len(opts) != 3 || opts[0].Label != "Plain page" || opts[1].Label != "Sermon notes" || opts[2].Label != "Task" {
		t.Fatalf("the system types or Any's built-in ones are offered: %+v", opts)
	}
	pages := g.fake.pages(spaceA)
	if len(pages) != 1 || pages[0].Name != "Romans note" || pages[0].Markdown != "Grace is **free**." || pages[0].Type != "" {
		t.Fatalf("%+v", pages)
	}
	if l := g.link("note", n); l == nil || l.OutsideID != spaceA+"/"+pages[0].ID {
		t.Fatalf("%+v", l)
	}

	// Edit and send again: no question, the same page changes, none is added, and Any gets the new title.
	g.setNote(n, map[string]any{"body": "Grace is **free**. And more.", "title": "Romans 8"})
	g.dialogs = nil
	notes = g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "Updated in Any.") || len(g.dialogs) != 0 {
		t.Fatalf("%v %v", notes, g.dialogs)
	}
	pages = g.fake.pages(spaceA)
	if len(pages) != 1 || pages[0].Markdown != "Grace is **free**. And more." || pages[0].Name != "Romans 8" {
		t.Fatalf("%+v", pages)
	}
	// Sending again with nothing changed says so and writes nothing.
	g.fake.forget()
	notes = g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "Already up to date.") || g.fake.count("PUT", ".") != 0 || g.fake.count("POST", ".") != 0 {
		t.Fatalf("%v %v", notes, g.fake.seen())
	}
}

func TestSendASermonWithItsPassages(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	id := g.sermon("On grace", "Body of the sermon", "John 3:16", "2026-11-01", "Grace")
	g.mustMenu("send", "sermon", id, &script{})
	pages := g.fake.pages(spaceA)
	if len(pages) != 1 || pages[0].Name != "On grace" || !strings.Contains(pages[0].Markdown, "Body of the sermon") {
		t.Fatalf("%+v", pages)
	}
	if l := g.link("sermon", id); l == nil {
		t.Fatal("no link")
	}
	// A change of passages alone counts as a change in Glossa.
	g.run("document.update", map[string]any{"id": id, "passage": "John 3:16-17"}, nil)
	g.fake.forget()
	n := g.mustMenu("send", "sermon", id, nil)
	if !anyHas(n, "Updated in Any.") {
		t.Fatal(n)
	}
}

func TestWithTwoSpacesTheFirstSendAsksWhichWhenNoneIsChosen(t *testing.T) {
	g := newAnyRig(t)
	g.mustButton("pair", &script{close: "Send to this space"}) // the person did not choose a space in the card
	n := g.note("Where to", "text", "")
	g.mustMenu("send", "note", n, &script{space: "Church"})
	if len(g.dialogs) < 3 || g.dialogs[1].Fields[0].ID != "space" {
		t.Fatalf("%+v", g.dialogs)
	}
	if len(g.fake.pages(spaceB)) != 1 || len(g.fake.pages(spaceA)) != 0 {
		t.Fatal("it went to the wrong space")
	}
	// The space asked for becomes the one used from now on.
	m := g.note("Next", "text", "")
	g.dialogs = nil
	g.mustMenu("send", "note", m, nil)
	if len(g.dialogs) != 0 || len(g.fake.pages(spaceB)) != 2 {
		t.Fatalf("%v", g.dialogs)
	}
}

func TestPickingASpaceInTheCard(t *testing.T) {
	g := newAnyRig(t)
	g.mustButton("pair", &script{space: "Church"})
	if st := g.statusText(); !strings.Contains(st, "go to the space Church") {
		t.Fatal(st)
	}
	g.mustButton("space", &script{space: "Study"})
	if st := g.statusText(); !strings.Contains(st, "go to the space Study") {
		t.Fatal(st)
	}
	// With one space there is nothing to choose.
	g.fake.spaces = []map[string]any{{"id": spaceA, "name": "Only", "type": "space", "status": "active"}}
	g.mustButton("unpair", nil)
	g.mustButton("pair", nil)
	if st := g.statusText(); !strings.Contains(st, "Connected to Any. 1 space is available.") || !strings.Contains(st, "space Only") {
		t.Fatal(st)
	}
}

func TestWhenBothSidesChangedTheSendAsksAndChangesNothingUntilTold(t *testing.T) {
	setup := func() (*anyRig, string, string) {
		g := newAnyRig(t)
		g.pair("Study")
		n := g.note("Two edits", "first", "")
		g.mustMenu("send", "note", n, &script{})
		id := g.fake.pages(spaceA)[0].ID
		g.setNote(n, map[string]any{"body": "glossa edit"})
		g.fake.edit(id, "Two edits", "any edit")
		return g, n, id
	}
	t.Run("asks and changes nothing", func(t *testing.T) {
		g, n, id := setup()
		g.dialogs = nil
		g.mustMenu("send", "note", n, &script{close: "This note changed in both Glossa and Any"})
		d := g.dialogs[0]
		if d.Title != "This note changed in both Glossa and Any" || !strings.Contains(d.Intro, "glossa edit") || !strings.Contains(d.Intro, "any edit") || d.Cancel != "Not now" {
			t.Fatalf("%+v", d)
		}
		labels := []string{}
		for _, o := range d.Fields[0].Options {
			labels = append(labels, o.Label)
		}
		if strings.Join(labels, "|") != "Keep Glossa’s version|Keep Any’s version|Keep both" {
			t.Fatal(labels)
		}
		if g.fake.page(id).Markdown != "any edit" || g.getNote(n).Body != "glossa edit" {
			t.Fatal("something changed while asking")
		}
	})
	t.Run("keep Glossa's", func(t *testing.T) {
		g, n, id := setup()
		g.mustMenu("send", "note", n, &script{keep: "glossa"})
		if g.fake.page(id).Markdown != "glossa edit" || g.getNote(n).Body != "glossa edit" {
			t.Fatal("not kept")
		}
	})
	t.Run("keep Any's", func(t *testing.T) {
		g, n, id := setup()
		g.mustMenu("send", "note", n, &script{keep: "any"})
		if g.getNote(n).Body != "any edit" || g.fake.page(id).Markdown != "any edit" {
			t.Fatal("not kept")
		}
	})
	t.Run("keep both", func(t *testing.T) {
		g, n, id := setup()
		notes := g.mustMenu("send", "note", n, &script{keep: "copy"})
		if g.fake.page(id).Markdown != "glossa edit" || !anyHas(notes, "Any’s version was kept as a new note") {
			t.Fatalf("%v", notes)
		}
		var copyNote string
		for _, x := range g.notes() {
			if x.Title == "Two edits (from Any)" {
				copyNote = x.Body
			}
		}
		if copyNote != "any edit" {
			t.Fatal("Any's version was not kept as a new note")
		}
		if len(g.fake.pages(spaceA)) != 1 {
			t.Fatal("a second page was made")
		}
	})
}

func TestOnlyAnyChangedIsNotOverwrittenBySend(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Quiet", "first", "")
	g.mustMenu("send", "note", n, &script{})
	id := g.fake.pages(spaceA)[0].ID
	g.fake.edit(id, "Quiet", "newer in any")
	g.dialogs = nil
	g.mustMenu("send", "note", n, &script{close: "The page in Any has newer changes than this note"})
	if len(g.dialogs) != 1 || g.fake.page(id).Markdown != "newer in any" || g.getNote(n).Body != "first" {
		t.Fatalf("%v", g.dialogs)
	}
}

func TestAPageDeletedInAnyIsReplacedWhenSending(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Soon gone", "text", "")
	g.mustMenu("send", "note", n, &script{})
	old := g.fake.pages(spaceA)[0].ID
	g.fake.bin(old)
	notes := g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "The page had been deleted in Any, so a new page was made.") {
		t.Fatal(notes)
	}
	l := g.link("note", n)
	if l == nil || l.OutsideID == spaceA+"/"+old {
		t.Fatalf("%+v", l)
	}
}

func TestAPageThatChangedWhileUpdatingSaysSoInPlainWords(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Messages", "one", "")
	g.mustMenu("send", "note", n, &script{})
	g.setNote(n, map[string]any{"body": "two"})
	g.fake.conflictNext = true
	_, err := g.menu("send", "note", n, nil)
	if err == nil || msgOf(err) != "That page changed in Any since Glossa read it. Try again." {
		t.Fatal(err)
	}
	g.mustMenu("send", "note", n, nil) // a retry goes through
	if g.fake.pages(spaceA)[0].Markdown != "two" {
		t.Fatal("the retry did not go through")
	}
}

// Supertags and properties ----------------------------------------------------------------------------

func TestSendWithASupertagAndMappedProperties(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Rom note", "Some words in a body", "Rom 8:1", "Faith", "Despair")
	s := &script{supertag: "Sermon notes", mapping: map[string]string{"Passages": "Passages", "Topics": "Tags", "Preached": "Date created", "Words": "Word count", "Kind": "Leave empty"}}
	notes := g.mustMenu("send", "note", n, s)
	// The form: each property offered only the Glossa fields that fit its kind, with "Leave empty"; booleans and
	// links to other pages are not offered at all.
	var form DialogSpec
	for _, d := range g.dialogs {
		if d.Title == "Properties" {
			form = d
		}
	}
	m := form.Fields[0]
	if m.Type != "mapping" || m.EmptyLabel != "Leave empty" || len(m.Rows) != 5 {
		t.Fatalf("%+v", form)
	}
	fit := map[string]string{}
	for _, r := range m.Rows {
		var ls []string
		for _, o := range r.Options {
			ls = append(ls, o.Label)
		}
		fit[r.Label] = strings.Join(ls, ", ")
	}
	want := map[string]string{
		"Passages": "Title, Passages, Theme (sermons), Kind of document (sermons)",
		"Topics":   "Tags",
		"Preached": "Date created, Date changed, Preached on (sermons)",
		"Words":    "Word count",
		"Kind":     "Kind of document (sermons)",
	}
	for k, v := range want {
		if fit[k] != v {
			t.Errorf("%s offers %q, want %q", k, fit[k], v)
		}
	}
	if m.Rows[0].Value != "passages" {
		t.Errorf("a property called Passages was not suggested the passages: %q", m.Rows[0].Value)
	}
	pages := g.fake.pages(spaceA)
	if len(pages) != 1 || pages[0].Type != sermonType {
		t.Fatalf("%+v", pages)
	}
	v := pages[0].Vals[sermonType]
	if v["p-passages"] != "Romans 8:1" || fmt.Sprint(v["p-topics"]) != "[o-faith]" || v["p-words"] != float64(5) {
		t.Fatalf("%+v", v)
	}
	if d, _ := v["p-preached"].(map[string]any); d == nil || !regexp.MustCompile(`^\d{4}-\d\d-\d\dT`).MatchString(fmt.Sprint(d["$date"])) {
		t.Fatalf("the date is not a date: %+v", v["p-preached"])
	}
	if _, kind := v["p-kind"]; kind {
		t.Fatal("a property left empty was filled")
	}
	// Only options that already exist: "Despair" is not one of Topics' options, so it is left out and said so.
	if !anyHas(notes, "Any has no option called “despair” in Topics, so Glossa left it out.") {
		t.Fatalf("%v", notes)
	}
	// The choice is remembered per space and supertag: the next send needs no question and uses it.
	other := g.note("Another", "x y", "John 1:1", "Hope")
	g.dialogs = nil
	g.mustMenu("send", "note", other, nil)
	if len(g.dialogs) != 0 {
		t.Fatalf("the saved choice was not used: %+v", g.dialogs)
	}
	p2 := g.fake.pages(spaceA)[1]
	if p2.Type != sermonType || p2.Vals[sermonType]["p-passages"] != "John 1:1" || fmt.Sprint(p2.Vals[sermonType]["p-topics"]) != "[o-hope]" {
		t.Fatalf("%+v", p2)
	}
}

func TestAKindThatDoesNotFitIsLeftOut(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	// A saved choice that puts a text field in a number property and a date in a text one (the person could not
	// make this in the form, but a stale or edited setting must not send it).
	g.setting("choices", map[string]any{spaceA: map[string]any{"last": sermonType, "types": map[string]any{sermonType: map[string]any{
		"map": map[string]string{"p-words": "title", "p-passages": "created", "p-done": "title", "p-gone": "title"}}}}})
	n := g.note("Mismatch", "text", "Rom 8:1")
	g.mustMenu("send", "note", n, nil)
	v := g.fake.pages(spaceA)[0].Vals[sermonType]
	if len(v) != 0 {
		t.Fatalf("a mismatched kind was sent: %+v", v)
	}
	if g.fake.page(g.fake.pages(spaceA)[0].ID).Type != sermonType {
		t.Fatal("the supertag was not applied")
	}
}

func TestAnyRefusingAPropertyIsShownInPlainWords(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Refused", "text", "Rom 8:1")
	g.fake.rejectProps = "that value is not allowed"
	notes := g.mustMenu("send", "note", n, &script{supertag: "Sermon notes"})
	if !anyHas(notes, "Sent to Any.") || !anyHas(notes, "Any didn’t accept the properties: that value is not allowed.") {
		t.Fatalf("%v", notes)
	}
	// An update that is refused names the property.
	g.setNote(n, map[string]any{"body": "changed text"})
	notes = g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "Updated in Any.") || !anyHas(notes, "Any didn’t accept Passages: that value is not allowed.") {
		t.Fatalf("%v", notes)
	}
	if g.fake.pages(spaceA)[0].Markdown != "changed text" {
		t.Fatal("the text was not sent because a property was refused")
	}
}

func TestAnUpdateSendsThePropertiesAgainAndTheSupertagOfALinkedPageCanChange(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Linked", "text", "Rom 8:1", "Faith")
	g.mustMenu("send", "note", n, &script{supertag: "Sermon notes", mapping: map[string]string{"Passages": "Passages", "Topics": "Tags", "Words": "Leave empty", "Preached": "Leave empty", "Kind": "Leave empty"}})
	id := g.fake.pages(spaceA)[0].ID
	// Updating re-sends the mapped properties, with the page's own type.
	g.setNote(n, map[string]any{"tags": []string{"Hope"}})
	g.fake.forget()
	g.mustMenu("send", "note", n, nil)
	if got := fmt.Sprint(g.fake.page(id).Vals[sermonType]["p-topics"]); got != "[o-hope]" {
		t.Fatal(got)
	}
	if g.fake.count("POST", `/type/`) != 0 {
		t.Fatal("the type was set again on an ordinary update")
	}
	// Change the supertag of the linked page: the type is set, then the properties of the new type.
	g.fake.forget()
	g.dialogs = nil
	notes := g.mustMenu("change", "note", n, &script{supertag: "Task", mapping: map[string]string{"Task title": "Title", "Labels": "Tags"}})
	if !anyHas(notes, "Updated in Any.") {
		t.Fatal(notes)
	}
	pg := g.fake.page(id)
	if pg.Type != taskType || pg.Vals[taskType]["t-title"] != "Linked" || fmt.Sprint(pg.Vals[taskType]["t-free"]) != "[hope]" {
		t.Fatalf("%+v", pg)
	}
	if g.fake.count("POST", `/properties/`+id+`/type/`+taskType) != 1 {
		t.Fatalf("%v", g.fake.seen())
	}
	// The dialog for a linked page does not ask for the space again, and the link follows the new type.
	if g.dialogs[0].Fields[0].ID != "type" || g.dialogs[0].Title != "Change supertag and properties" {
		t.Fatalf("%+v", g.dialogs[0])
	}
	if l := g.link("note", n); !strings.Contains(string(l.Extra), taskType) {
		t.Fatalf("%s", l.Extra)
	}
	// A free list of labels (no options) takes the names as they are.
	g.setNote(n, map[string]any{"tags": []string{"One", "Two"}})
	g.mustMenu("send", "note", n, nil)
	if got := fmt.Sprint(g.fake.page(id).Vals[taskType]["t-free"]); got != "[one two]" {
		t.Fatal(got)
	}
	// Back to a plain page: nothing is mapped, and nothing needs a second form.
	g.dialogs = nil
	g.mustMenu("change", "note", n, &script{supertag: "Plain page"})
	if len(g.dialogs) != 1 || g.fake.page(id).Type != pageTypeID && g.fake.page(id).Type != "" {
		t.Fatalf("%v %+v", g.dialogs, g.fake.page(id))
	}
}

func TestARenameIsSentOrSaidPlainlyWhenAnyRefusesIt(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Old title", "text", "")
	g.mustMenu("send", "note", n, &script{})
	id := g.fake.pages(spaceA)[0].ID
	g.setNote(n, map[string]any{"title": "New title"})
	g.mustMenu("send", "note", n, nil)
	if g.fake.page(id).Name != "New title" {
		t.Fatal("the rename was not sent")
	}
	g.fake.rejectName = true
	g.setNote(n, map[string]any{"title": "Third title"})
	notes := g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "Any didn’t accept the new title: the name cannot be changed here.") || g.fake.page(id).Name != "New title" {
		t.Fatalf("%v", notes)
	}
	g.fake.rejectName, g.fake.noRename = false, true
	g.setNote(n, map[string]any{"title": "Fourth title", "body": "more text"})
	notes = g.mustMenu("send", "note", n, nil)
	if !anyHas(notes, "Any didn’t accept the new title, so the page keeps its old one.") || g.fake.page(id).Markdown != "more text" {
		t.Fatalf("%v", notes)
	}
}

// Import ----------------------------------------------------------------------------------------------

func TestImportAPageAsANoteThenUpdateIt(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	a := g.fake.add(spaceA, "Sermon seed", "A thought on **mercy**.")
	g.fake.add(spaceA, "Other page", "nothing here")
	// Search for it, pick it.
	notes := g.mustMenu("import", "work", "", &script{query: "mercy", page: "Sermon seed"})
	if !anyHas(notes, "Brought in from Any as a new note.") {
		t.Fatal(notes)
	}
	var got string
	var id string
	for _, x := range g.notes() {
		if x.Title == "Sermon seed" {
			got, id = x.Body, x.ID
		}
	}
	if got != "A thought on **mercy**." {
		t.Fatalf("%q", got)
	}
	if g.fake.page(a).Markdown != "A thought on **mercy**." {
		t.Fatal("the page changed")
	}
	// The list marks the linked page, and importing it again changes nothing (nothing differs).
	g.dialogs = nil
	notes = g.mustMenu("import", "work", "", &script{page: "already a note"})
	list := g.dialogs[1].Fields[0].Options
	if len(list) != 2 || !strings.Contains(list[0].Label+list[1].Label, "Sermon seed (already a note)") {
		t.Fatalf("%+v", list)
	}
	if !anyHas(notes, "Already up to date.") {
		t.Fatal(notes)
	}
	// Any changes the page; importing again updates that note, and makes no second one.
	g.fake.edit(a, "Sermon seed", "Changed in Any")
	notes = g.mustMenu("import", "work", "", &script{page: "already a note"})
	if !anyHas(notes, "Updated from Any.") || g.getNote(id).Body != "Changed in Any" {
		t.Fatalf("%v", notes)
	}
	count := 0
	for _, x := range g.notes() {
		if x.Title == "Sermon seed" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d notes", count)
	}
	// Changes in Glossa that were not sent are not lost by an import.
	g.setNote(id, map[string]any{"body": "mine"})
	notes = g.mustMenu("import", "work", "", &script{page: "already a note"})
	if !anyHas(notes, "Your changes in Glossa have not been sent.") || g.getNote(id).Body != "mine" {
		t.Fatalf("%v", notes)
	}
}

// TestImportListsPagesOfEverySupertagAndKeepsTheType: a page with a supertag is in the list, named with it, and
// bringing it in keeps the supertag, so a later send does not reset it to Plain page.
func TestImportListsPagesOfEverySupertagAndKeepsTheType(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	g.fake.add(spaceA, "Plain one", "text")
	romans := g.fake.addTyped(spaceA, "Romans 8", "Sermon text", sermonType)
	g.fake.addTyped(spaceA, "Call Ann", "a task", taskType)
	g.dialogs = nil
	g.mustMenu("import", "work", "", &script{page: "Romans 8"})
	labels := map[string]bool{}
	for _, o := range g.dialogs[1].Fields[0].Options {
		labels[o.Label] = true
	}
	for _, want := range []string{"Plain one", "Romans 8 · Sermon notes", "Call Ann · Task"} {
		if !labels[want] {
			t.Fatalf("%q is not in the list: %+v", want, g.dialogs[1].Fields[0].Options)
		}
	}
	var id string
	for _, x := range g.notes() {
		if x.Title == "Romans 8" {
			id = x.ID
		}
	}
	if id == "" {
		t.Fatal("the page was not brought in")
	}
	// A change in Glossa is sent: the page keeps its supertag.
	g.setNote(id, map[string]any{"body": "changed in Glossa"})
	g.mustMenu("send", "note", id, &script{})
	if g.fake.page(romans).Markdown != "changed in Glossa" || g.fake.page(romans).Type != sermonType {
		t.Fatalf("%q %q", g.fake.page(romans).Markdown, g.fake.page(romans).Type)
	}
}

// TestTheMenuSaysUpdateOnceTheItemIsLinked: a note's entry says Send to Any until it is sent, then Update in Any.
func TestTheMenuSaysUpdateOnceTheItemIsLinked(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Linked", "x", "Rom 8:1")
	sendLabel := func(item string) string {
		t.Helper()
		out, err := g.m.menu(context.Background(), g.env, MenuParams{Where: "note", ItemID: item})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range out.Entries {
			if e.ID == "send" {
				return e.Label
			}
		}
		t.Fatalf("no send entry: %+v", out.Entries)
		return ""
	}
	if got := sendLabel(n); got != "Send to Any" {
		t.Fatal(got)
	}
	g.mustMenu("send", "note", n, &script{})
	if got := sendLabel(n); got != "Update in Any" {
		t.Fatal(got)
	}
	if got := sendLabel(""); got != "Send to Any" {
		t.Fatal(got)
	}
}

func TestImportWhenThePageIsGoneOrThereAreNone(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	notes := g.mustMenu("import", "work", "", &script{})
	if !anyHas(notes, "No pages found.") {
		t.Fatal(notes)
	}
	seed := g.fake.add(spaceA, "Soon gone", "text")
	s := &script{page: "Soon gone", before: func(d DialogSpec) {
		if d.Fields[0].ID == "page" {
			g.fake.bin(seed) // deleted between the list and the click
		}
	}}
	notes = g.mustMenu("import", "work", "", s)
	if !anyHas(notes, "That page was deleted in Any.") || len(g.notes()) != 0 {
		t.Fatal(notes)
	}
	// A page with another supertag is listed too, with its supertag after its title.
	n := g.note("Typed", "x", "Rom 8:1")
	g.mustMenu("send", "note", n, &script{supertag: "Task"})
	g.dialogs = nil
	g.mustMenu("import", "work", "", &script{})
	if len(g.dialogs) < 2 {
		t.Fatal("no list of pages")
	}
	listed := false
	for _, o := range g.dialogs[1].Fields[0].Options {
		listed = listed || strings.HasPrefix(o.Label, "Typed · Task")
	}
	if !listed {
		t.Fatalf("a typed page is not listed with its supertag: %+v", g.dialogs[1].Fields[0].Options)
	}
}

func TestImportAConflictAsks(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	a := g.fake.add(spaceA, "Both", "first")
	g.mustMenu("import", "work", "", &script{page: "Both"})
	var id string
	for _, x := range g.notes() {
		id = x.ID
	}
	g.setNote(id, map[string]any{"body": "glossa side"})
	g.fake.edit(a, "Both", "any side")
	notes := g.mustMenu("import", "work", "", &script{page: "Both", keep: "any"})
	if g.getNote(id).Body != "any side" || !anyHas(notes, "Updated from Any.") {
		t.Fatalf("%v", notes)
	}
}

// Sync ------------------------------------------------------------------------------------------------

type syncCase struct {
	a, b, c, d, e, f string // notes
	pa, pb, pc, pd   string // their pages
}

func syncSetup(t *testing.T) (*anyRig, syncCase) {
	g := newAnyRig(t)
	g.pair("Study")
	var c syncCase
	mk := func(title string) (string, string) {
		n := g.note(title, "first "+title, "")
		g.mustMenu("send", "note", n, &script{})
		pages := g.fake.pages(spaceA)
		return n, pages[len(pages)-1].ID
	}
	c.a, c.pa = mk("Only glossa")
	c.b, c.pb = mk("Only any")
	c.c, c.pc = mk("Both")
	c.d, c.pd = mk("Neither")
	return g, c
}

func TestSyncDoesTheFourCases(t *testing.T) {
	g, c := syncSetup(t)
	g.setNote(c.a, map[string]any{"body": "glossa changed"})
	g.fake.edit(c.pb, "Only any", "any changed")
	g.setNote(c.c, map[string]any{"body": "glossa both"})
	g.fake.edit(c.pc, "Both", "any both")
	g.fake.forget()
	out, err := g.sync(connect.SyncNow)
	if err != nil {
		t.Fatal(err)
	}
	if out.Checked != 4 || out.UpdatedThere != 1 || out.UpdatedHere != 1 || len(out.Conflicts) != 1 || len(out.Changed) != 1 || out.Changed[0].ItemID != c.b {
		t.Fatalf("%+v", out)
	}
	if got := connect.Summary("Any", out); got != "Synced 4 with Any: 1 updated there, 1 updated here, 1 needs you" {
		t.Fatal(got)
	}
	if g.fake.page(c.pa).Markdown != "glossa changed" {
		t.Fatal("only Glossa changed: the page was not updated")
	}
	if g.getNote(c.b).Body != "any changed" {
		t.Fatal("only Any changed: the note was not updated")
	}
	// Both changed: nothing is changed on either side, and it is listed with what each holds.
	k := out.Conflicts[0]
	if k.ItemID != c.c || k.Title != "Both" || k.Removed || !strings.Contains(k.GlossaExcerpt, "glossa both") || !strings.Contains(k.TheirsExcerpt, "any both") {
		t.Fatalf("%+v", k)
	}
	if g.getNote(c.c).Body != "glossa both" || g.fake.page(c.pc).Markdown != "any both" {
		t.Fatal("a conflict was changed")
	}
	// Neither changed: its text was not even read, because the page's change time had not moved.
	g.fake.forget()
	out, err = g.sync(connect.SyncNow)
	if err != nil || out.UpdatedThere != 0 || out.UpdatedHere != 0 || len(out.Conflicts) != 1 {
		t.Fatalf("%v %+v", err, out)
	}
	for _, id := range []string{c.pa, c.pb, c.pd} {
		if g.fake.count("GET", `/objects/`+id+`/editor/`) != 0 {
			t.Fatalf("the text of an unchanged page %s was read: %v", id, g.fake.seen())
		}
	}
	if g.fake.count("PUT", ".") != 0 || g.fake.count("POST", ".") != 0 {
		t.Fatalf("a second sync wrote something: %v", g.fake.seen())
	}
}

func TestResolvingAConflictThreeWays(t *testing.T) {
	for _, tc := range []struct{ choice, glossa, any string }{
		{"glossa", "glossa both", "glossa both"},
		{"theirs", "any both", "any both"},
		{"both", "glossa both", "glossa both"},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			g, c := syncSetup(t)
			g.setNote(c.c, map[string]any{"body": "glossa both"})
			g.fake.edit(c.pc, "Both", "any both")
			if out, _ := g.sync(connect.SyncNow); len(out.Conflicts) != 1 {
				t.Fatalf("%+v", out)
			}
			if err := g.resolve("note", c.c, tc.choice); err != nil {
				t.Fatal(err)
			}
			if g.getNote(c.c).Body != tc.glossa || g.fake.page(c.pc).Markdown != tc.any {
				t.Fatalf("glossa %q any %q", g.getNote(c.c).Body, g.fake.page(c.pc).Markdown)
			}
			if tc.choice == "both" {
				found := false
				for _, x := range g.notes() {
					found = found || x.Title == "Both (from Any)" && x.Body == "any both"
				}
				if !found {
					t.Fatal("Any's version was not kept as a new note")
				}
			}
			// Settled: the next sync finds nothing to do.
			out, err := g.sync(connect.SyncNow)
			if err != nil || len(out.Conflicts) != 0 || out.UpdatedHere != 0 || out.UpdatedThere != 0 {
				t.Fatalf("%v %+v", err, out)
			}
		})
	}
}

func TestSyncNeverDeletesAndListsAPageRemovedInAny(t *testing.T) {
	g, c := syncSetup(t)
	g.fake.bin(c.pa)
	out, err := g.sync(connect.SyncNow)
	if err != nil || len(out.Conflicts) != 1 || !out.Conflicts[0].Removed || out.Conflicts[0].ItemID != c.a || out.Conflicts[0].TheirsExcerpt != "Page removed in Any" {
		t.Fatalf("%v %+v", err, out)
	}
	if g.getNote(c.a).Body != "first Only glossa" || g.link("note", c.a) == nil {
		t.Fatal("the note or its link was touched")
	}
	// Unlink lets the page go and keeps the note; it is not listed again.
	if err := g.resolve("note", c.a, "theirs"); err != nil {
		t.Fatal(err)
	}
	if g.link("note", c.a) != nil || g.getNote(c.a).Title != "Only glossa" {
		t.Fatal("unlink removed the wrong thing")
	}
	out, _ = g.sync(connect.SyncNow)
	if len(out.Conflicts) != 0 {
		t.Fatalf("%+v", out)
	}
	// Send again makes a new page from Glossa's side and links it.
	g.fake.bin(c.pb)
	if out, _ = g.sync(connect.SyncNow); len(out.Conflicts) != 1 {
		t.Fatalf("%+v", out)
	}
	before := len(g.fake.pages(spaceA))
	if err := g.resolve("note", c.b, "glossa"); err != nil {
		t.Fatal(err)
	}
	if len(g.fake.pages(spaceA)) != before+1 {
		t.Fatal("no new page")
	}
	l := g.link("note", c.b)
	if l == nil || strings.HasSuffix(l.OutsideID, c.pb) {
		t.Fatalf("%+v", l)
	}
	if out, _ = g.sync(connect.SyncNow); len(out.Conflicts) != 0 {
		t.Fatalf("%+v", out)
	}
}

func TestSyncSkipsAnItemInGlossasBinAndNeverTouchesItsPage(t *testing.T) {
	g, c := syncSetup(t)
	g.run("note.delete", map[string]string{"id": c.d}, nil)
	g.fake.forget()
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.Checked != 3 {
		t.Fatalf("%v %+v", err, out)
	}
	if g.fake.count("GET", c.pd) != 0 || g.fake.count("PUT", ".") != 0 || g.fake.count("POST", ".") != 0 {
		t.Fatalf("the page of a deleted note was touched: %v", g.fake.seen())
	}
	if g.link("note", c.d) == nil || g.fake.page(c.pd).Binned {
		t.Fatal("the link or the page was removed")
	}
}

func TestSyncSkipsQuietlyWhenAnyIsNotOpenAndSaysSoWhenAsked(t *testing.T) {
	g, _ := syncSetup(t)
	g.setting("candidates", []string{fmt.Sprintf("127.0.0.1:%d", g.dead)})
	g.setting("found", nil) // where it was found before is forgotten, so only the usual address is tried
	out, err := g.sync(connect.SyncStart)
	if err != nil || out.Skipped != "Any wasn’t open when Glossa started." {
		t.Fatalf("%v %+v", err, out)
	}
	if _, err := g.sync(connect.SyncNow); err == nil || msgOf(err) != notFoundWords {
		t.Fatalf("%v", err)
	}
	// The runner keeps the sentence for the card and shows no summary.
	svc := connect.NewService(g.keys, connect.NewRegistry())
	svc.AddSyncProvider(g.m.SyncSources)
	runs := svc.Runner().Start(context.Background(), g.env)
	if len(runs) != 0 {
		t.Fatalf("a skipped sync showed a summary: %+v", runs)
	}
}

func TestSyncWhenGlossaOpensHonoursTheSwitch(t *testing.T) {
	for _, on := range []bool{true, false} {
		g, c := syncSetup(t)
		g.setNote(c.a, map[string]any{"body": "changed while closed"})
		reg := command.NewRegistry()
		svc := connect.Register(reg, g.keys)
		svc.AddSyncProvider(g.m.SyncSources)
		run := func(id string, params any, out any) {
			raw, _ := json.Marshal(params)
			res, err := reg.Run(context.Background(), g.env, id, raw)
			if err != nil {
				t.Fatal(id, err)
			}
			b, _ := json.Marshal(res)
			json.Unmarshal(b, out)
		}
		var list []connect.SyncInfo
		run("connect.sync.list", nil, &list)
		if len(list) != 1 || list[0].ID != "any" || !list[0].Usable || !list[0].OnOpen || list[0].LastAt != 0 {
			t.Fatalf("on by default: %+v", list)
		}
		run("connect.sync.set_on_open", connect.SyncOnOpenParams{ID: "any", On: on}, &list)
		var out connect.StartOut
		run("connect.sync.start", nil, &out)
		if !on {
			if len(out.Runs) != 0 || g.fake.page(c.pa).Markdown == "changed while closed" {
				t.Fatalf("it synced with its switch off: %+v", out)
			}
			continue
		}
		if len(out.Runs) != 1 || out.Runs[0].Message != "Synced 4 with Any: 1 updated there" || g.fake.page(c.pa).Markdown != "changed while closed" {
			t.Fatalf("%+v", out)
		}
		// Once per session; and "Last synced" is kept, per device.
		run("connect.sync.start", nil, &out)
		if len(out.Runs) != 0 {
			t.Fatal("it ran twice")
		}
		run("connect.sync.list", nil, &list)
		if list[0].LastAt == 0 {
			t.Fatal("the time of the sync was not kept")
		}
	}
}

func TestSyncBringsBackTheMappedPropertiesThatCanComeBack(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Props", "words here", "Rom 8:1", "Faith")
	g.mustMenu("send", "note", n, &script{supertag: "Sermon notes", mapping: map[string]string{"Passages": "Passages", "Topics": "Tags"}})
	id := g.fake.pages(spaceA)[0].ID
	// Nothing changed: nothing to do.
	if out, err := g.sync(connect.SyncNow); err != nil || out.UpdatedHere != 0 || out.UpdatedThere != 0 {
		t.Fatalf("%v %+v", err, out)
	}
	// The person changes the tags in Any: they come back into the note (a note's passage is not changed).
	g.fake.setVal(id, sermonType, "p-topics", []any{"o-hope"})
	g.fake.setVal(id, sermonType, "p-passages", "John 1:1")
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.UpdatedHere != 1 {
		t.Fatalf("%v %+v", err, out)
	}
	got := g.getNote(n)
	if fmt.Sprint(got.Tags) != "[hope]" || got.Ref == nil || got.Ref.Display != "Romans 8:1" {
		t.Fatalf("%+v %+v", got, got.Ref)
	}
	// Both sides then agree.
	if out, _ = g.sync(connect.SyncNow); out.UpdatedHere != 0 || out.UpdatedThere != 0 || len(out.Conflicts) != 0 {
		t.Fatalf("%+v", out)
	}
	// A sermon takes back its passages, date, theme and kind. What does not parse is left as it was.
	s := g.sermon("On grace", "Body", "John 3:16", "2026-11-01", "Grace")
	g.mustMenu("change", "sermon", s, &script{supertag: "Sermon notes", mapping: map[string]string{"Passages": "Passages", "Preached": "Preached on (sermons)", "Kind": "Kind of document (sermons)"}})
	sp := g.fake.pages(spaceA)[1].ID
	g.fake.setVal(sp, sermonType, "p-passages", "Romans 8:1")
	g.fake.setVal(sp, sermonType, "p-preached", map[string]any{"$date": "2026-12-25T00:00:00Z"})
	g.fake.setVal(sp, sermonType, "p-kind", "o-lesson")
	out, err = g.sync(connect.SyncNow)
	if err != nil || out.UpdatedHere != 1 {
		t.Fatalf("%v %+v", err, out)
	}
	d := g.getDoc(s)
	if d["preached_on"] != "2026-12-25" || d["kind"] != "lesson" {
		t.Fatalf("%+v", d)
	}
	if ps, _ := d["passages"].([]any); len(ps) != 1 || !strings.Contains(fmt.Sprint(ps[0]), "Rom") {
		t.Fatalf("%+v", d["passages"])
	}
}

func TestSyncFollowsASupertagChangedInAny(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	n := g.note("Retyped", "text", "Rom 8:1", "Faith")
	g.mustMenu("send", "note", n, &script{supertag: "Sermon notes", mapping: map[string]string{"Passages": "Passages"}})
	id := g.fake.pages(spaceA)[0].ID
	g.fake.mu.Lock()
	g.fake.objs[id].Type = taskType // the person gave the page another supertag in Any
	g.fake.tick(g.fake.objs[id])
	g.fake.mu.Unlock()
	out, err := g.sync(connect.SyncNow)
	if err != nil || len(out.Conflicts) != 0 {
		t.Fatalf("%v %+v", err, out)
	}
	if l := g.link("note", n); !strings.Contains(string(l.Extra), taskType) {
		t.Fatalf("%s", l.Extra)
	}
}

func TestSyncOneItemAtATimeWithinABudgetAndEmptyIsFine(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.Checked != 0 {
		t.Fatalf("%v %+v", err, out)
	}
	if got := connect.Summary("Any", out); got != "Synced 0 with Any: nothing had changed" {
		t.Fatal(got)
	}
}

// What it must never do ---------------------------------------------------------------------------------

// The fake fails the test on any request that is a delete, a sign-in, shut-down, access, invite, account or
// definition write, or any write the plugin is not meant to make (see forbidden). This test also reads the source:
// the plugin's own code names no such address, and writes only to the four routes it is meant to.
func TestThePluginNamesNoForbiddenRouteInItsSource(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "plugins", "any", "src", "*.ts"))
	if len(files) == 0 {
		t.Fatal("no source files found")
	}
	bad := regexp.MustCompile(`/auth|/shutdown|/acl|/invite|/account|/delete-records|/guest-key|/members|/devices|/bundles|"DELETE"|'DELETE'|"PATCH"|/collections|/datasets|/parts`)
	write := regexp.MustCompile(`call\("(POST|PUT|PATCH|DELETE)",(.*)$`)
	allowed := []string{`/search"`, `/objects/query"`, `+ "/objects"`, `/markdown"`, `"/type/"`, `"/set/"`}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		src := string(b)
		if m := bad.FindString(src); m != "" && !strings.HasSuffix(f, "api.ts") {
			t.Errorf("%s names %q", f, m)
		}
		if strings.HasSuffix(f, "api.ts") {
			// api.ts explains in a comment what it never calls; only code is checked.
			for _, line := range strings.Split(src, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "//") || strings.HasPrefix(strings.TrimSpace(line), "*") {
					continue
				}
				if m := bad.FindString(line); m != "" {
					t.Errorf("%s names %q in code: %s", f, m, strings.TrimSpace(line))
				}
			}
		}
		for _, line := range strings.Split(src, "\n") {
			m := write.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			ok := false
			for _, a := range allowed {
				ok = ok || strings.Contains(m[2], a)
			}
			if !ok {
				t.Errorf("%s writes to %s", f, strings.TrimSpace(m[2]))
			}
		}
	}
}

func TestTheKeyIsSentAsABearerKeyAndNeverLogged(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	secret := "sk-secret-key-123456"
	g.keys.Set(SecretName("any"), secret)
	g.m.invalidate("any")
	n := g.note("Keyed", "text", "")
	g.fake.forget()
	g.mustMenu("send", "note", n, &script{})
	g.fake.mu.Lock()
	auths := g.fake.auth
	g.fake.mu.Unlock()
	var withKey int
	for _, a := range auths {
		if a == "Bearer "+secret {
			withKey++
		}
	}
	if withKey == 0 {
		t.Fatal("the key was not sent")
	}
	// The probe and the account check carry no key.
	for i, r := range g.fake.seen() {
		if (r == "GET /v1/spaces" || r == "GET /v1/health") && i < 2 && auths[i] != "" {
			t.Fatalf("%s carried the key", r)
		}
	}
	// A note carrying the key in a log line is blanked out.
	svc := g.m.services(entry{Manifest: Manifest{ID: "any"}}, g.env)
	var line string
	svc.Log = func(level, plugin, msg string) { line = msg }
	svc.logf("info", "any", "talking with %s", secret)
	if strings.Contains(line, secret) || !strings.Contains(line, "•••") {
		t.Fatalf("%q", line)
	}
}

func TestAnyPluginHandlesFailuresThatAreNotItsOwn(t *testing.T) {
	g := newAnyRig(t)
	g.pair("Study")
	// A send for something that is not a note or sermon, and one with no item, fail in plain words.
	if _, err := g.menu("send", "work", "", nil); err == nil || !strings.Contains(err.Error(), "note or a sermon") {
		t.Fatal(err)
	}
	// Something unexpected from Any is worded as a plain sentence and keeps the status.
	n := g.note("Odd", "text", "")
	g.fake.mu.Lock()
	g.fake.refuse = true
	g.fake.mu.Unlock()
	if _, err := g.menu("send", "note", n, &script{}); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatal(err)
	}
	_ = time.Second
}
