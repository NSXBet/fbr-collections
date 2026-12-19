// Package marisa is a static, space-efficient string dictionary: a MARISA
// trie (Yata, "Prefix/Patricia Trie Dictionary Compression by Nesting
// Prefix/Patricia Tries", 2011).
//
// The keys form a Patricia trie stored in LOUDS order with rank/select bit
// vectors. An edge longer than one byte keeps its first byte as the node's
// label; the rest is stored, reversed, as a key of a second trie of the same
// kind, which nests the same way, so common substrings of edges are shared.
// The last level keeps the remaining strings in a tail with shared suffixes.
//
// A Trie maps each key to an ID in [0, Len()) and back. It is immutable and
// safe for concurrent use.
package marisa

import (
	"errors"
	"iter"
)

// Trie is a built or loaded dictionary. The zero value is an empty trie.
type Trie struct {
	levels       []level
	tail         tail
	numKeys      int
	cacheDiv     int  // build only
	compressTail bool // build only
}

// level is one Patricia trie in LOUDS order. Node 0 is the root.
//
// A node whose edge is one byte keeps that byte in labels. A longer edge is
// stored whole in the next level (or the tail), and labels keeps the low 8
// bits of the link to it, the rest of the link going to extras: the paper's
// layout, which spends no byte on a label the link can reproduce.
type level struct {
	louds    bitvec // 1 per child, 0 closing each node's list; "10" prefix for the root
	labels   []byte // edge byte, or low 8 bits of the link (root: 0)
	link     bitvec // node's edge is longer than one byte
	extras   intvec // per linked node: link >> 8
	terminal bitvec // level 0 only: a key ends here; its ID is the rank

	// cache holds the heaviest transitions so the hot path skips select and
	// the sibling scan: on level 0 (parent, first byte) -> child, below it
	// child -> parent. Its length is a power of two.
	cache     []cacheEntry
	cacheBits uint
	up        bool // cache maps child -> parent
}

// cacheEntry is (parent, child, first byte) on level 0, and (child, parent,
// x) below, where x is the child's label, or cacheLinked|link.
type cacheEntry struct {
	from, to, x uint32
}

const cacheLinked = 1 << 31

const noNode = ^uint32(0)

func (lv *level) slot(from uint32, c byte) uint32 {
	return uint32((uint64(from)<<8 | uint64(c)) * 0x9E3779B97F4A7C15 >> (64 - lv.cacheBits))
}

// Errors returned by Build and Load.
var (
	ErrTooLarge = errors.New("marisa: dictionary too large")
	ErrFormat   = errors.New("marisa: invalid dictionary data")
)

// Len returns the number of keys.
func (t *Trie) Len() int { return t.numKeys }

func (lv *level) parent(v uint32) uint32 {
	if e := lv.upEntry(v); e != nil {
		return e.to
	}
	return lv.parentSlow(v)
}

func (lv *level) parentSlow(v uint32) uint32 {
	return uint32(lv.louds.select1(int(v)) - int(v) - 1)
}

func (lv *level) linkOf(v uint32) uint32 {
	return lv.extras.get(lv.link.rank1(int(v)))<<8 | uint32(lv.labels[v])
}

// firstByte returns the first byte of the edge of node v at level L, as the
// level reads it (forwards on level 0, reversed below): it follows links
// down to a one-byte edge or the tail, with no select.
func (t *Trie) firstByte(L int, v uint32) byte {
	for {
		lv := &t.levels[L]
		if !lv.link.get(int(v)) {
			return lv.labels[v]
		}
		v = lv.linkOf(v)
		L++
		if L == len(t.levels) {
			return t.tail.first(v)
		}
	}
}

// child returns the child of v at level 0 whose edge starts with c.
// Siblings are in increasing order of their first byte.
func (t *Trie) child(v uint32, c byte) (uint32, bool) {
	lv := &t.levels[0]
	if len(lv.cache) > 0 {
		if e := &lv.cache[lv.slot(v, c)]; e.from == v && e.x == uint32(c) {
			return e.to, true
		}
	}
	p := lv.louds.select0(int(v)) + 1
	id := uint32(p - int(v) - 1)
	n := uint32(lv.louds.nextZero(p) - p)
	if n > 8 {
		lo, hi := id, id+n
		for lo < hi {
			m := (lo + hi) >> 1
			if t.firstByte(0, m) < c {
				lo = m + 1
			} else {
				hi = m
			}
		}
		if lo < id+n && t.firstByte(0, lo) == c {
			return lo, true
		}
		return 0, false
	}
	for end := id + n; id < end; id++ {
		if l := t.firstByte(0, id); l >= c {
			return id, l == c
		}
	}
	return 0, false
}

