package marisa

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
)

// The docs site (apps/docs) draws its figures from testdata/explain.json, a
// dump of a real trie's internals. This test keeps that file in step with
// the code: run `go test -run TestExplain -update` after changing the layout.
var update = flag.Bool("update", false, "rewrite testdata/explain.json")

// explainKeys are real npm package names: a shared scope, a key that is a
// prefix of another, and names with no prefix in common.
var explainKeys = []string{
	"@babel/helpers", "@babel/runtime", "@babel/traverse",
	"lodash", "lodash.merge", "minimist",
}

type explainNode struct {
	ID       int    `json:"id"`
	Parent   int    `json:"parent"`   // -1 for the root
	Edge     string `json:"edge"`     // the edge into the node, as it reads forwards
	Linked   bool   `json:"linked"`   // the edge is longer than one byte
	Label    int    `json:"label"`    // labels[id]: the byte, or the link's low 8 bits
	Link     int    `json:"link"`     // -1, or the node or tail offset the edge lives at
	Terminal bool   `json:"terminal"` // level 0: a key ends here
	KeyID    int    `json:"keyId"`    // level 0: rank of the terminal bit, or -1
}

type explainLevel struct {
	LOUDS    string        `json:"louds"` // "10" root prefix, then per node a 1 per child and a 0
	Link     string        `json:"link"`
	Terminal string        `json:"terminal,omitempty"`
	Nodes    []explainNode `json:"nodes"`
}

type explainStep struct {
	From     int    `json:"from"`
	Byte     string `json:"byte"`     // the query byte that picks the child
	Select0  int    `json:"select0"`  // position of the from-th 0 in LOUDS
	First    int    `json:"first"`    // the first child's node ID
	Count    int    `json:"count"`    // number of children
	To       int    `json:"to"`       // the child whose edge starts with Byte, or -1
	Consumed string `json:"consumed"` // the query bytes that agree with that edge
}

// Why a traced lookup stopped.
const (
	stopFound       = "found"        // the query ended on a node where a key ends
	stopNotTerminal = "not-terminal" // the query ended on a node where no key ends
	stopNoChild     = "no-child"     // no child edge starts with the next byte
	stopMismatch    = "mismatch"     // a byte inside the edge differs
	stopShort       = "short"        // the query ended inside the edge
)

type explainLookup struct {
	Key   string        `json:"key"`
	Steps []explainStep `json:"steps"`
	Stop  string        `json:"stop"`
	KeyID int           `json:"keyId"` // -1 unless Stop is found
}

type explainDump struct {
	Keys    []string        `json:"keys"` // by key ID
	Levels  []explainLevel  `json:"levels"`
	Tail    []string        `json:"tail"` // the strings stored in the tail
	Lookups []explainLookup `json:"lookups"`
}

