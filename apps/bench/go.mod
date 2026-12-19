module github.com/NSXBet/go-marisa-trie/apps/bench

go 1.25.0

require (
	github.com/NSXBet/go-marisa-trie v0.0.0-20261219001415-06c70cea3f3d
	github.com/NSXBet/go-marisa-trie/packages/marisa v0.0.0
	github.com/blevesearch/vellum v1.2.0
)

require (
	github.com/bits-and-blooms/bitset v1.24.2 // indirect
	github.com/blevesearch/mmap-go v1.2.0 // indirect
	golang.org/x/sys v0.40.0 // indirect
)

replace github.com/NSXBet/go-marisa-trie/packages/marisa => ../../packages/marisa
