package sync

import (
	"runtime"
	"runtime/debug"
	gosync "sync"
	"testing"
	"time"
)

// peakHeap samples the heap while fn runs and returns the most it held, in bytes, above what it held before. The collector runs
// often while it measures, so garbage waiting to be collected (which depends on timing and differs between systems) is not
// counted as memory the sync holds.
func peakHeap(fn func()) uint64 {
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var mu gosync.Mutex
	peak := base.HeapAlloc
	stop := make(chan struct{})
	done := make(chan struct{})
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

// A 50 MB book goes to the folder and to a second device, on whichever transport the suite is running, and memory stays at about one
// chunk of the book (4 MB) plus the engine's own working copies, not at the size of the book.
func TestA50MBBookTravelsAndMemoryStaysBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("moves 50 MB")
	}
	a, b, _ := twoDevices(t)
	id, sha := a.addBook("The Big Book", 50<<20)
	var up, down uint64
	up = peakHeap(func() {
		if res := a.sync(); res.Blobs.Uploaded != 1 || len(res.Blobs.Failed) != 0 {
			t.Fatalf("upload: %+v", res.Blobs)
		}
	})
	down = peakHeap(func() {
		if res := b.sync(); res.Blobs.Downloaded != 1 || len(res.Blobs.Failed) != 0 {
			t.Fatalf("download: %+v", res.Blobs)
		}
	})
	if !b.opens(id, sha) {
		t.Fatal("the 50 MB book on the second device is not the book that was sent")
	}
	t.Logf("%s transport: peak heap above the start: upload %d MB, download %d MB", transportName, up>>20, down>>20)
	const limit = 40 << 20
	if up > limit || down > limit {
		t.Fatalf("memory is not bounded by the chunk: upload %d MB, download %d MB (limit %d MB)", up>>20, down>>20, limit>>20)
	}
}
