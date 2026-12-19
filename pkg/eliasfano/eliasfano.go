// Package eliasfano stores a non-decreasing sequence of uint64 values in
// Elias-Fano form: about 2 + log2(max/n) bits per value, with constant-time
// access by index and a fast search for the first value at or above a bound.
//
// Each value is split into low bits, stored packed, and high bits, stored in
// unary in a bit vector. Select samples over that bit vector find the i-th
// value and the start of a high bucket without scanning the whole vector.
package eliasfano

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"math/bits"
)

// sampleRate is the number of ones (or zeros) between two select samples.
const sampleRate = 256

const (
	magic      = "FBREFS01"
	headerSize = 8 + 8 + 8 + 8 // magic, n, nbits, low width
)

// Seq is an immutable non-decreasing sequence. It is safe for concurrent use.
type Seq struct {
	n     int
	l     uint     // width of the low part of each value
	lows  []uint64 // n values of l bits each, packed little-endian
	highs []uint64 // bit i+(v>>l) is set for the i-th value v
	nbits int      // length of highs in bits
	sel1  []int    // sel1[k] is the position of the (k*sampleRate)-th one
	sel0  []int    // sel0[k] is the position of the (k*sampleRate)-th zero
}

// New builds a sequence from values, which must be non-decreasing.
func New(values []uint64) (*Seq, error) {
	n := len(values)
	for i := 1; i < n; i++ {
		if values[i] < values[i-1] {
			return nil, fmt.Errorf("eliasfano: value %d (%d) is less than value %d (%d)", i, values[i], i-1, values[i-1])
		}
	}
	s := &Seq{n: n}
	if n == 0 {
		return s, nil
	}
	last := values[n-1]
	if q := last / uint64(n); q > 0 {
		s.l = uint(bits.Len64(q) - 1)
	}
	s.nbits = n + int(last>>s.l) + 1
	s.lows = make([]uint64, lowWords(n, s.l))
	s.highs = make([]uint64, (s.nbits+63)/64)
	mask := uint64(1)<<s.l - 1
	for i, v := range values {
		s.setLow(i, v&mask)
		p := i + int(v>>s.l)
		s.highs[p/64] |= 1 << (p % 64)
	}
	s.sample()
	return s, nil
}

// Len returns the number of values.
func (s *Seq) Len() int { return s.n }

// Get returns the i-th value. It panics if i is out of range, like a slice.
func (s *Seq) Get(i int) uint64 {
	if i < 0 || i >= s.n {
		panic(fmt.Sprintf("eliasfano: index %d out of range [0,%d)", i, s.n))
	}
	return s.value(i, s.select1(i))
}

// Pair returns the i-th and the (i+1)-th values with one select, for a
// sequence of ends where row i spans [Get(i), Get(i+1)). It panics if i+1
// is out of range.
func (s *Seq) Pair(i int) (uint64, uint64) {
	if i < 0 || i+1 >= s.n {
		panic(fmt.Sprintf("eliasfano: pair %d out of range [0,%d)", i, s.n-1))
	}
	p := s.select1(i)
	return s.value(i, p), s.value(i+1, s.nextOne(p+1))
}

// NextGEQ returns the index and value of the first value at or above x.
// ok is false when every value is below x; i is then Len().
func (s *Seq) NextGEQ(x uint64) (i int, v uint64, ok bool) {
	if s.n == 0 {
		return 0, 0, false
	}
	hx := x >> s.l
	if hx > uint64(s.nbits-s.n-1) { // above the highest bucket
		return s.n, 0, false
	}
	p := 0
	if hx > 0 {
		p = s.select0(int(hx)-1) + 1
	}
	i = p - int(hx) // ones before position p
	for ; i < s.n; i++ {
		p = s.nextOne(p)
		if v = s.value(i, p); v >= x {
			return i, v, true
		}
		p++
	}
	return s.n, 0, false
}

// PrevLEQ returns the index and value of the last value at or below x.
// ok is false when every value is above x; i is then -1.
func (s *Seq) PrevLEQ(x uint64) (i int, v uint64, ok bool) {
	if x != ^uint64(0) {
		i, _, _ = s.NextGEQ(x + 1)
	} else {
		i = s.n
	}
	if i == 0 {
		return -1, 0, false
	}
	return i - 1, s.Get(i - 1), true
}

