package eliasfano

import (
	"math/rand/v2"
	"testing"
)

func benchSeq(b *testing.B) (*Seq, []uint64) {
	r := rand.New(rand.NewPCG(7, 8))
	vals := sortedRandom(r, 1_000_000, 1<<36)
	s, err := New(vals)
	if err != nil {
		b.Fatal(err)
	}
	return s, vals
}

func BenchmarkGet(b *testing.B) {
	s, vals := benchSeq(b)
	r := rand.New(rand.NewPCG(9, 10))
	for b.Loop() {
		s.Get(r.IntN(len(vals)))
	}
}

func BenchmarkPair(b *testing.B) {
	s, vals := benchSeq(b)
	r := rand.New(rand.NewPCG(13, 14))
	for b.Loop() {
		s.Pair(r.IntN(len(vals) - 1))
	}
}

func BenchmarkLoad(b *testing.B) {
	s, _ := benchSeq(b)
	data, _ := s.MarshalBinary()
	for b.Loop() {
		if _, err := Load(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNextGEQ(b *testing.B) {
	s, _ := benchSeq(b)
	r := rand.New(rand.NewPCG(11, 12))
	for b.Loop() {
		s.NextGEQ(r.Uint64N(1 << 36))
	}
}

func BenchmarkAll(b *testing.B) {
	s, _ := benchSeq(b)
	for b.Loop() {
		for range s.All() {
		}
	}
}