// matchLink compares the whole edge of linked node v at level L with
// q[pos:] and returns the position after it.
func (t *Trie) matchLink(L int, v uint32, q []byte, pos int) (int, bool) {
	id := t.levels[L].linkOf(v)
	if L+1 < len(t.levels) {
		return t.matchUp(L+1, id, q, pos)
	}
	return t.tail.match(id, q, pos)
}

// matchUp walks from v to the root of level L >= 1, comparing each edge in
// reverse; the bytes it meets spell the stored string forwards.
func (t *Trie) matchUp(L int, v uint32, q []byte, pos int) (int, bool) {
	lv := &t.levels[L]
	for v != 0 {
		var x uint32
		var next uint32
		if e := lv.upEntry(v); e != nil {
			x, next = e.x, e.to
		} else {
			x, next = uint32(lv.labels[v]), lv.parentSlow(v)
			if lv.link.get(int(v)) {
				x = cacheLinked | lv.linkOf(v)
			}
		}
		if x&cacheLinked != 0 {
			var ok bool
			if pos, ok = t.matchID(L, x&^cacheLinked, q, pos); !ok {
				return pos, false
			}
		} else {
			if pos >= len(q) || q[pos] != byte(x) {
				return pos, false
			}
			pos++
		}
		v = next
	}
	return pos, true
}

// upEntry returns the cache entry of node v on a level below 0, or nil.
func (lv *level) upEntry(v uint32) *cacheEntry {
	if lv.up {
		if e := &lv.cache[lv.slot(v, 0)]; e.from == v {
			return e
		}
	}
	return nil
}

// matchID matches the string that link id of level L leads to.
func (t *Trie) matchID(L int, id uint32, q []byte, pos int) (int, bool) {
	if L+1 < len(t.levels) {
		return t.matchUp(L+1, id, q, pos)
	}
	return t.tail.match(id, q, pos)
}

// appendLink appends the edge of linked node v at level L.
func (t *Trie) appendLink(L int, v uint32, buf []byte) []byte {
	id := t.levels[L].linkOf(v)
	if L+1 < len(t.levels) {
		return t.appendUp(L+1, id, buf)
	}
	return t.tail.appendTo(id, buf)
}

func (t *Trie) appendUp(L int, v uint32, buf []byte) []byte {
	lv := &t.levels[L]
	for v != 0 {
		if lv.link.get(int(v)) {
			buf = t.appendLink(L, v, buf)
		} else {
			buf = append(buf, lv.labels[v])
		}
		v = lv.parent(v)
	}
	return buf
}

// appendEdge appends the edge that leads to node v of level 0.
func (t *Trie) appendEdge(v uint32, buf []byte) []byte {
	if t.levels[0].link.get(int(v)) {
		return t.appendLink(0, v, buf)
	}
	return append(buf, t.levels[0].labels[v])
}

// Lookup returns the ID of key.
func (t *Trie) Lookup(key []byte) (id int, ok bool) {
	if t.numKeys == 0 {
		return 0, false
	}
	lv := &t.levels[0]
	var v uint32
	for pos := 0; pos < len(key); {
		if v, ok = t.child(v, key[pos]); !ok {
			return 0, false
		}
		if lv.link.get(int(v)) {
			if pos, ok = t.matchLink(0, v, key, pos); !ok {
				return 0, false
			}
		} else {
			pos++
		}
	}
	if !lv.terminal.get(int(v)) {
		return 0, false
	}
	return lv.terminal.rank1(int(v)), true
}

// LookupString is Lookup for a string key.
func (t *Trie) LookupString(key string) (int, bool) {
	return t.Lookup(stringBytes(key))
}

// AppendKey appends the key with the given ID to buf. It panics if id is
// not in [0, Len()).
func (t *Trie) AppendKey(buf []byte, id int) []byte {
	if id < 0 || id >= t.numKeys {
		panic("marisa: key ID out of range")
	}
	lv := &t.levels[0]
	start := len(buf)
	v := uint32(lv.terminal.select1(id))
	for v != 0 { // edges come leaf first: append each reversed, then flip all
		if lv.link.get(int(v)) {
			s := len(buf)
			buf = t.appendLink(0, v, buf)
			reverse(buf[s:])
		} else {
			buf = append(buf, lv.labels[v])
		}
		v = lv.parent(v)
	}
	reverse(buf[start:])
	return buf
}

