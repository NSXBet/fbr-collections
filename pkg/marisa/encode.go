package marisa

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"unsafe"
)

// The serialised form is little-endian. Every section starts at a multiple
// of 8 bytes, so Load can use the vectors in place.
//
//	header: "GOMARISA" | u32 version | u32 flags | u64 keys | u64 levels
//	level:  bitvec louds | bytes labels | bitvec link | intvec extras |
//	        bitvec terminal | cache
//	tail:   bytes buf | bitvec ends | [bytes symbols (256x8) | bytes lengths (256)]
//	bitvec: u64 n | u64 ones | words (u64s) | ranks (u32s) | sel1 | sel0
//	intvec: u64 n | u64 width | words (u64s)
//	cache:  u64 bits | u64 up | entries as u32 from, to, label (u32s)
//
// u64s and u32s are a u64 count followed by the values, padded to 8 bytes.
const (
	magic        = "GOMARISA"
	version      = 1
	flagTextTail = 1
	flagFSSTTail = 2
)

type encoder struct{ b []byte }

func (e *encoder) u64(x uint64) { e.b = binary.LittleEndian.AppendUint64(e.b, x) }
func (e *encoder) pad() {
	for len(e.b)%8 != 0 {
		e.b = append(e.b, 0)
	}
}
func (e *encoder) raw(b []byte) { e.u64(uint64(len(b))); e.b = append(e.b, b...); e.pad() }
func (e *encoder) u64s(xs []uint64) {
	e.u64(uint64(len(xs)))
	for _, x := range xs {
		e.u64(x)
	}
}
func (e *encoder) u32s(xs []uint32) {
	e.u64(uint64(len(xs)))
	for _, x := range xs {
		e.b = binary.LittleEndian.AppendUint32(e.b, x)
	}
	e.pad()
}
func (e *encoder) bitvec(v *bitvec) {
	e.u64(uint64(v.n))
	e.u64(uint64(v.ones))
	e.u64s(v.words)
	e.u32s(v.ranks)
	e.u32s(v.sel1)
	e.u32s(v.sel0)
}
func (e *encoder) intvec(v *intvec) {
	e.u64(uint64(v.n))
	e.u64(uint64(v.width))
	e.u64s(v.words)
}

// AppendBinary appends the serialised trie to b.
func (t *Trie) AppendBinary(b []byte) ([]byte, error) {
	e := encoder{b}
	e.pad()
	e.b = append(e.b, magic...)
	flags := uint32(0)
	if t.tail.text {
		flags |= flagTextTail
	}
	if t.tail.fsst != nil {
		flags |= flagFSSTTail
	}
	e.b = binary.LittleEndian.AppendUint32(e.b, version)
	e.b = binary.LittleEndian.AppendUint32(e.b, flags)
	e.u64(uint64(t.numKeys))
	e.u64(uint64(len(t.levels)))
	for i := range t.levels {
		lv := &t.levels[i]
		e.bitvec(&lv.louds)
		e.raw(lv.labels)
		e.bitvec(&lv.link)
		e.intvec(&lv.extras)
		e.bitvec(&lv.terminal)
		e.u64(uint64(lv.cacheBits))
		up := uint64(0)
		if lv.up {
			up = 1
		}
		e.u64(up)
		flat := make([]uint32, 0, 3*len(lv.cache))
		for _, c := range lv.cache {
			flat = append(flat, c.from, c.to, c.x)
		}
		e.u32s(flat)
	}
	e.raw(t.tail.buf)
	e.bitvec(&t.tail.ends)
	if f := t.tail.fsst; f != nil {
		syms := make([]byte, 0, 256*8)
		for i := range f.sym {
			syms = append(syms, f.sym[i][:]...)
		}
		e.raw(syms)
		e.raw(f.n[:])
	}
	return e.b, nil
}

// MarshalBinary returns the serialised trie.
func (t *Trie) MarshalBinary() ([]byte, error) { return t.AppendBinary(nil) }

// WriteTo writes the serialised trie to w.
func (t *Trie) WriteTo(w io.Writer) (int64, error) {
	b, _ := t.AppendBinary(nil)
	n, err := w.Write(b)
	return int64(n), err
}

// UnmarshalBinary loads a copy of data into t.
func (t *Trie) UnmarshalBinary(data []byte) error {
	nt, err := Load(bytes.Clone(data))
	if err != nil {
		return err
	}
	*t = *nt
	return nil
}