// Rank returns how many values are below x.
func (s *Seq) Rank(x uint64) int {
	i, _, _ := s.NextGEQ(x)
	return i
}

// Contains reports whether x is in the sequence.
func (s *Seq) Contains(x uint64) bool {
	_, v, ok := s.NextGEQ(x)
	return ok && v == x
}

// All yields every index and value in order.
func (s *Seq) All() iter.Seq2[int, uint64] {
	return func(yield func(int, uint64) bool) {
		p := 0
		for i := 0; i < s.n; i++ {
			p = s.nextOne(p)
			if !yield(i, s.value(i, p)) {
				return
			}
			p++
		}
	}
}

// value decodes the i-th value, whose one sits at position p of highs.
func (s *Seq) value(i, p int) uint64 {
	return uint64(p-i)<<s.l | s.low(i)
}

func (s *Seq) low(i int) uint64 {
	if s.l == 0 {
		return 0
	}
	off := uint64(i) * uint64(s.l) // uint64: n*l passes 2^32 bits on 32-bit hosts
	w, b := off/64, uint(off%64)
	v := s.lows[w] >> b
	if b+s.l > 64 {
		v |= s.lows[w+1] << (64 - b)
	}
	return v & (1<<s.l - 1)
}

func (s *Seq) setLow(i int, v uint64) {
	if s.l == 0 {
		return
	}
	off := uint64(i) * uint64(s.l) // uint64: n*l passes 2^32 bits on 32-bit hosts
	w, b := off/64, uint(off%64)
	s.lows[w] |= v << b
	if b+s.l > 64 {
		s.lows[w+1] |= v >> (64 - b)
	}
}

// nextOne returns the position of the first one at or after p.
func (s *Seq) nextOne(p int) int {
	w := p / 64
	word := s.highs[w] &^ (1<<(p%64) - 1)
	for word == 0 {
		w++
		word = s.highs[w]
	}
	return w*64 + bits.TrailingZeros64(word)
}

func (s *Seq) select1(i int) int {
	return selectBit(s.highs, s.sel1, i, false)
}

func (s *Seq) select0(i int) int {
	return selectBit(s.highs, s.sel0, i, true)
}

// selectBit returns the position of the i-th one (or zero, when inverted),
// starting from the nearest sample below it.
func selectBit(words []uint64, samples []int, i int, inverted bool) int {
	p := samples[i/sampleRate]
	r := i % sampleRate
	w := p / 64
	word := words[w]
	if inverted {
		word = ^word
	}
	word &^= 1<<(p%64) - 1
	for {
		if c := bits.OnesCount64(word); r < c {
			return w*64 + selectInWord(word, r)
		} else {
			r -= c
		}
		w++
		word = words[w]
		if inverted {
			word = ^word
		}
	}
}

// sample records the position of every sampleRate-th one and zero, a word
// at a time: Load runs it on every sequence it reads.
func (s *Seq) sample() {
	s.sel1, s.sel0 = nil, nil
	ones, zeros := 0, 0
	next1, next0 := 0, 0 // the counts at which the next samples fall
	for w := range s.highs {
		valid := min(64, s.nbits-w*64)
		mask := ^uint64(0)
		if valid < 64 {
			mask = 1<<valid - 1
		}
		o, z := s.highs[w]&mask, ^s.highs[w]&mask
		for c := bits.OnesCount64(o); next1 < ones+c; next1 += sampleRate {
			s.sel1 = append(s.sel1, w*64+selectInWord(o, next1-ones))
		}
		for c := bits.OnesCount64(z); next0 < zeros+c; next0 += sampleRate {
			s.sel0 = append(s.sel0, w*64+selectInWord(z, next0-zeros))
		}
		ones += bits.OnesCount64(o)
		zeros += bits.OnesCount64(z)
	}
}

// selectInWord returns the position of the k-th one of w, counted from 0.
func selectInWord(w uint64, k int) int {
	for ; k > 0; k-- {
		w &= w - 1
	}
	return bits.TrailingZeros64(w)
}

