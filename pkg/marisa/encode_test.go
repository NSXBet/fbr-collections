package marisa

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, c := range []struct {
		n      int
		alpha  string
		levels int
	}{{0, "a", 3}, {1, "ab", 3}, {500, "ab\x00", 2}, {3000, "abcdefghij", 3}, {3000, "abcdefghij", 1}} {
		keys := randomKeys(r, c.n, c.alpha, 25)
		if c.n == 1 {
			keys = [][]byte{[]byte("a"), []byte("b"), {}} // no multi-byte edge
		}
		tr, err := Build(keys, &Options{Levels: c.levels})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := tr.MarshalBinary()
		lt, err := Load(b)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		for _, k := range keys {
			id1, ok1 := tr.Lookup(k)
			id2, ok2 := lt.Lookup(k)
			if id1 != id2 || ok1 != ok2 || !ok1 {
				t.Fatalf("%q: built %d %v, loaded %d %v", k, id1, ok1, id2, ok2)
			}
			if !bytes.Equal(lt.Key(id2), k) {
				t.Fatalf("Key(%d) after load", id2)
			}
		}
		// misaligned input is copied, not rejected
		mis := append([]byte{0}, b...)[1:]
		if _, err := Load(mis); err != nil {
			t.Fatalf("misaligned: %v", err)
		}
		var u Trie
		if err := u.UnmarshalBinary(b); err != nil || u.Len() != tr.Len() {
			t.Fatalf("UnmarshalBinary: %v", err)
		}
	}
}

// Every truncation and many bit flips either fail to load with ErrFormat or
// load a trie whose queries finish without panicking.
func TestDamaged(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	keys := randomKeys(r, 400, "abc\x00", 12)
	tr, _ := Build(keys, &Options{Levels: 3, CacheDivisor: 1})
	good, _ := tr.MarshalBinary()
	try := func(name string, b []byte) {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("%s: panic %v", name, p)
			}
		}()
		lt, err := Load(b)
		if err != nil {
			if !errors.Is(err, ErrFormat) {
				t.Fatalf("%s: %v", name, err)
			}
			return
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for _, k := range keys {
				if id, ok := lt.Lookup(k); ok {
					lt.Key(id)
				}
				for range lt.PrefixesOf(k) {
				}
			}
			n := 0
			for range lt.All() {
				if n++; n > 10*len(keys) {
					break
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: queries hang", name)
		}
	}
	for n := 0; n < len(good); n += 1 + n/16 {
		try(fmt.Sprintf("truncated to %d", n), bytes.Clone(good[:n]))
	}
	for i := range 3000 {
		b := bytes.Clone(good)
		p := r.IntN(len(b) * 8)
		b[p/8] ^= 1 << (p % 8)
		try(fmt.Sprintf("flip %d (#%d)", p, i), b)
	}
}
