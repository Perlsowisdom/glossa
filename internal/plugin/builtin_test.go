package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The plugins that ship with Glossa are checked like any other, and the shipped JavaScript is the build of its
// TypeScript source: the two cannot drift.

func TestEveryShippedPluginPassesItsOwnCheck(t *testing.T) {
	b := &Manager{builtin: BuiltIn()}
	list := b.builtins()
	if len(list) == 0 {
		t.Fatal("nothing ships with Glossa")
	}
	for _, m := range list {
		dir := t.TempDir()
		if err := copyFS(BuiltIn(), m.ID, dir); err != nil {
			t.Fatal(err)
		}
		rep := CheckWith(dir, CheckOptions{BuiltIn: true})
		if !rep.OK() {
			t.Errorf("%s: %v", m.ID, rep.Problems)
		}
		if m.Licence == "" || !strings.Contains(m.Licence, "MIT") {
			t.Errorf("%s: licence %q", m.ID, m.Licence)
		}
	}
}

func TestTheAnyPluginAsksForWhatItNeedsAndNoMore(t *testing.T) {
	var m Manifest
	for _, x := range (&Manager{builtin: BuiltIn()}).builtins() {
		if x.ID == "any" {
			m = x
		}
	}
	want := []string{"items.read", "items.write", "links", "settings", "secret", "sync", "net:loopback:31310", "net:loopback:31009", "net:loopback:ask"}
	if strings.Join(m.Permissions, ",") != strings.Join(want, ",") || m.Links != "device" || m.Kind != KindConnection {
		t.Fatalf("%+v", m)
	}
	// The install screen says each in plain words, with nothing on the network but this computer.
	words := strings.Join(DescribePerms(m.Permissions), " | ")
	for _, s := range []string{"Read and change your notes and sermons. It can't delete anything.", "Remember which of your items match", "password store",
		"program on this computer (port 31310)", "program on this computer (port 31009)", "at an address you type"} {
		if !strings.Contains(words, s) {
			t.Errorf("%q is not in %s", s, words)
		}
	}
	if strings.Contains(words, "Talk to ") && !strings.Contains(words, "Talk to a program") && !strings.Contains(words, "Talk to one program") {
		t.Errorf("it talks to something outside this computer: %s", words)
	}
	for _, p := range m.Permissions {
		if strings.HasPrefix(p, "net:") && !strings.HasPrefix(p, "net:loopback:") {
			t.Errorf("a host is declared: %s", p)
		}
	}
	// It is in Settings → Plugins, not under Connections, and is offered for adding back when removed.
	if m.Sends == "" || !strings.Contains(m.Sends, "nothing leaves this computer") {
		t.Fatal(m.Sends)
	}
}

// The shipped main.js is what plugins/build.mjs builds from plugins/any/src. It needs node and esbuild (run npm ci in
// plugins/ once); without node the check cannot run and says so.
func TestTheShippedBundleIsTheBuildOfItsSource(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed, so the bundle cannot be rebuilt here")
	}
	plugins, _ := filepath.Abs(filepath.Join("..", "..", "plugins"))
	if _, err := os.Stat(filepath.Join(plugins, "node_modules", "esbuild")); err != nil {
		t.Fatal("run npm ci in plugins/ first: the bundle cannot be checked without esbuild")
	}
	cmd := exec.Command(node, "build.mjs", "--check")
	cmd.Dir = plugins
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the shipped plugin differs from its source (run npm run build in plugins/ and commit the result):\n%s", out)
	}
}
