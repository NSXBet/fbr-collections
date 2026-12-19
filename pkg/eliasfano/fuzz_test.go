package eliasfano

import (
	"encoding/binary"
	"slices"
	"testing"
)

// FuzzNew builds a sequence from arbitrary values and checks every query
// against a scan of the sorted slice.
func FuzzNew(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9})
	f.Add(make([]byte, 64))
	f.Fuzz(func(t *testing.T, data []byte) {
		vals := make([]uint64, 0, len(data)/8)
		for len(data) >= 8 {
			// Mix full-width and small values so both regimes appear.
			v := binary.LittleEndian.Uint64(data)
			if data[0]&1 == 0 {
				v >>= data[1] % 64
			}
			vals = append(vals, v)
			data = data[8:]
		}
		slices.Sort(vals)
		check(t, vals)
	})
}

// FuzzLoad feeds arbitrary bytes to Load: it returns an error or a sequence
// whose every query runs without panicking and stays non-decreasing.
func FuzzLoad(f *testing.F) {
	for _, vals := range [][]uint64{nil, {0}, {1, 2, 3}, {5, 5, 1 << 40, 1<<63 + 9}} {
		s, _ := New(vals)
		b, _ := s.MarshalBinary()
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Load(data)
		if err != nil {
			return
		}
		var prev uint64
		for i, v := range s.All() {
			if v < prev {
				t.Fatalf("value %d (%d) below the previous %d", i, v, prev)
			}
			if g := s.Get(i); g != v {
				t.Fatalf("Get(%d) = %d, All gave %d", i, g, v)
			}
			if j, w, ok := s.NextGEQ(v); !ok || w != v || j > i {
				t.Fatalf("NextGEQ(%d) = %d,%d,%v at index %d", v, j, w, ok, i)
			}
			prev = v
		}
		s.PrevLEQ(^uint64(0))
		s.NextGEQ(^uint64(0))
	})
}
