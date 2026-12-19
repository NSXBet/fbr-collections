package marisa

import (
	"bytes"
	"slices"
)

// A symbol table in the manner of FSST (Boncz, Neumann, Leis, "FSST: Fast
// Random Access String Compression", VLDB 2020): up to 254 symbols of 1 to 8
// bytes, each written as one code byte. Code fsstEscape is followed by a
// literal byte; code fsstEnd ends a string. A string decodes from any of its
// code boundaries, so compressed strings still share suffixes in the tail.
type fsstTable struct {
	sym [256][8]byte
	n   [256]uint8 // symbol length; 0 for unused codes
}

const (
	fsstEscape   = 255
	fsstEnd      = 254
	fsstMaxCodes = 254
	fsstSample   = 1 << 20
)

// trainFSST builds a table for strs by the paper's iterative refinement:
// compress a sample with the current table, count how often each symbol and
// each pair of consecutive symbols occur, and keep the 254 candidates (the
// symbols, single bytes and concatenations of pairs) that save the most.
func trainFSST(strs [][]byte) *fsstTable {
	var sample [][]byte
	total := 0
	step := 1
	for _, s := range strs {
		total += len(s)
	}
	if total > fsstSample {
		step = total/fsstSample + 1
	}
	for i := 0; i < len(strs); i += step {
		sample = append(sample, strs[i])
	}
	var syms [][]byte
	for gen := 0; gen < 5; gen++ {
		e := newFSSTEncoder(newFSSTTable(syms))
		// tokens: codes 0..len(syms)-1, and 256+b for a literal byte b
		count1 := map[int]int{}
		count2 := map[[2]int]int{}
		for _, s := range sample {
			prev := -1
			for i := 0; i < len(s); {
				code, n := e.longest(s[i:])
				tok := code
				if n == 0 {
					tok, n = 256+int(s[i]), 1
				}
				count1[tok]++
				if prev >= 0 {
					count2[[2]int{prev, tok}]++
				}
				prev = tok
				i += n
			}
		}
		bytesOf := func(tok int) []byte {
			if tok >= 256 {
				return []byte{byte(tok - 256)}
			}
			return syms[tok]
		}
		gain := map[string]int{}
		for tok, c := range count1 {
			b := bytesOf(tok)
			gain[string(b)] += c * len(b)
		}
		for p, c := range count2 {
			b := append(slices.Clone(bytesOf(p[0])), bytesOf(p[1])...)
			if len(b) <= 8 {
				gain[string(b)] += c * len(b)
			}
		}
		type cand struct {
			s string
			g int
		}
		cands := make([]cand, 0, len(gain))
		for s, g := range gain {
			if len(s) > 1 || g > 1 { // a single byte pays only when it recurs
				cands = append(cands, cand{s, g})
			}
		}
		slices.SortFunc(cands, func(a, b cand) int {
			if a.g != b.g {
				return b.g - a.g
			}
			return bytes.Compare([]byte(a.s), []byte(b.s))
		})
		syms = syms[:0]
		for _, c := range cands[:min(len(cands), fsstMaxCodes)] {
			syms = append(syms, []byte(c.s))
		}
	}
	return newFSSTTable(syms)
}

func newFSSTTable(syms [][]byte) *fsstTable {
	t := &fsstTable{}
	for i, s := range syms {
		copy(t.sym[i][:], s)
		t.n[i] = uint8(len(s))
	}
	return t
}

// encoder for building: symbols by first byte, longest first.
type fsstEncoder struct {
	t     *fsstTable
	first [256][]int
}

func newFSSTEncoder(t *fsstTable) *fsstEncoder {
	e := &fsstEncoder{t: t}
	for c := 0; c < fsstMaxCodes; c++ {
		if t.n[c] > 0 {
			e.first[t.sym[c][0]] = append(e.first[t.sym[c][0]], c)
		}
	}
	for b := range e.first {
		slices.SortFunc(e.first[b], func(x, y int) int { return int(t.n[y]) - int(t.n[x]) })
	}
	return e
}

// longest returns the code of the longest symbol that prefixes s, and its
// length (0 when none does).
func (e *fsstEncoder) longest(s []byte) (int, int) {
	for _, c := range e.first[s[0]] {
		l := int(e.t.n[c])
		if l <= len(s) && bytes.Equal(e.t.sym[c][:l], s[:l]) {
			return c, l
		}
	}
	return 0, 0
}

// encode appends the codes of s and fsstEnd.
func (e *fsstEncoder) encode(dst, s []byte) []byte {
	for i := 0; i < len(s); {
		c, n := e.longest(s[i:])
		if n > 0 {
			dst = append(dst, byte(c))
		} else {
			dst, n = append(dst, fsstEscape, s[i]), 1
		}
		i += n
	}
	return append(dst, fsstEnd)
}

// codeStarts reports whether off is the start of a code in enc.
func codeStart(enc []byte, off int) bool {
	for i := 0; i < len(enc); {
		if i == off {
			return true
		}
		if i > off {
			return false
		}
		if enc[i] == fsstEscape {
			i += 2
		} else {
			i++
		}
	}
	return off == len(enc)
}
