package marisa

import "math/bits"

// A bitvec is a static bit vector with constant-time rank and fast select.
//
// Rank uses one uint32 per 512-bit block (6.25% overhead): the number of ones
// before the block. A block is one 64-byte cache line, so rank costs one
// directory read plus at most eight popcounts on the same line.
//
// Select keeps, every selStep ones (and zeros), the block that holds that one
// (zero); the answer's block is found by a short search between two samples,
// then the bit inside the block by popcounts and a select in one word.
type bitvec struct {
	words []uint64 // len is a multiple of 8, with at least one word past the last bit
	n     int      // bits
	ones  int
	ranks []uint32 // ones before block b; len = blocks+1
	sel1  []uint32 // block of the (k*selStep)th one; trailing sentinel = blocks
	sel0  []uint32 // same for zeros
}

const (
	blockBits = 512
	blockLog  = 9
	selLog    = 9 // one sample every 512 ones or zeros
)

// bitBuilder appends bits one at a time.
type bitBuilder struct {
	words []uint64
	n     int
}

func (b *bitBuilder) push(bit bool) {
	if b.n&63 == 0 {
		b.words = append(b.words, 0)
	}
	if bit {
		b.words[b.n>>6] |= 1 << (b.n & 63)
	}
	b.n++
}

func (b *bitBuilder) finish(withSel0, withSel1 bool) bitvec {
	words := b.words
	need := (b.n>>6 + 1 + 7) &^ 7
	for len(words) < need {
		words = append(words, 0)
	}
	v := bitvec{words: words[:len(words):len(words)], n: b.n}
	v.index(withSel0, withSel1)
	return v
}

// index fills ranks and the select samples from words and n.
func (v *bitvec) index(withSel0, withSel1 bool) {
	blocks := len(v.words) / 8
	v.ranks = make([]uint32, blocks+1)
	ones := 0
	for b := 0; b < blocks; b++ {
		v.ranks[b] = uint32(ones)
		for _, w := range v.words[b*8 : b*8+8] {
			ones += bits.OnesCount64(w)
		}
	}
	v.ranks[blocks] = uint32(ones)
	v.ones = ones
	if withSel1 {
		v.sel1 = sample(v.ranks, func(b int) int { return int(v.ranks[b]) }, ones)
	}
	if withSel0 {
		v.sel0 = sample(v.ranks, func(b int) int { return b*blockBits - int(v.ranks[b]) }, v.n-ones)
	}
}

// sample returns, for k = 0, selStep, 2*selStep, ... < total, the block that
// holds the kth bit counted by before(b), followed by a sentinel.
func sample(ranks []uint32, before func(int) int, total int) []uint32 {
	blocks := len(ranks) - 1
	out := make([]uint32, 0, total>>selLog+2)
	b := 0
	for k := 0; k < total; k += 1 << selLog {
		for b+1 < blocks && before(b+1) <= k {
			b++
		}
		out = append(out, uint32(b))
	}
	return append(out, uint32(blocks))
}

func (v *bitvec) get(i int) bool { return v.words[i>>6]>>(i&63)&1 == 1 }

// rank1 returns the number of ones in [0, i). i may equal n.
func (v *bitvec) rank1(i int) int {
	r := int(v.ranks[i>>blockLog])
	w := i >> 6
	for j := w &^ 7; j < w; j++ {
		r += bits.OnesCount64(v.words[j])
	}
	return r + bits.OnesCount64(v.words[w]&(1<<(i&63)-1))
}

// select1 returns the position of the kth one (k from 0).
func (v *bitvec) select1(k int) int {
	lo, hi := int(v.sel1[k>>selLog]), int(v.sel1[k>>selLog+1])+1
	for lo+1 < hi { // last block with ranks[b] <= k
		mid := int(uint(lo+hi) >> 1)
		if int(v.ranks[mid]) <= k {
			lo = mid
		} else {
			hi = mid
		}
	}
	k -= int(v.ranks[lo])
	for j := lo * 8; ; j++ {
		w := v.words[j]
		c := bits.OnesCount64(w)
		if k < c {
			return j<<6 + selectInWord(w, k)
		}
		k -= c
	}
}

// select0 returns the position of the kth zero (k from 0).
func (v *bitvec) select0(k int) int {
	lo, hi := int(v.sel0[k>>selLog]), int(v.sel0[k>>selLog+1])+1
	for lo+1 < hi {
		mid := int(uint(lo+hi) >> 1)
		if mid*blockBits-int(v.ranks[mid]) <= k {
			lo = mid
		} else {
			hi = mid
		}
	}
	k -= lo*blockBits - int(v.ranks[lo])
	for j := lo * 8; ; j++ {
		w := ^v.words[j]
		c := bits.OnesCount64(w)
		if k < c {
			return j<<6 + selectInWord(w, k)
		}
		k -= c
	}
}

// nextZero returns the position of the first zero at or after i.
func (v *bitvec) nextZero(i int) int {
	j := i >> 6
	w := ^v.words[j] >> (i & 63)
	if w != 0 {
		return i + bits.TrailingZeros64(w)
	}
	for j++; ; j++ {
		if w := ^v.words[j]; w != 0 {
			return j<<6 + bits.TrailingZeros64(w)
		}
	}
}

// selectInWord returns the position of the kth one of w (k < popcount(w)).
// Byte popcounts are summed in parallel; the byte that holds the answer is
// the number of bytes whose running count is <= k.
func selectInWord(w uint64, k int) int {
	const l8, h8 = 0x0101010101010101, 0x8080808080808080
	s := w - (w>>1)&0x5555555555555555
	s = s&0x3333333333333333 + (s>>2)&0x3333333333333333
	s = (s + s>>4) & 0x0f0f0f0f0f0f0f0f
	cum := s * l8 // byte i: ones in bytes 0..i (each <= 64, fits in 7 bits)
	// byte i of le is 0x80 when cum_i <= k
	le := ((uint64(k)*l8 | h8) - cum) & h8
	byteIdx := bits.OnesCount64(le)
	shift := byteIdx * 8
	if byteIdx > 0 {
		k -= int(cum >> (shift - 8) & 0xff)
	}
	return shift + int(selectInByte[(w>>shift&0xff)<<3|uint64(k)])
}

var selectInByte = func() (t [256 * 8]uint8) {
	for b := 0; b < 256; b++ {
		k := 0
		for i := 0; i < 8; i++ {
			if b>>i&1 == 1 {
				t[b<<3|k] = uint8(i)
				k++
			}
		}
	}
	return
}()

// sizeBytes is the memory the vector and its indexes take.
func (v *bitvec) sizeBytes() int {
	return 8*len(v.words) + 4*(len(v.ranks)+len(v.sel1)+len(v.sel0))
}
