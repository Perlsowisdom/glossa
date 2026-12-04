package plugin

import (
	"context"
	"encoding/base64"
	"runtime"
	"sync"
	"testing"
	"time"
)

func peakHeapAbove(fn func()) uint64 {
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var mu sync.Mutex
	peak := base.HeapAlloc
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		var ms runtime.MemStats
		for {
			runtime.ReadMemStats(&ms)
			mu.Lock()
			if ms.HeapAlloc > peak {
				peak = ms.HeapAlloc
			}
			mu.Unlock()
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	fn()
	close(stop)
	<-done
	mu.Lock()
	defer mu.Unlock()
	return peak - base.HeapAlloc
}

// Why a file's bytes are held by Glossa and a plugin gets a handle (see apis_syncfolder.go): the same 50 MB sent to a plugin as a
// base64 string and back costs several times the file's size in memory and takes far longer; as a handle it costs the one copy Glossa
// already holds. The test keeps the handle way bounded; it only reports the other, which is what the host does not offer.
func TestFiftyMegabytesAsAHandleOrAsAString(t *testing.T) {
	if testing.Short() {
		t.Skip("moves 50 MB twice")
	}
	ctx := context.Background()
	dir := t.TempDir()
	tr := NewSyncTransport(foldersyncRuntimeWith(t, dir, DefaultLimits)) // the app's own limits: 50 MB can take a while on a slow machine
	data := make([]byte, 50<<20)
	for i := range data {
		data[i] = byte(i * 13)
	}

	start := time.Now()
	handle := peakHeapAbove(func() {
		if err := tr.Create(ctx, "blobs/big", data); err != nil {
			t.Fatal(err)
		}
		back, err := tr.Read(ctx, "blobs/big")
		if err != nil || len(back) != len(data) {
			t.Fatalf("%v", err)
		}
	})
	handleTime := time.Since(start)

	// The way the host does not offer: the bytes as one string through JavaScript and back.
	lim := fastLimits()
	lim.Step, lim.Call = 20*time.Second, time.Minute
	m := good()
	rt, err := NewRuntime(m, `glossa.register({ echo: ({ s }) => ({ n: s.length, s }) });`, &Services{Version: "0.7.0"}, lim)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	start = time.Now()
	text := peakHeapAbove(func() {
		raw, err := rt.Call(ctx, "echo", map[string]string{"s": base64.StdEncoding.EncodeToString(data)})
		if err != nil || len(raw) < len(data) {
			t.Fatalf("%v", err)
		}
	})
	textTime := time.Since(start)

	t.Logf("50 MB, create and read back: as a handle %d MB of heap above the start in %v; as one base64 string through JavaScript %d MB in %v",
		handle>>20, handleTime.Round(time.Millisecond), text>>20, textTime.Round(time.Millisecond))
	if handle > 3*uint64(len(data)) {
		t.Fatalf("the handle way held %d MB for a 50 MB file", handle>>20)
	}
}
