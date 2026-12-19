package marisa

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// fuzzKeys splits data into keys at '\n', so a corpus entry is readable.
func fuzzKeys(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	return bytes.Split(data, []byte{'\n'})
}

// FuzzBuild builds a trie of arbitrary keys with arbitrary options and checks
// every query against the key set, before and after a round trip.
func FuzzBuild(f *testing.F) {
	f.Add([]byte("app\napple\napply\napplesauce"), uint8(1), int8(0), false)
	f.Add([]byte("a\n\nab\x00\nAB\n\xff\xfe"), uint8(3), int8(1), true)
	f.Add([]byte("Traefik\ntraefik\nTRAEFIK\ngithub.com/a/b\norg.x:y"), uint8(2), int8(-1), false)
	f.Fuzz(func(t *testing.T, data []byte, levels uint8, div int8, plain bool) {
		keys := fuzzKeys(data)
		opts := &Options{Levels: int(levels%4) + 1, CacheDivisor: int(div), PlainTail: plain}
		tr, err := Build(keys, opts)
		if err != nil {
			t.Fatal(err)
		}
		want := slices.Clone(keys)
		slices.SortFunc(want, bytes.Compare)
		want = slices.CompactFunc(want, bytes.Equal)

		b, err := tr.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		lt, err := Load(b)
		if err != nil {
			t.Fatalf("Load of a fresh encoding: %v", err)
		}
		for _, x := range []*Trie{tr, lt} {
			checkKeySet(t, x, want)
		}
	})
}

// checkKeySet checks Len, Lookup, Key, All, WithPrefix, PrefixesOf and
// EqualFold of tr against the sorted, unique keys want.
func checkKeySet(t *testing.T, tr *Trie, want [][]byte) {
	t.Helper()
	if tr.Len() != len(want) {
		t.Fatalf("Len %d, want %d", tr.Len(), len(want))
	}
	seen := make([]bool, len(want))
	for _, k := range want {
		id, ok := tr.Lookup(k)
		if !ok || id < 0 || id >= len(want) {
			t.Fatalf("Lookup(%q) = %d, %v", k, id, ok)
		}
		if seen[id] {
			t.Fatalf("ID %d given twice", id)
		}
		seen[id] = true
		if got := tr.Key(id); !bytes.Equal(got, k) {
			t.Fatalf("Key(%d) = %q, want %q", id, got, k)
		}
		miss := append(slices.Clone(k), 0xff, 0x00)
		if _, ok := tr.Lookup(miss); ok && !slices.ContainsFunc(want, func(w []byte) bool { return bytes.Equal(w, miss) }) {
			t.Fatalf("Lookup(%q) found a key that is not in the set", miss)
		}
		var prefixes [][]byte
		for _, p := range tr.PrefixesOf(k) {
			prefixes = append(prefixes, slices.Clone(p))
		}
		var wantPrefixes [][]byte
		for _, w := range want {
			if bytes.HasPrefix(k, w) {
				wantPrefixes = append(wantPrefixes, w)
			}
		}
		slices.SortFunc(prefixes, func(a, b []byte) int { return len(a) - len(b) })
		slices.SortFunc(wantPrefixes, func(a, b []byte) int { return len(a) - len(b) })
		if !slices.EqualFunc(prefixes, wantPrefixes, bytes.Equal) {
			t.Fatalf("PrefixesOf(%q) = %q, want %q", k, prefixes, wantPrefixes)
		}
		var folds [][]byte
		for _, v := range tr.EqualFold(k) {
			folds = append(folds, slices.Clone(v))
		}
		var wantFolds [][]byte
		for _, w := range want {
			if foldEqual(w, k) {
				wantFolds = append(wantFolds, w)
			}
		}
		slices.SortFunc(folds, bytes.Compare)
		if !slices.EqualFunc(folds, wantFolds, bytes.Equal) {
			t.Fatalf("EqualFold(%q) = %q, want %q", k, folds, wantFolds)
		}
	}
	var all [][]byte
	for _, k := range tr.All() {
		all = append(all, slices.Clone(k))
	}
	if !slices.EqualFunc(all, want, bytes.Equal) {
		t.Fatalf("All() = %q, want %q", all, want)
	}
	if len(want) > 0 {
		p := want[len(want)/2]
		if len(p) > 1 {
			p = p[:len(p)/2]
		}
		var got, wantPre [][]byte
		for _, k := range tr.WithPrefix(p) {
			got = append(got, slices.Clone(k))
		}
		for _, w := range want {
			if bytes.HasPrefix(w, p) {
				wantPre = append(wantPre, w)
			}
		}
		if !slices.EqualFunc(got, wantPre, bytes.Equal) {
			t.Fatalf("WithPrefix(%q) = %q, want %q", p, got, wantPre)
		}
	}
}

// foldEqual is a reference ASCII case fold, written apart from the
// package's own so the test does not grade the code with itself.
func foldEqual(a, b []byte) bool {
	return len(a) == len(b) && bytes.Equal(lowerASCII(a), lowerASCII(b))
}

func lowerASCII(b []byte) []byte {
	out := slices.Clone(b)
	for i, c := range out {
		if 'A' <= c && c <= 'Z' {
			out[i] = c + 'a' - 'A'
		}
	}
	return out
}

// FuzzLoad feeds arbitrary bytes to Load. Load either refuses them with
// ErrFormat or returns a trie whose queries neither panic nor run away.
func FuzzLoad(f *testing.F) {
	for _, opts := range []*Options{nil, {Levels: 1}, {Levels: 3, CacheDivisor: 1}, {PlainTail: true}} {
		tr, err := BuildStrings([]string{"app", "apple", "apply", "applesauce", "banana", "ban", "b\x00n"}, opts)
		if err != nil {
			f.Fatal(err)
		}
		b, err := tr.MarshalBinary()
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	empty, _ := (&Trie{}).MarshalBinary()
	f.Add(empty)
	f.Add([]byte("not a trie"))
	f.Fuzz(func(t *testing.T, data []byte) {
		tr, err := Load(data)
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("Load error %v is not ErrFormat", err)
			}
			return
		}
		n := 0
		for id, k := range tr.All() {
			if n++; n > tr.Len() {
				t.Fatalf("All yields more than Len() = %d keys", tr.Len())
			}
			if got, ok := tr.Lookup(k); !ok || got != id {
				t.Fatalf("Lookup(%q) = %d, %v; All gave ID %d", k, got, ok, id)
			}
			for range tr.PrefixesOf(k) {
			}
			for range tr.EqualFold(k) {
			}
		}
	})
}