func bitString(v *bitvec) string {
	var b strings.Builder
	for i := 0; i < v.n; i++ {
		if v.get(i) {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func explain(t *Trie, lookups []string) explainDump {
	d := explainDump{}
	for id := range t.Len() {
		d.Keys = append(d.Keys, string(t.Key(id)))
	}
	tailOffsets := map[uint32]bool{}
	for L := range t.levels {
		lv := &t.levels[L]
		el := explainLevel{LOUDS: bitString(&lv.louds), Link: bitString(&lv.link)}
		if L == 0 {
			el.Terminal = bitString(&lv.terminal)
		}
		for v := 0; v < len(lv.labels); v++ {
			n := explainNode{ID: v, Parent: -1, Label: int(lv.labels[v]), Link: -1, KeyID: -1}
			if v > 0 {
				n.Parent = int(lv.parentSlow(uint32(v)))
				n.Linked = lv.link.get(v)
				var edge []byte
				if n.Linked {
					n.Link = int(lv.linkOf(uint32(v)))
					edge = t.appendLink(L, uint32(v), nil)
					if L+1 == len(t.levels) {
						tailOffsets[uint32(n.Link)] = true
					}
				} else {
					edge = []byte{lv.labels[v]}
				}
				if L > 0 { // lower levels store edges reversed
					reverse(edge)
				}
				n.Edge = string(edge)
			}
			if L == 0 && lv.terminal.get(v) {
				n.Terminal = true
				n.KeyID = lv.terminal.rank1(v)
			}
			el.Nodes = append(el.Nodes, n)
		}
		d.Levels = append(d.Levels, el)
	}
	for off := range tailOffsets {
		d.Tail = append(d.Tail, string(t.tail.appendTo(off, nil)))
	}
	slices.Sort(d.Tail) // so the file does not depend on map order
	for _, k := range lookups {
		d.Lookups = append(d.Lookups, traceLookup(t, []byte(k)))
	}
	return d
}

// traceLookup is a logical trace of Lookup on level 0: the same select0
// and the same child, but it scans every sibling and skips the cache, which
// a trie this small does not get anyway. It compares edges byte by byte,
// so Consumed is what agrees, whatever the tail's matcher returns.
func traceLookup(t *Trie, key []byte) explainLookup {
	out := explainLookup{Key: string(key), KeyID: -1}
	if t.numKeys == 0 {
		out.Stop = stopNoChild
		return out
	}
	lv := &t.levels[0]
	var v uint32
	for pos := 0; pos < len(key); {
		p := lv.louds.select0(int(v)) + 1
		first := p - int(v) - 1
		n := lv.louds.nextZero(p) - p
		st := explainStep{From: int(v), Byte: string(key[pos : pos+1]), Select0: p - 1, First: first, Count: n, To: -1}
		for c := first; c < first+n; c++ {
			if t.firstByte(0, uint32(c)) == key[pos] {
				st.To = c
			}
		}
		if st.To < 0 {
			out.Steps, out.Stop = append(out.Steps, st), stopNoChild
			return out
		}
		edge := t.appendEdge(uint32(st.To), nil)
		rest := key[pos:]
		k := 0
		for k < len(edge) && k < len(rest) && edge[k] == rest[k] {
			k++
		}
		st.Consumed = string(rest[:k])
		out.Steps = append(out.Steps, st)
		switch {
		case k == len(edge):
			v, pos = uint32(st.To), pos+k
		case k == len(rest):
			out.Stop = stopShort
			return out
		default:
			out.Stop = stopMismatch
			return out
		}
	}
	if lv.terminal.get(int(v)) {
		out.Stop, out.KeyID = stopFound, lv.terminal.rank1(int(v))
	} else {
		out.Stop = stopNotTerminal
	}
	return out
}

// checkTrace fails unless the trace of key agrees with Lookup.
func checkTrace(t *testing.T, tr *Trie, l explainLookup) {
	t.Helper()
	id, ok := tr.LookupString(l.Key)
	if ok != (l.Stop == stopFound) || (ok && id != l.KeyID) {
		t.Fatalf("trace of %q stops %s with id %d; Lookup: %v %d", l.Key, l.Stop, l.KeyID, ok, id)
	}
	var joined strings.Builder
	for _, s := range l.Steps {
		joined.WriteString(s.Consumed)
	}
	if ok && joined.String() != l.Key {
		t.Fatalf("trace of %q consumed %q", l.Key, joined.String())
	}
}

func TestExplain(t *testing.T) {
	tr, err := BuildStrings(explainKeys, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := explain(tr, []string{"lodash.merge", "@babel/runtime", "lodash.mer"})
	// Check the traces before anything is written, so -update cannot bless a wrong one.
	for _, l := range d.Lookups {
		checkTrace(t, tr, l)
	}
	got, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	const path = "testdata/explain.json"
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -run TestExplain -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the trie the code builds: run go test -run TestExplain -update", path)
	}
}

func TestTraceStops(t *testing.T) {
	tr, _ := BuildStrings(explainKeys, nil)
	for key, stop := range map[string]string{
		"lodash.merge":  stopFound,
		"lodash":        stopFound,
		"@babel/":       stopNotTerminal,
		"lodash!":       stopNoChild,
		"zzz":           stopNoChild,
		"lodash.merXe":  stopMismatch,
		"lodash.mer":    stopShort,
		"lodash.merge!": stopNoChild,
	} {
		l := traceLookup(tr, []byte(key))
		if l.Stop != stop {
			t.Errorf("%q stops %s, want %s", key, l.Stop, stop)
		}
		checkTrace(t, tr, l)
	}
	// Across a real word list, every trace agrees with Lookup.
	b, err := os.ReadFile("/usr/share/dict/words")
	if err != nil {
		t.Skip("no /usr/share/dict/words")
	}
	words := strings.Fields(string(b))
	big, _ := BuildStrings(words[:len(words)/2], nil)
	for _, w := range words[len(words)/4 : min(len(words), len(words)/4+20000)] {
		checkTrace(t, big, traceLookup(big, []byte(w)))
	}
	if l := traceLookup(&Trie{}, []byte("a")); l.Stop != stopNoChild {
		t.Errorf("empty trie: stop %s", l.Stop)
	}
}