func lowWords(n int, l uint) int {
	if l == 0 {
		return 0
	}
	return int((uint64(n)*uint64(l) + 63) / 64)
}

// AppendBinary appends the little-endian encoding of s to b.
func (s *Seq) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic...)
	b = binary.LittleEndian.AppendUint64(b, uint64(s.n))
	b = binary.LittleEndian.AppendUint64(b, uint64(s.nbits))
	b = binary.LittleEndian.AppendUint64(b, uint64(s.l))
	for _, w := range s.lows {
		b = binary.LittleEndian.AppendUint64(b, w)
	}
	for _, w := range s.highs {
		b = binary.LittleEndian.AppendUint64(b, w)
	}
	return b, nil
}

// WriteTo writes the encoding of s to w.
func (s *Seq) WriteTo(w io.Writer) (int64, error) {
	b, _ := s.AppendBinary(nil)
	n, err := w.Write(b)
	return int64(n), err
}

// MarshalBinary returns the encoding of s.
func (s *Seq) MarshalBinary() ([]byte, error) { return s.AppendBinary(nil) }

// ErrFormat reports data that is not a valid encoded sequence.
var ErrFormat = errors.New("eliasfano: invalid data")

// Load decodes a sequence written by AppendBinary. It copies what it needs
// from data and checks every structural invariant, so a sequence it returns
// never panics and never decreases. The format has no checksum: damage that
// keeps the structure valid, such as a flipped low bit, changes values
// silently. Check the bytes' integrity first when that matters.
func Load(data []byte) (*Seq, error) {
	if len(data) < headerSize || string(data[:8]) != magic {
		return nil, fmt.Errorf("%w: bad header", ErrFormat)
	}
	n := binary.LittleEndian.Uint64(data[8:])
	nbits := binary.LittleEndian.Uint64(data[16:])
	l := binary.LittleEndian.Uint64(data[24:])
	body := uint64(len(data) - headerSize)
	// Bound the counts by the input size before any arithmetic on them.
	if l > 63 || nbits > body*8 || nbits > math.MaxInt || (n == 0) != (nbits == 0) || (n > 0 && nbits <= n) {
		return nil, fmt.Errorf("%w: bad sizes", ErrFormat)
	}
	s := &Seq{n: int(n), l: uint(l), nbits: int(nbits)}
	lw, hw := uint64(lowWords(s.n, s.l)), (nbits+63)/64
	if body != (lw+hw)*8 {
		return nil, fmt.Errorf("%w: length %d, want %d", ErrFormat, body, (lw+hw)*8)
	}
	words := make([]uint64, lw+hw)
	for i := range words {
		words[i] = binary.LittleEndian.Uint64(data[headerSize+8*i:])
	}
	s.lows, s.highs = words[:lw:lw], words[lw:]
	ones := 0
	for _, w := range s.highs {
		ones += bits.OnesCount64(w)
	}
	if ones != s.n {
		return nil, fmt.Errorf("%w: %d values in the high bits, want %d", ErrFormat, ones, s.n)
	}
	if s.n > 0 {
		// The last value's one sits at nbits-2; bit nbits-1 closes the last
		// bucket with a zero, and nothing follows it.
		last, end := s.nbits-2, s.nbits-1
		if s.highs[last/64]>>(last%64)&1 == 0 || s.highs[end/64]>>(end%64) != 0 {
			return nil, fmt.Errorf("%w: high bits do not end at bit %d", ErrFormat, last)
		}
	}
	if s.l > 0 && s.n > 0 {
		// Bits of the last low word past n*l must be zero.
		if used := uint(uint64(s.n) * uint64(s.l) % 64); used != 0 && s.lows[lw-1]>>used != 0 {
			return nil, fmt.Errorf("%w: stray low bits", ErrFormat)
		}
	}
	s.sample()
	// Low bits out of order inside one high bucket would decode as a
	// decreasing sequence, which every search here assumes away.
	var prev uint64
	i := 0
	for w, word := range s.highs {
		for ; word != 0; word &= word - 1 {
			v := s.value(i, w*64+bits.TrailingZeros64(word))
			if v < prev {
				return nil, fmt.Errorf("%w: value %d decreases", ErrFormat, i)
			}
			prev = v
			i++
		}
	}
	return s, nil
}
