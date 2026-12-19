package marisa

import (
	"bytes"
	"slices"
	"unsafe"
)

// tail holds the strings of the last level back to back. A string that is a
// suffix of another is not stored again: it points into the longer one.
// Without a zero byte in any string each one ends with a 0; otherwise the
// end bit vector marks the last byte of each.
type tail struct {
	buf  []byte
	ends bitvec // binary mode only
	text bool
	fsst *fsstTable // compressed mode: buf holds codes, each string ends in fsstEnd
}

func buildTail(strs [][]byte, compress bool) (tail, []uint32, error) {
	plain, offs, err := buildPlainTail(strs)
	if err != nil || !compress || len(strs) < 64 {
		return plain, offs, err
	}
	table := trainFSST(strs)
	enc := newFSSTEncoder(table)
	codes := make([][]byte, len(strs))
	var all []byte
	for i, s := range strs {
		start := len(all)
		all = enc.encode(all, s)
		codes[i] = all[start:len(all):len(all)]
	}
	ct, coffs, err := shareSuffixes(codes, func(prev []byte, cut int) bool { return codeStart(prev, cut) })
	if err != nil {
		return plain, offs, nil
	}
	ct.buf = append(ct.buf, fsstEnd) // a trailing escape can never run past the end
	ct.fsst = table
	if len(ct.buf)+len(table.sym)*9 >= plain.sizeBytes() {
		return plain, offs, nil
	}
	return ct, coffs, nil
}

// shareSuffixes stores strs back to back, each string that ends another one
// (and may start at that cut) pointing into it. The strings carry their own
// terminator.
func shareSuffixes(strs [][]byte, canCut func(prev []byte, cut int) bool) (tail, []uint32, error) {
	var t tail
	idx := make([]int, len(strs))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int { return compareReversed(strs[a], strs[b]) })
	offs := make([]uint32, len(strs))
	var prev []byte
	var prevOff int
	for k := len(idx) - 1; k >= 0; k-- {
		s := strs[idx[k]]
		if prev != nil && len(s) <= len(prev) && bytes.Equal(prev[len(prev)-len(s):], s) && canCut(prev, len(prev)-len(s)) {
			offs[idx[k]] = uint32(prevOff + len(prev) - len(s))
			continue
		}
		prev, prevOff = s, len(t.buf)
		if uint64(prevOff)+uint64(len(s))+1 > 1<<32 {
			return tail{}, nil, ErrTooLarge
		}
		offs[idx[k]] = uint32(prevOff)
		t.buf = append(t.buf, s...)
	}
	return t, offs, nil
}

func buildPlainTail(strs [][]byte) (tail, []uint32, error) {
	t := tail{text: true}
	for _, s := range strs {
		if bytes.IndexByte(s, 0) >= 0 {
			t.text = false
			break
		}
	}
	// Sorting by reversed bytes puts each suffix right before the strings
	// that end with it; walking down, a string is a suffix of the previous
	// one or starts a new entry.
	idx := make([]int, len(strs))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(a, b int) int { return compareReversed(strs[a], strs[b]) })
	offs := make([]uint32, len(strs))
	var ends bitBuilder
	var prev []byte
	var prevOff int
	for k := len(idx) - 1; k >= 0; k-- {
		s := strs[idx[k]]
		if prev != nil && len(s) <= len(prev) && bytes.Equal(prev[len(prev)-len(s):], s) {
			offs[idx[k]] = uint32(prevOff + len(prev) - len(s))
			continue
		}
		prev, prevOff = s, len(t.buf)
		if uint64(prevOff)+uint64(len(s))+1 > 1<<32 {
			return tail{}, nil, ErrTooLarge
		}
		offs[idx[k]] = uint32(prevOff)
		t.buf = append(t.buf, s...)
		if t.text {
			t.buf = append(t.buf, 0)
		} else {
			for range len(s) - 1 {
				ends.push(false)
			}
			ends.push(true)
		}
	}
	t.buf = t.buf[:len(t.buf):len(t.buf)]
	if !t.text {
		t.ends = ends.finish(false, false)
	}
	return t, offs, nil
}

func compareReversed(a, b []byte) int {
	i, j := len(a)-1, len(b)-1
	for ; i >= 0 && j >= 0; i, j = i-1, j-1 {
		if a[i] != b[j] {
			return int(a[i]) - int(b[j])
		}
	}
	return (i + 1) - (j + 1)
}

func (t *tail) match(off uint32, q []byte, pos int) (int, bool) {
	i := int(off)
	if f := t.fsst; f != nil {
		for {
			c := t.buf[i]
			switch c {
			case fsstEnd:
				return pos, true
			case fsstEscape:
				if pos >= len(q) || q[pos] != t.buf[i+1] {
					return pos, false
				}
				pos++
				i += 2
			default:
				n := int(f.n[c])
				if n > len(q)-pos || string(f.sym[c][:n]) != string(q[pos:pos+n]) {
					return pos, false
				}
				pos += n
				i++
			}
		}
	}
	if t.text {
		for ; t.buf[i] != 0; i++ {
			if pos >= len(q) || q[pos] != t.buf[i] {
				return pos, false
			}
			pos++
		}
		return pos, true
	}
	for {
		if pos >= len(q) || q[pos] != t.buf[i] {
			return pos, false
		}
		pos++
		if t.ends.get(i) {
			return pos, true
		}
		i++
	}
}

func (t *tail) appendTo(off uint32, buf []byte) []byte {
	i := int(off)
	if f := t.fsst; f != nil {
		for {
			switch c := t.buf[i]; c {
			case fsstEnd:
				return buf
			case fsstEscape:
				buf = append(buf, t.buf[i+1])
				i += 2
			default:
				buf = append(buf, f.sym[c][:f.n[c]]...)
				i++
			}
		}
	}
	if t.text {
		j := bytes.IndexByte(t.buf[i:], 0)
		return append(buf, t.buf[i:i+j]...)
	}
	j := i
	for !t.ends.get(j) {
		j++
	}
	return append(buf, t.buf[i:j+1]...)
}

func (t *tail) sizeBytes() int {
	n := len(t.buf) + t.ends.sizeBytes()
	if t.fsst != nil {
		n += 9 * 256
	}
	return n
}

// first returns the first byte of the string at off.
func (t *tail) first(off uint32) byte {
	if f := t.fsst; f != nil {
		switch c := t.buf[off]; c {
		case fsstEscape:
			return t.buf[off+1]
		case fsstEnd:
			return 0
		default:
			return f.sym[c][0]
		}
	}
	return t.buf[off]
}

func stringBytes(s string) []byte { return unsafe.Slice(unsafe.StringData(s), len(s)) }

// startsEdge reports whether a non-empty string starts at off, with a first
// code that first can read: an edge is never empty.
func (t *tail) startsEdge(off uint32) bool {
	if f := t.fsst; f != nil {
		c := t.buf[off]
		return c == fsstEscape || (c != fsstEnd && f.n[c] > 0)
	}
	return !t.text || t.buf[off] != 0
}