type decoder struct {
	b   []byte
	off int
	err error
}

func (d *decoder) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(format, args...))
	}
}

func (d *decoder) take(n uint64) []byte {
	if d.err != nil {
		return nil
	}
	if n > uint64(len(d.b)-d.off) {
		d.fail("truncated at byte %d", d.off)
		return nil
	}
	b := d.b[d.off : d.off+int(n)]
	d.off += int(n)
	return b
}

func (d *decoder) u64() uint64 {
	b := d.take(8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

func (d *decoder) count(size uint64) uint64 {
	n := d.u64()
	if d.err == nil && n > uint64(len(d.b)-d.off)/size {
		d.fail("count %d past the end", n)
		return 0
	}
	return n
}

func (d *decoder) raw() []byte {
	n := d.count(1)
	b := d.take(n)
	d.take((8 - n%8) % 8)
	return b
}

func (d *decoder) u64s() []uint64 {
	n := d.count(8)
	b := d.take(8 * n)
	if d.err != nil || n == 0 {
		return nil
	}
	if littleEndian && uintptr(unsafe.Pointer(&b[0]))%8 == 0 {
		return unsafe.Slice((*uint64)(unsafe.Pointer(&b[0])), n)
	}
	out := make([]uint64, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint64(b[8*i:])
	}
	return out
}

func (d *decoder) u32s() []uint32 {
	n := d.count(4)
	b := d.take(4 * n)
	d.take(4 * (n % 2))
	if d.err != nil || n == 0 {
		return nil
	}
	if littleEndian && uintptr(unsafe.Pointer(&b[0]))%4 == 0 {
		return unsafe.Slice((*uint32)(unsafe.Pointer(&b[0])), n)
	}
	out := make([]uint32, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return out
}

var littleEndian = func() bool { x := uint16(1); return *(*byte)(unsafe.Pointer(&x)) == 1 }()

func (d *decoder) bitvec(withSel0, withSel1 bool) bitvec {
	v := bitvec{n: int(d.u64()), ones: int(d.u64())}
	v.words = d.u64s()
	v.ranks = d.u32s()
	v.sel1 = d.u32s()
	v.sel0 = d.u32s()
	if d.err != nil {
		return v
	}
	if len(v.words) == 0 && v.n == 0 && len(v.ranks) == 0 { // absent vector
		return bitvec{}
	}
	// The indexes are checked against the bits, so a query can trust them.
	var want bitvec
	want.words, want.n = v.words, v.n
	if len(v.words)%8 != 0 || v.n < 0 || v.n>>6+1 > len(v.words) {
		d.fail("bit vector of %d bits in %d words", v.n, len(v.words))
		return v
	}
	if v.n&63 != 0 && v.words[v.n>>6]>>(v.n&63) != 0 {
		d.fail("bits set past the end of a bit vector")
		return v
	}
	start := v.n >> 6 // n+63 could wrap on a 32-bit int
	if v.n&63 != 0 {
		start++ // the partial last word is checked above
	}
	for _, w := range v.words[start:] {
		if w != 0 {
			d.fail("bits set past the end of a bit vector")
			return v
		}
	}
	want.index(withSel0, withSel1)
	if want.ones != v.ones || !equalU32(want.ranks, v.ranks) || !equalU32(want.sel1, v.sel1) || !equalU32(want.sel0, v.sel0) {
		d.fail("bit vector index does not match its bits")
	}
	return v
}

func equalU32(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (d *decoder) intvec() intvec {
	v := intvec{n: int(d.u64())}
	w := d.u64()
	v.words = d.u64s()
	if d.err != nil {
		return v
	}
	if w > 32 || uint64(len(v.words)) != (uint64(v.n)*w+63)/64+1 {
		d.fail("integer vector of %d x %d bits in %d words", v.n, w, len(v.words))
	}
	v.width = uint(w)
	return v
}

// Load returns the trie serialised in data, using data in place where it is
// 8-byte aligned (as a file mapping or most allocations are). data must not
// change while the trie is in use. Load checks the whole structure, so the
// queries of a trie it returns cannot fail or loop on damaged data.
func Load(data []byte) (*Trie, error) {
	d := &decoder{b: data}
	if string(d.take(8)) != magic {
		return nil, fmt.Errorf("%w: not a go-marisa dictionary", ErrFormat)
	}
	h := d.take(8)
	if d.err != nil {
		return nil, d.err
	}
	if v := binary.LittleEndian.Uint32(h); v != version {
		return nil, fmt.Errorf("%w: version %d, want %d", ErrFormat, v, version)
	}
	flags := binary.LittleEndian.Uint32(h[4:])
	t := &Trie{numKeys: int(d.u64())}
	nl := d.u64()
	if d.err == nil && (nl > 32 || (nl == 0) != (t.numKeys == 0)) {
		d.fail("%d levels for %d keys", nl, t.numKeys)
	}
	for i := uint64(0); i < nl && d.err == nil; i++ {
		var lv level
		lv.louds = d.bitvec(true, true)
		lv.labels = d.raw()
		lv.link = d.bitvec(false, false)
		lv.extras = d.intvec()
		lv.terminal = d.bitvec(false, i == 0)
		lv.cacheBits = uint(d.u64())
		lv.up = d.u64() == 1
		flat := d.u32s()
		if d.err == nil && (len(flat)%3 != 0 || (len(flat) > 0 && (lv.cacheBits > 32 || len(flat)/3 != 1<<lv.cacheBits))) {
			d.fail("cache of %d words for %d bits", len(flat), lv.cacheBits)
		}
		if d.err == nil {
			lv.cache = make([]cacheEntry, len(flat)/3)
			for j := range lv.cache {
				lv.cache[j] = cacheEntry{flat[3*j], flat[3*j+1], flat[3*j+2]}
			}
		}
		t.levels = append(t.levels, lv)
	}
	t.tail.buf = d.raw()
	t.tail.ends = d.bitvec(false, false)
	t.tail.text = flags&flagTextTail != 0
	if flags&flagFSSTTail != 0 {
		syms, n := d.raw(), d.raw()
		if d.err == nil && (len(syms) != 256*8 || len(n) != 256) {
			d.fail("symbol table of %d and %d bytes", len(syms), len(n))
		}
		if d.err == nil {
			f := &fsstTable{}
			for i := range f.sym {
				copy(f.sym[i][:], syms[8*i:])
				f.n[i] = n[i]
			}
			t.tail.fsst = f
		}
	}
	if d.err == nil && d.off != len(data) {
		d.fail("%d bytes after the dictionary", len(data)-d.off)
	}
	if d.err != nil {
		return nil, d.err
	}
	if err := t.check(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrFormat, err)
	}
	return t, nil
}

// check verifies what the queries rely on: LOUDS shape, sizes, every link in
// range and every cache entry moving the right way.
func (t *Trie) check() error {
	for L := range t.levels {
		lv := &t.levels[L]
		nodes := len(lv.labels)
		if nodes == 0 || lv.louds.n != 2*nodes+1 || lv.louds.ones != nodes {
			return fmt.Errorf("level %d: %d labels for a LOUDS of %d bits", L, nodes, lv.louds.n)
		}
		// "10" first, and every node created (a 1) after its parent's list opened.
		ones, zeros := 0, 0
		for p := 0; p < lv.louds.n; p++ {
			if lv.louds.get(p) {
				if p > 0 && (zeros == 0 || zeros-1 >= ones) {
					return fmt.Errorf("level %d: LOUDS child before its parent", L)
				}
				ones++
			} else {
				zeros++
			}
			if p == 0 && ones != 1 {
				return fmt.Errorf("level %d: LOUDS does not start with the root", L)
			}
		}
		if lv.link.n != nodes || lv.link.get(0) || lv.extras.n != lv.link.ones {
			return fmt.Errorf("level %d: link flags do not match the nodes", L)
		}
		if L == 0 {
			if lv.terminal.n != nodes || lv.terminal.ones != t.numKeys {
				return fmt.Errorf("terminal flags do not match the keys")
			}
		} else if lv.terminal.n != 0 {
			return fmt.Errorf("level %d: terminal flags below level 0", L)
		}
		limit := uint64(len(t.tail.buf))
		if L+1 < len(t.levels) {
			limit = uint64(len(t.levels[L+1].labels))
		}
		for v, k := 1, 0; L > 0 && v < nodes; v++ { // level 0's links: checkOrder
			if !lv.link.get(v) {
				continue
			}
			x := uint64(lv.extras.get(k))<<8 | uint64(lv.labels[v]) // linkOf without the rank
			k++
			if x >= limit || (L+1 < len(t.levels) && x == 0) {
				return fmt.Errorf("level %d: link %d out of range", L, x)
			}
			if L+1 == len(t.levels) && !t.tail.startsEdge(uint32(x)) {
				return fmt.Errorf("level %d: link %d to an empty tail string", L, x)
			}
		}
		for _, e := range lv.cache {
			if e.from == noNode {
				continue
			}
			if uint64(e.from) >= uint64(nodes) || uint64(e.to) >= uint64(nodes) || (lv.up && e.to >= e.from) || (!lv.up && (e.to <= e.from || e.x > 0xff)) {
				return fmt.Errorf("level %d: bad cache entry", L)
			}
			if lv.up && e.x&cacheLinked != 0 {
				if x := uint64(e.x &^ cacheLinked); x >= limit || (L+1 < len(t.levels) && x == 0) {
					return fmt.Errorf("level %d: cached link %d out of range", L, x)
				}
			} else if lv.up && e.x > 0xff {
				return fmt.Errorf("level %d: bad cache entry", L)
			}
		}
	}
	if len(t.levels) > 0 && t.numKeys == 0 {
		return fmt.Errorf("levels without keys")
	}
	if f := t.tail.fsst; f != nil {
		b := t.tail.buf
		if t.tail.text || len(b) < 2 || b[len(b)-1] != fsstEnd || b[len(b)-2] != fsstEnd {
			return fmt.Errorf("compressed tail not terminated")
		}
		for c, n := range f.n {
			if n > 8 || (c >= fsstMaxCodes && n != 0) {
				return fmt.Errorf("bad symbol table")
			}
		}
	} else if t.tail.text {
		if len(t.tail.buf) > 0 && t.tail.buf[len(t.tail.buf)-1] != 0 {
			return fmt.Errorf("text tail not terminated")
		}
	} else if t.tail.ends.n != len(t.tail.buf) || (len(t.tail.buf) > 0 && !t.tail.ends.get(len(t.tail.buf)-1)) {
		return fmt.Errorf("binary tail ends do not match")
	}
	if len(t.levels) > 0 {
		return t.checkOrder() // reads edges, so it runs after every bound above
	}
	return nil
}

// checkOrder checks what Lookup relies on and the shape alone does not give:
// siblings on level 0 in strictly increasing order of first byte, and cache
// entries that agree with the trie. It runs after the range and tail checks,
// so every link and tail string it reads is in bounds.
func (t *Trie) checkOrder() error {
	lv := &t.levels[0]
	// Node v is the v-th 1 of the LOUDS; a 1 right after a 1 is its sibling.
	v, k, prev, sib := uint32(0), 0, byte(0), false
	for p := 0; p < lv.louds.n; p++ {
		if !lv.louds.get(p) {
			sib = false
			continue
		}
		c := lv.labels[v]
		if lv.link.get(int(v)) {
			// The range check of check's link loop, done here so the walk
			// reads each link and its first byte once.
			x := lv.extras.get(k)<<8 | uint32(c) // linkOf without the rank
			k++
			if len(t.levels) > 1 {
				if x == 0 || uint64(x) >= uint64(len(t.levels[1].labels)) {
					return fmt.Errorf("level 0: link %d out of range", x)
				}
				c = t.firstByte(1, x)
			} else {
				if uint64(x) >= uint64(len(t.tail.buf)) || !t.tail.startsEdge(x) {
					return fmt.Errorf("level 0: link %d out of range or to an empty tail string", x)
				}
				c = t.tail.first(x)
			}
		}
		if sib && prev >= c {
			return fmt.Errorf("level 0: siblings out of order")
		}
		v, prev, sib = v+1, c, true
	}
	for L := range t.levels {
		lv := &t.levels[L]
		if lv.up != (L > 0 && len(lv.cache) > 0) && (lv.up || len(lv.cache) > 0) {
			// child reads level 0 down and matchUp reads the others up; up
			// with no cache would index an empty one.
			return fmt.Errorf("level %d: cache in the wrong direction", L)
		}
		for _, e := range lv.cache {
			if e.from == noNode {
				continue
			}
			if !lv.up {
				if lv.parentSlow(e.to) != e.from || uint32(t.firstByte(L, e.to)) != e.x {
					return fmt.Errorf("level %d: cache entry does not match the trie", L)
				}
				continue
			}
			x := uint32(lv.labels[e.from])
			if lv.link.get(int(e.from)) {
				x = cacheLinked | lv.linkOf(e.from)
			}
			if e.from == 0 || lv.parentSlow(e.from) != e.to || e.x != x {
				return fmt.Errorf("level %d: cache entry does not match the trie", L)
			}
		}
	}
	return nil
}
