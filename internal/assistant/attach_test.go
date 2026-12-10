package assistant

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// systemOf is the system message of a request the fake server got.
func systemOf(body map[string]any) string {
	msgs, _ := body["messages"].([]any)
	m, _ := msgs[0].(map[string]any)
	s, _ := m["content"].(string)
	return s
}

func askWith(g *rig, conv string, ids ...string) ChatResult {
	var res ChatResult
	g.must("assistant.chat", map[string]any{"conversation_id": conv, "message": "What does this say?", "attachments": ids}, &res)
	return res
}

func TestAttachedNoteIsSentUntilDetached(t *testing.T) {
	g := newRig(t, func(map[string]any) step { return step{text: []string{"ok"}} })
	g.setUp("openai")
	var n struct{ ID string }
	g.must("note.create", map[string]any{"title": "Grace", "body": "Saved by grace through faith."}, &n)

	// A chat with nothing attached sends nothing but the instructions and the question.
	res := askWith(g, "")
	if sys := systemOf(g.fake.requests()[0]); sys != SystemPrompt {
		t.Fatalf("an unattached chat sent more than the instructions: %q", sys)
	}

	var a Attachment
	g.must("assistant.attach", map[string]any{"kind": "note", "id": n.ID}, &a)
	if a.Name != "Grace" || a.Refused || a.Shortened || !strings.Contains(a.Summary, "Sent in full") {
		t.Fatalf("%+v", a)
	}
	askWith(g, res.Conversation, a.ID)
	askWith(g, res.Conversation, a.ID)
	reqs := g.fake.requests()
	for _, i := range []int{1, 2} {
		if sys := systemOf(reqs[i]); !contains(sys, "Attached note: Grace", "Saved by grace through faith.") {
			t.Fatalf("request %d did not carry the note: %q", i, sys)
		}
	}
	g.must("assistant.detach", map[string]any{"id": a.ID}, nil)
	if err := g.run("assistant.chat", map[string]any{"conversation_id": res.Conversation, "message": "again", "attachments": []string{a.ID}}, nil); err == nil {
		t.Fatal("a detached attachment was still sent")
	}
	askWith(g, res.Conversation)
	if sys := systemOf(g.fake.requests()[3]); sys != SystemPrompt {
		t.Fatalf("a removed attachment was still sent: %q", sys)
	}
}

func TestAttachedPassageAndBookGoThroughTheGate(t *testing.T) {
	g := newRig(t, func(map[string]any) step { return step{text: []string{"ok"}} })
	g.setUp("openai")

	// A limited Bible is shortened to its quoting limit, and the chip says so.
	var p Attachment
	g.must("assistant.attach", map[string]any{"kind": "passage", "ref": "Romans 8", "bible": "NETfree"}, &p)
	if !p.Shortened || p.Chars > 2300 || p.Name != "Romans 8 (NETfree)" || !strings.Contains(p.Summary, "Sent shortened") || !strings.Contains(p.Notice, "quoting limit") {
		t.Fatalf("%+v", p)
	}
	// An open Bible goes in full.
	var free Attachment
	g.must("assistant.attach", map[string]any{"kind": "passage", "ref": "Romans 8", "bible": "KJV"}, &free)
	if free.Shortened || free.Chars < 5000 {
		t.Fatalf("%+v", free)
	}

	// A personal copy goes to no online model: the chip says so and nothing is sent.
	var own Attachment
	g.must("assistant.attach", map[string]any{"kind": "book", "id": "own"}, &own)
	if !own.Refused || own.Chars != 0 || !strings.Contains(own.Summary, "personal copy") {
		t.Fatalf("%+v", own)
	}
	var open Attachment
	g.must("assistant.attach", map[string]any{"kind": "book", "id": "open", "section": 2}, &open)
	if open.Refused || !strings.Contains(open.Name, "section 2") {
		t.Fatalf("%+v", open)
	}

	askWith(g, "", p.ID, own.ID, open.ID)
	sys := systemOf(g.fake.requests()[0])
	if !contains(sys, "Attached passage: Romans 8 (NETfree)", "Attached book: Open Book, section 2", "Chapter one text.") || strings.Contains(sys, "Bought Commentary") {
		t.Fatalf("what was sent: %q", sys)
	}
	if n := strings.Count(sys, "Spirit life"); n > 400 {
		t.Fatalf("the limited Bible was not shortened in the request: %d repeats", n)
	}

	// The same book goes to a model on this computer, and a request for it is read again for the new provider.
	g.must("assistant.config.set", map[string]any{"provider": "custom", "base_url": g.fake.URL + "/v1", "model": "model-a", "confirm": true}, nil)
	askWith(g, "", own.ID)
	if sys := systemOf(g.fake.requests()[1]); !strings.Contains(sys, "Chapter one text.") {
		t.Fatalf("a personal copy did not go to a model on this computer: %q", sys)
	}
}

func TestAttachedFileLimits(t *testing.T) {
	g := newRig(t, func(map[string]any) step { return step{text: []string{"ok"}} })
	g.setUp("openai")
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var f Attachment
	g.must("assistant.attach", map[string]any{"kind": "file", "path": write("sermon-notes.md", "# Outline\n\nGrace first, then works.")}, &f)
	if f.Name != "sermon-notes.md" || f.Shortened || f.Refused {
		t.Fatalf("%+v", f)
	}
	askWith(g, "", f.ID)
	if sys := systemOf(g.fake.requests()[0]); !contains(sys, "Attached file: sermon-notes.md", "Grace first, then works.") {
		t.Fatalf("the file was not sent as it is: %q", sys)
	}

	for name, params := range map[string]map[string]any{
		"too many characters":   {"kind": "file", "path": write("long.txt", strings.Repeat("word ", MaxAttachChars/4))},
		"a kind it cannot read": {"kind": "file", "path": write("picture.png", "x")},
		"nothing chosen":        {"kind": "file", "path": ""},
		"a missing file":        {"kind": "file", "path": filepath.Join(dir, "gone.txt")},
	} {
		if err := g.run("assistant.attach", params, nil); err == nil {
			t.Errorf("%s: attached", name)
		}
	}
	// Over the byte limit is refused before the file is read.
	big := filepath.Join(dir, "big.txt")
	fh, _ := os.Create(big)
	_ = fh.Truncate(MaxFileBytes + 1)
	fh.Close()
	if err := g.run("assistant.attach", map[string]any{"kind": "file", "path": big}, nil); err == nil || !strings.Contains(err.Error(), "5 MB") {
		t.Fatalf("a file over the size limit: %v", err)
	}
}

func TestAttachedNoteOverTheLimitIsShortened(t *testing.T) {
	g := newRig(t, func(map[string]any) step { return step{text: []string{"ok"}} })
	g.setUp("openai")
	var n struct{ ID string }
	g.must("note.create", map[string]any{"title": "Long", "body": strings.Repeat("grace ", MaxAttachChars/3)}, &n)
	var a Attachment
	g.must("assistant.attach", map[string]any{"kind": "note", "id": n.ID}, &a)
	if !a.Shortened || a.Chars > MaxAttachChars+2 || !strings.Contains(a.Summary, "Sent shortened") {
		t.Fatalf("%+v", a.Summary)
	}
}
