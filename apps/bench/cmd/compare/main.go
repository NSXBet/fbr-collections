// Command compare builds one key set with this module's trie, the earlier
// line-by-line port of the C++ library, and a vellum FST, checks that they
// answer the same, and prints size and speed.
//
//	compare FILE...   one key per line
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"time"

	port "github.com/NSXBet/go-marisa-trie"
	"github.com/NSXBet/go-marisa-trie/packages/marisa"
	"github.com/blevesearch/vellum"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func read(path string) [][]byte {
	f, err := os.Open(path)
	must(err)
	defer f.Close()
	var keys [][]byte
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		keys = append(keys, slices.Clone(sc.Bytes()))
	}
	must(sc.Err())
	return keys
}

func per(d time.Duration, n int) string {
	return fmt.Sprintf("%6.0f ns", float64(d.Nanoseconds())/float64(n))
}

func main() {
	for _, path := range os.Args[1:] {
		keys := read(path)
		uniq := slices.Clone(keys)
		slices.SortFunc(uniq, bytes.Compare)
		uniq = slices.CompactFunc(uniq, bytes.Equal)
		raw := 0
		for _, k := range uniq {
			raw += len(k) + 1
		}
		r := rand.New(rand.NewPCG(7, 7))
		queries := slices.Clone(uniq)
		r.Shuffle(len(queries), func(i, j int) { queries[i], queries[j] = queries[j], queries[i] })
		misses := make([][]byte, len(queries))
		for i, q := range queries {
			misses[i] = append(slices.Clone(q), '~', byte(i))
		}
		fmt.Printf("== %s: %d keys, %d bytes of text\n", path, len(uniq), raw)

		// this module
		t0 := time.Now()
		lv, _ := strconv.Atoi(os.Getenv("LEVELS"))
		cd, _ := strconv.Atoi(os.Getenv("CACHEDIV"))
		nt, err := marisa.Build(keys, &marisa.Options{Levels: lv, CacheDivisor: cd})
		must(err)
		buildNew := time.Since(t0)

		// the port (C++ semantics, default flags)
		var ks port.Keyset
		for _, k := range keys {
			ks.PushBack(k, 1)
		}
		var pt port.Trie
		t0 = time.Now()
		must(pt.Build(&ks, 0))
		buildPort := time.Since(t0)
		var pbuf bytes.Buffer
		must(pt.Write(&pbuf))

		// vellum: key -> ID
		var vbuf bytes.Buffer
		t0 = time.Now()
		vb, err := vellum.New(&vbuf, nil)
		must(err)
		for i, k := range uniq {
			must(vb.Insert(k, uint64(i)))
		}
		must(vb.Close())
		fst, err := vellum.Load(vbuf.Bytes())
		must(err)
		buildVellum := time.Since(t0)

		// same answers
		var a port.Agent
		for _, q := range append(slices.Clone(queries), misses...) {
			id, ok := nt.Lookup(q)
			a.SetQueryBytes(q)
			pok := pt.Lookup(&a)
			_, vok, _ := fst.Get(q)
			if ok != pok || ok != vok {
				panic(fmt.Sprintf("%q: new %v port %v vellum %v", q, ok, pok, vok))
			}
			if ok && !bytes.Equal(nt.Key(id), q) {
				panic(fmt.Sprintf("Key(%d) != %q", id, q))
			}
		}

		bench := func(f func(q []byte)) time.Duration {
			t0 := time.Now()
			for _, q := range queries {
				f(q)
			}
			return time.Since(t0)
		}
		var sink int
		lkNew := bench(func(q []byte) { id, _ := nt.Lookup(q); sink += id })
		lkPort := bench(func(q []byte) { a.SetQueryBytes(q); pt.Lookup(&a); sink += a.Key().ID() })
		lkVel := bench(func(q []byte) { v, _, _ := fst.Get(q); sink += int(v) })
		ids := make([]int, len(queries))
		for i, q := range queries {
			ids[i], _ = nt.Lookup(q)
		}
		var kb []byte
		t0 = time.Now()
		for _, id := range ids {
			kb = nt.AppendKey(kb[:0], id)
		}
		rvNew := time.Since(t0)
		t0 = time.Now()
		for i := range ids {
			a.SetQueryID(i)
			must(pt.ReverseLookup(&a))
		}
		rvPort := time.Since(t0)
		_ = sink

		fmt.Printf("%-10s %10s %8s %10s %10s %10s\n", "", "bytes", "% text", "build", "lookup", "key(id)")
		row := func(name string, size int, b, l, rv time.Duration) {
			rvs := "-"
			if rv > 0 {
				rvs = per(rv, len(ids))
			}
			fmt.Printf("%-10s %10d %7.1f%% %10s %10s %10s\n", name, size, 100*float64(size)/float64(raw), b.Round(time.Millisecond), per(l, len(queries)), rvs)
		}
		row("new", nt.SizeBytes(), buildNew, lkNew, rvNew)
		row("port", pbuf.Len(), buildPort, lkPort, rvPort)
		row("vellum", vbuf.Len(), buildVellum, lkVel, 0)
	}
}
