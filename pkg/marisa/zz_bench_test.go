package marisa

import (
	"bufio"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func loadKeys(b *testing.B, path string) [][]byte {
	f, err := os.Open(path)
	if err != nil {
		b.Skip(err)
	}
	defer f.Close()
	var keys [][]byte
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		keys = append(keys, slices.Clone(sc.Bytes()))
	}
	return keys
}

func BenchmarkLookupNPM(b *testing.B) {
	keys := loadKeys(b, os.Getenv("NPM"))
	tr, _ := Build(keys, nil)
	rand.New(rand.NewPCG(1, 1)).Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr.Lookup(keys[i%len(keys)])
	}
}
