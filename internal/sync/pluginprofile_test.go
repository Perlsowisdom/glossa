package sync

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// TestProfileOneRealisticSync is the measure behind T87: two devices over one folder, a few hundred changes each way, timed
// over the folder transport and over the built-in folder-sync plugin. It only runs when GLOSSA_SYNC_PROFILE is set, so
// the normal run is no longer; with -cpuprofile it shows where the plugin pass spends its time:
//
//	GLOSSA_SYNC_PROFILE=1 GLOSSA_SYNC_TRANSPORT=plugin go test ./internal/sync -run TestProfileOneRealisticSync -count=1 -cpuprofile plugin.cpu
func TestProfileOneRealisticSync(t *testing.T) {
	if os.Getenv("GLOSSA_SYNC_PROFILE") == "" {
		t.Skip("set GLOSSA_SYNC_PROFILE=1 to measure")
	}
	for _, c := range []struct {
		name string
		mk   func(testing.TB, string) Transport
	}{{"folder", folderTransport}, {"plugin", pluginTransport}} {
		t.Run(c.name, func(t *testing.T) {
			folder := folderOf(t)
			a, b := newDev(t, "Laptop"), newDev(t, "Desktop")
			a.at(1000).connectOn(c.mk(t, folder))
			b.at(2000).connectOn(c.mk(t, folder))
			var took time.Duration
			timed := func(d *dev) {
				start := time.Now()
				d.sync()
				took += time.Since(start)
			}
			for round := 0; round < 3; round++ {
				for i := 0; i < 100; i++ {
					a.at(int64(10000*round+100+i)).mkNote(fmt.Sprintf("a%d-%d", round, i), "from the laptop")
					b.at(int64(10000*round+200+i)).mkNote(fmt.Sprintf("b%d-%d", round, i), "from the desktop")
				}
				timed(a.at(int64(10000*round + 5000)))
				timed(b.at(int64(10000*round + 6000)))
				timed(a.at(int64(10000*round + 7000)))
			}
			sameLibraries(t, a, b)
			t.Logf("%s: 600 changes, 9 syncs: %v in Sync", c.name, took.Round(time.Millisecond))
		})
	}
}
