package plugin

import (
	"context"
	"fmt"
	"io/fs"
	"testing"
)

var round int

// BenchmarkSyncFolderAPI is one round of what a sync does over the folder-sync plugin: a list, then 50 reads and 50 writes
// through glossa.syncFolder. It measures the cost of each call opening and checking the chosen folder (T83).
func BenchmarkSyncFolderAPI(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	mb, err := fs.ReadFile(BuiltIn(), "foldersync/plugin.json")
	if err != nil {
		b.Fatal(err)
	}
	m, err := ParseManifest(mb)
	if err != nil {
		b.Fatal(err)
	}
	code, err := fs.ReadFile(BuiltIn(), "foldersync/main.js")
	if err != nil {
		b.Fatal(err)
	}
	rt, err := NewRuntime(m, string(code), &Services{Version: "0.7.0", Folder: fixedFolder(dir)}, fastLimits())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(rt.Close)
	tr := NewSyncTransport(rt)
	payload := make([]byte, 2048)
	for i := 0; i < 50; i++ {
		if err := tr.Create(ctx, fmt.Sprintf("dev/seed%02d.chg", i), payload); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		round++ // the benchmark runs this function again with a bigger b.N: file names must not repeat, or create says "exists"
		if _, err := tr.List(ctx, "dev"); err != nil {
			b.Fatal(err)
		}
		for i := 0; i < 50; i++ {
			if _, err := tr.Read(ctx, fmt.Sprintf("dev/seed%02d.chg", i)); err != nil {
				b.Fatal(err)
			}
		}
		for i := 0; i < 50; i++ {
			if err := tr.Create(ctx, fmt.Sprintf("dev/n%d-%02d.chg", n, i), payload); err != nil {
				b.Fatal(err)
			}
		}
	}
}
