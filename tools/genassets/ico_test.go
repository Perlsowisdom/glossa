package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBuildICO(t *testing.T) {
	sizes := []int{16, 256}
	pngs := map[int][]byte{16: []byte("small"), 256: []byte("the large one")}
	out := buildICO(sizes, pngs)
	le := binary.LittleEndian
	if le.Uint16(out[2:]) != 1 || int(le.Uint16(out[4:])) != len(sizes) {
		t.Fatalf("bad header: % x", out[:6])
	}
	for i, size := range sizes {
		e := out[6+16*i:]
		n, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		if e[0] != byte(size) || e[1] != byte(size) || !bytes.Equal(out[off:off+n], pngs[size]) {
			t.Fatalf("entry %d does not hold the %d px picture: % x", i, size, e[:16])
		}
	}
}
