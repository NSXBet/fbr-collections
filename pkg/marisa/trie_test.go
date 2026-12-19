package marisa

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func randomKeys(r *rand.Rand, n int, alpha string, maxLen int) [][]byte {
	keys := make([][]byte, n)
	for i := range keys {
		k := make([]byte, r.IntN(maxLen+1))
		for j := range k {
			k[j] = alpha[r.IntN(len(alpha))]
		}
		keys[i] = k
	}
	return keys
}

// check compares every query of the trie with a sorted, unique copy of keys.
func check(t *testing.T, keys [][]byte, opts *Options) {
	t.Helper()
	tr, err := Build(keys, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(keys)
	slices.SortFunc(want, bytes.Compare)
	want = slices.CompactFunc(want, bytes.Equal)
	if tr.Len() != len(want) {
		t.Fatalf("Len = %d, want %d", tr.Len(), len(want))
	}
	seen := make([]bool, len(want))
	for _, k := range want {
		id, ok := tr.Lookup(k)
		if !ok {
			t.Fatalf("Lookup(%q) missing", k)
		}
		if seen[id] {
			t.Fatalf("ID %d reused", id)
		}
		seen[id] = true
		if got := tr.Key(id); !bytes.Equal(got, k) {
			t.Fatalf("Key(%d) = %q, want %q", id, got, k)
		}
		// absent neighbours
		for _, q := range [][]byte{append(slices.Clone(k), 0xff), append(slices.Clone(k), 'a')} {
			_, ok := slices.BinarySearchFunc(want, q, bytes.Compare)
			if _, got := tr.Lookup(q); got != ok {
				t.Fatalf("Lookup(%q) = %v, want %v", q, got, ok)
			}
		}
		if len(k) > 0 {
			q := k[:len(k)-1]
			_, ok := slices.BinarySearchFunc(want, q, bytes.Compare)
			if _, got := tr.Lookup(q); got != ok {
				t.Fatalf("Lookup(%q) = %v, want %v", q, got, ok)
			}
		}
	}
	// All yields every key in byte order.
	i := 0
	for id, k := range tr.All() {
		if !bytes.Equal(k, want[i]) {
			t.Fatalf("All[%d] = %q, want %q", i, k, want[i])
		}
		if got, _ := tr.Lookup(k); got != id {
			t.Fatalf("All id %d for %q, Lookup says %d", id, k, got)
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("All yielded %d keys, want %d", i, len(want))
	}
	// PrefixesOf and WithPrefix against brute force on a few queries.
	r := rand.New(rand.NewPCG(9, 9))
	for range 50 {
		var q []byte
		if len(want) > 0 {
			q = want[r.IntN(len(want))]
			q = q[:r.IntN(len(q)+1)]
		}
		var gotP, wantP []string
		for _, k := range tr.PrefixesOf(append(slices.Clone(q), 'z')) {
			gotP = append(gotP, string(k))
		}
		for _, k := range want {
			if bytes.HasPrefix(append(slices.Clone(q), 'z'), k) {
				wantP = append(wantP, string(k))
			}
		}
		if fmt.Sprint(gotP) != fmt.Sprint(wantP) {
			t.Fatalf("PrefixesOf(%q) = %q, want %q", q, gotP, wantP)
		}
		var gotW, wantW []string
		for _, k := range tr.WithPrefix(q) {
			gotW = append(gotW, string(k))
		}
		for _, k := range want {
			if bytes.HasPrefix(k, q) {
				wantW = append(wantW, string(k))
			}
		}
		if fmt.Sprint(gotW) != fmt.Sprint(wantW) {
			t.Fatalf("WithPrefix(%q) = %d keys, want %d", q, len(gotW), len(wantW))
		}
	}
}

func TestRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, levels := range []int{1, 2, 3, 5} {
		for _, c := range []struct {
			n      int
			alpha  string
			maxLen int
		}{{0, "ab", 3}, {1, "ab", 0}, {5, "ab", 3}, {200, "ab", 12}, {2000, "abcdefgh", 20}, {3000, "\x00\x01\xff", 30}, {5000, "abcdefghijklmnopqrstuvwxyz0123456789", 40}} {
			t.Run(fmt.Sprintf("L%d/n%d/a%d", levels, c.n, len(c.alpha)), func(t *testing.T) {
				check(t, randomKeys(r, c.n, c.alpha, c.maxLen), &Options{Levels: levels})
			})
		}
	}
}

func TestSharedSuffixes(t *testing.T) {
	var keys [][]byte
	for i := range 3000 {
		keys = append(keys, fmt.Appendf(nil, "%d/common/suffix/path/%d.go", i%37, i))
		keys = append(keys, fmt.Appendf(nil, "prefix-%05d-tail", i))
	}
	for _, l := range []int{1, 2, 3, 8} {
		check(t, keys, &Options{Levels: l})
	}
}

func TestEqualFold(t *testing.T) {
	keys := [][]byte{[]byte("React"), []byte("react"), []byte("REACT"), []byte("reactx"), []byte("Reac"), []byte("re-act"), []byte("RéACT"), []byte("x")}
	tr, _ := Build(keys, nil)
	var got []string
	for _, k := range tr.EqualFold([]byte("rEaCt")) {
		got = append(got, string(k))
	}
	if fmt.Sprint(got) != "[REACT React react]" {
		t.Fatalf("EqualFold = %q", got)
	}
	r := rand.New(rand.NewPCG(11, 12))
	rk := randomKeys(r, 3000, "aAbB-", 8)
	tr, _ = Build(rk, nil)
	for _, q := range rk[:300] {
		var g, w []string
		for _, k := range tr.EqualFold(q) {
			g = append(g, string(k))
		}
		for _, k := range tr.All() {
			if len(k) == len(q) && asciiEqualFold(k, q) {
				w = append(w, string(k))
			}
		}
		if fmt.Sprint(g) != fmt.Sprint(w) {
			t.Fatalf("EqualFold(%q) = %q, want %q", q, g, w)
		}
	}
}
