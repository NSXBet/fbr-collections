package eliasfano

import (
	"bytes"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"testing"
)

// naive answers every query by scanning the slice.
func check(t *testing.T, vals []uint64) {
	t.Helper()
	s, err := New(vals)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.MarshalBinary()
	loaded, err := Load(b)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, s := range []*Seq{s, loaded} {
		if s.Len() != len(vals) {
			t.Fatalf("Len = %d, want %d", s.Len(), len(vals))
		}
		var got []uint64
		for i, v := range s.All() {
			if i != len(got) {
				t.Fatalf("All index %d, want %d", i, len(got))
			}
			got = append(got, v)
		}
		if !slices.Equal(got, vals) && !(len(got) == 0 && len(vals) == 0) {
			t.Fatalf("All = %v, want %v", got, vals)
		}
		for i, v := range vals {
			if g := s.Get(i); g != v {
				t.Fatalf("Get(%d) = %d, want %d", i, g, v)
			}
			if i+1 < len(vals) {
				if a, b := s.Pair(i); a != v || b != vals[i+1] {
					t.Fatalf("Pair(%d) = %d, %d; want %d, %d", i, a, b, v, vals[i+1])
				}
			}
		}
		probes := []uint64{0, 1, math.MaxUint64, math.MaxUint64 - 1}
		for _, v := range vals {
			probes = append(probes, v, v+1, v-1)
		}
		for range 50 {
			probes = append(probes, rand.Uint64())
			if len(vals) > 0 && vals[len(vals)-1] < math.MaxUint64 {
				probes = append(probes, rand.Uint64N(vals[len(vals)-1]+1))
			}
		}
		for _, x := range probes {
			want := sort.Search(len(vals), func(i int) bool { return vals[i] >= x })
			i, v, ok := s.NextGEQ(x)
			if i != want || ok != (want < len(vals)) || (ok && v != vals[want]) {
				t.Fatalf("NextGEQ(%d) = %d,%d,%v; want index %d", x, i, v, ok, want)
			}
			if r := s.Rank(x); r != want {
				t.Fatalf("Rank(%d) = %d, want %d", x, r, want)
			}
			if c := s.Contains(x); c != slices.Contains(vals, x) {
				t.Fatalf("Contains(%d) = %v", x, c)
			}
			le := sort.Search(len(vals), func(i int) bool { return vals[i] > x }) - 1
			i, v, ok = s.PrevLEQ(x)
			if i != le || ok != (le >= 0) || (ok && v != vals[le]) {
				t.Fatalf("PrevLEQ(%d) = %d,%d,%v; want index %d", x, i, v, ok, le)
			}
		}
	}
}

func sortedRandom(r *rand.Rand, n int, max uint64) []uint64 {
	v := make([]uint64, n)
	for i := range v {
		v[i] = r.Uint64N(max)
	}
	slices.Sort(v)
	return v
}

func TestSequences(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	cases := map[string][]uint64{
		"empty":        nil,
		"zero":         {0},
		"one":          {7},
		"max":          {math.MaxUint64},
		"zero and max": {0, math.MaxUint64},
		"duplicates":   {3, 3, 3, 3, 9, 9},
		"all zero":     make([]uint64, 1000),
		"dense": func() []uint64 {
			v := make([]uint64, 5000)
			for i := range v {
				v[i] = uint64(i)
			}
			return v
		}(),
		"sparse":     sortedRandom(r, 3000, 1<<62),
		"tiny range": sortedRandom(r, 5000, 10),
		"mid":        sortedRandom(r, 10000, 1<<20),
		"near max":   append(sortedRandom(r, 600, 1<<40), math.MaxUint64-1, math.MaxUint64),
	}
	for name, vals := range cases {
		t.Run(name, func(t *testing.T) { check(t, vals) })
	}
}

func TestNewRejectsDecreasing(t *testing.T) {
	if _, err := New([]uint64{1, 3, 2}); err == nil {
		t.Fatal("New accepted a decreasing sequence")
	}
}

func TestGetPanicsOutOfRange(t *testing.T) {
	s, _ := New([]uint64{1, 2})
	for _, i := range []int{-1, 2} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Get(%d) did not panic", i)
				}
			}()
			s.Get(i)
		}()
	}
}

// The word-at-a-time samples match a bit-at-a-time scan.
func TestSamples(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14))
	for _, n := range []int{1, 255, 256, 257, 5000, 70000} {
		s, _ := New(sortedRandom(r, n, uint64(n)*3))
		var w1, w0 []int
		ones, zeros := 0, 0
		for p := 0; p < s.nbits; p++ {
			if s.highs[p/64]>>(p%64)&1 == 1 {
				if ones%sampleRate == 0 {
					w1 = append(w1, p)
				}
				ones++
			} else {
				if zeros%sampleRate == 0 {
					w0 = append(w0, p)
				}
				zeros++
			}
		}
		if !slices.Equal(s.sel1, w1) || !slices.Equal(s.sel0, w0) {
			t.Fatalf("n=%d: samples differ from a bit scan", n)
		}
	}
}

func TestPairPanicsOutOfRange(t *testing.T) {
	s, _ := New([]uint64{1, 2})
	for _, i := range []int{-1, 1} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Pair(%d) did not panic", i)
				}
			}()
			s.Pair(i)
		}()
	}
}

func TestWriteToMatchesMarshal(t *testing.T) {
	s, _ := New([]uint64{1, 5, 9, 1 << 40})
	var buf bytes.Buffer
	if _, err := s.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	b, _ := s.MarshalBinary()
	if !bytes.Equal(buf.Bytes(), b) {
		t.Fatal("WriteTo and MarshalBinary differ")
	}
}

func TestLoadRejectsDamage(t *testing.T) {
	s, _ := New(sortedRandom(rand.New(rand.NewPCG(3, 4)), 500, 1<<30))
	good, _ := s.MarshalBinary()
	for i := range len(good) {
		b := bytes.Clone(good)
		b[i] ^= 0xff
		if ls, err := Load(b); err == nil {
			ls.All()(func(int, uint64) bool { return true }) // must not panic
		} else if !errors.Is(err, ErrFormat) {
			t.Fatalf("byte %d: error %v is not ErrFormat", i, err)
		}
	}
	for _, n := range []int{0, 7, headerSize, len(good) - 1} {
		if _, err := Load(good[:n]); err == nil {
			t.Fatalf("Load accepted %d of %d bytes", n, len(good))
		}
	}
}

// Size: about 2 + log2(max/n) bits per value.
func TestSize(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	n := 100_000
	s, _ := New(sortedRandom(r, n, 1<<32))
	b, _ := s.MarshalBinary()
	bitsPer := float64(8*(len(b)-headerSize)) / float64(n)
	if limit := 2 + math.Log2(float64(1<<32)/float64(n)) + 1; bitsPer > limit {
		t.Fatalf("%.2f bits per value, want at most %.2f", bitsPer, limit)
	}
	t.Logf("%d values below 2^32: %.2f bits per value", n, bitsPer)
}