// Key returns the key with the given ID.
func (t *Trie) Key(id int) []byte { return t.AppendKey(nil, id) }

// PrefixesOf yields the ID and the bytes of every key that is a prefix of
// q, shortest first. The yielded slice is part of q.
func (t *Trie) PrefixesOf(q []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		if t.numKeys == 0 {
			return
		}
		lv := &t.levels[0]
		var v uint32
		var ok bool
		pos := 0
		for {
			if lv.terminal.get(int(v)) && !yield(lv.terminal.rank1(int(v)), q[:pos:pos]) {
				return
			}
			if pos >= len(q) {
				return
			}
			if v, ok = t.child(v, q[pos]); !ok {
				return
			}
			if lv.link.get(int(v)) {
				if pos, ok = t.matchLink(0, v, q, pos); !ok {
					return
				}
			} else {
				pos++
			}
		}
	}
}

// WithPrefix yields the ID and the bytes of every key that starts with
// prefix, in byte order. The yielded slice is reused: copy it to keep it.
func (t *Trie) WithPrefix(prefix []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		if t.numKeys == 0 {
			return
		}
		lv := &t.levels[0]
		buf := make([]byte, 0, len(prefix)+32)
		var v uint32
		var ok bool
		for pos := 0; pos < len(prefix); {
			if v, ok = t.child(v, prefix[pos]); !ok {
				return
			}
			s := len(buf)
			buf = t.appendEdge(v, buf)
			edge := buf[s:]
			rest := prefix[pos:]
			n := min(len(edge), len(rest))
			if string(edge[:n]) != string(rest[:n]) {
				return
			}
			pos += n
		}
		type frame struct {
			v   uint32
			len int
		}
		stack := []frame{{v, -1}}
		for len(stack) > 0 {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.len >= 0 {
				buf = t.appendEdge(f.v, buf[:f.len])
			}
			if lv.terminal.get(int(f.v)) && !yield(lv.terminal.rank1(int(f.v)), buf) {
				return
			}
			p := lv.louds.select0(int(f.v)) + 1
			first := p - int(f.v) - 1
			for c := first + lv.louds.nextZero(p) - p - 1; c >= first; c-- {
				stack = append(stack, frame{uint32(c), len(buf)})
			}
		}
	}
}

// All yields every key in byte order.
func (t *Trie) All() iter.Seq2[int, []byte] { return t.WithPrefix(nil) }

func reverse(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}

// SizeBytes returns the memory the trie's data takes, which is also about
// the size of its serialised form.
func (t *Trie) SizeBytes() int {
	n := t.tail.sizeBytes()
	for i := range t.levels {
		lv := &t.levels[i]
		n += 12 * len(lv.cache)
		n += lv.louds.sizeBytes() + len(lv.labels) + lv.link.sizeBytes() + lv.extras.sizeBytes() + lv.terminal.sizeBytes()
	}
	return n
}

// EqualFold yields every key equal to key under ASCII case folding, in byte
// order. The walk follows at most the two cases of each byte, so it costs
// about as much as two lookups per byte of key at worst. The yielded slice
// is reused: copy it to keep it.
func (t *Trie) EqualFold(key []byte) iter.Seq2[int, []byte] {
	return func(yield func(int, []byte) bool) {
		if t.numKeys == 0 {
			return
		}
		lv := &t.levels[0]
		buf := make([]byte, 0, len(key)+8)
		var walk func(v uint32) bool
		walk = func(v uint32) bool {
			pos := len(buf)
			if pos == len(key) {
				return !lv.terminal.get(int(v)) || yield(lv.terminal.rank1(int(v)), buf)
			}
			c := key[pos]
			cases := [2]byte{c, c}
			if 'a' <= c && c <= 'z' {
				cases[0] = c - ('a' - 'A')
			} else if 'A' <= c && c <= 'Z' {
				cases[1] = c + ('a' - 'A')
			}
			for i, b := range cases {
				if i == 1 && b == cases[0] {
					break
				}
				child, ok := t.child(v, b)
				if !ok {
					continue
				}
				buf = t.appendEdge(child, buf[:pos])
				if len(buf) > len(key) || !asciiEqualFold(buf[pos:], key[pos:len(buf)]) {
					continue
				}
				if !walk(child) {
					return false
				}
			}
			buf = buf[:pos]
			return true
		}
		walk(0)
	}
}

func asciiEqualFold(a, b []byte) bool {
	for i := range a {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
