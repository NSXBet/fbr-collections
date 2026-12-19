package marisa

import "math/bits"

// intvec stores unsigned integers in width bits each.
type intvec struct {
	words []uint64 // one spare word so get can read two words unchecked
	width uint
	n     int
}

func newIntvec(vals []uint32) intvec {
	var max uint32
	for _, x := range vals {
		max |= x
	}
	w := uint(bits.Len32(max))
	v := intvec{words: make([]uint64, (len(vals)*int(w)+63)/64+1), width: w, n: len(vals)}
	if w == 0 {
		return v
	}
	for i, x := range vals {
		p := uint(i) * w
		v.words[p>>6] |= uint64(x) << (p & 63)
		if p&63+w > 64 {
			v.words[p>>6+1] |= uint64(x) >> (64 - p&63)
		}
	}
	return v
}

func (v *intvec) get(i int) uint32 {
	if v.width == 0 {
		return 0
	}
	p := uint(i) * v.width
	lo := v.words[p>>6] >> (p & 63)
	if p&63+v.width > 64 {
		lo |= v.words[p>>6+1] << (64 - p&63)
	}
	return uint32(lo & (1<<v.width - 1))
}

func (v *intvec) sizeBytes() int { return 8 * len(v.words) }
