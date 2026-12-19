package marisa

import (
	"bytes"
	"errors"
	"math/bits"
	"slices"
	"sort"
)

// DefaultLevels is the number of nested tries Build uses by default.
const DefaultLevels = 3

// Options tune Build. The zero value uses the defaults.
type Options struct {
	// Levels is the number of nested tries, from 1 to 32. With 1, every
	// multi-byte edge goes to the tail. More levels share more of the edge
	// text and make long edges slower to compare. 0 means DefaultLevels.
	Levels int
	// CacheDivisor sizes the transition cache of each level: about one entry
	// per CacheDivisor nodes, rounded up to a power of two; a level with
	// fewer than 16 entries' worth of nodes gets none. The cache holds the
	// transitions most keys pass through. 0 means 256; a negative value
	// disables the cache.
	CacheDivisor int
	// PlainTail stores the last level's strings uncompressed. By default
	// they are compressed with a static symbol table (FSST) when that is
	// smaller, which keeps random access.
	PlainTail bool
}

// Build builds a trie of keys. Duplicate keys are stored once. keys is not
// modified and not referenced after Build returns.
func Build(keys [][]byte, opts *Options) (*Trie, error) {
	levels, div := DefaultLevels, 256
	if opts != nil && opts.Levels != 0 {
		levels = opts.Levels
	}
	if opts != nil && opts.CacheDivisor != 0 {
		div = opts.CacheDivisor
	}
	if levels < 1 || levels > 32 {
		return nil, errors.New("marisa: Levels must be in [1, 32]")
	}
	ks := slices.Clone(keys)
	slices.SortFunc(ks, bytes.Compare)
	ks = slices.CompactFunc(ks, bytes.Equal)
	t := &Trie{numKeys: len(ks)}
	if len(ks) == 0 {
		return t, nil
	}
	t.cacheDiv = div
	t.compressTail = opts == nil || !opts.PlainTail
	if _, err := t.buildLevel(ks, nil, levels); err != nil {
		return nil, err
	}
	return t, nil
}

// BuildStrings is Build for string keys.
func BuildStrings(keys []string, opts *Options) (*Trie, error) {
	bs := make([][]byte, len(keys))
	for i, k := range keys {
		bs[i] = stringBytes(k)
	}
	return Build(bs, opts)
}

type span struct{ begin, end, depth int }

// buildLevel builds level len(t.levels) from sorted, unique keys and the
// levels below it, and returns the node where each key ends. weights[i] is
// how often the level above refers to key i (nil: once each); the cache
// keeps the transitions with the most weight below them.
func (t *Trie) buildLevel(keys [][]byte, weights []uint32, maxLevels int) ([]uint32, error) {
	pre := make([]uint64, len(keys)+1)
	for i := range keys {
		w := uint64(1)
		if weights != nil {
			w = uint64(weights[i])
		}
		pre[i+1] = pre[i] + w
	}
	L := len(t.levels)
	t.levels = append(t.levels, level{})
	var louds, link, terminal bitBuilder
	louds.push(true)
	louds.push(false)
	labels := []byte{0}
	link.push(false)
	keyNode := make([]uint32, len(keys))
	var cands []cacheCand
	var rests [][]byte    // edge of each linked node, in node order
	var restNode []uint32 // the linked nodes

	queue := []span{{0, len(keys), 0}}
	for head := 0; head < len(queue); head++ {
		s := queue[head]
		isTerm := s.begin < s.end && len(keys[s.begin]) == s.depth
		if isTerm {
			keyNode[s.begin] = uint32(head)
			s.begin++
		}
		if L == 0 {
			terminal.push(isTerm)
		}
		for i := s.begin; i < s.end; {
			c := keys[i][s.depth]
			j := i + 1
			if j < s.end && keys[s.end-1][s.depth] != c {
				j = i + 1 + sort.Search(s.end-i-1, func(k int) bool { return keys[i+1+k][s.depth] != c })
			} else {
				j = s.end
			}
			first, last := keys[i], keys[j-1]
			end := s.depth + 1
			for end < len(first) && end < len(last) && first[end] == last[end] {
				end++
			}
			if uint64(len(labels)) >= 1<<32-1 {
				return nil, ErrTooLarge
			}
			cands = append(cands, cacheCand{uint32(head), uint32(len(labels)), c, pre[j] - pre[i]})
			labels = append(labels, c)
			link.push(end-s.depth > 1)
			if end-s.depth > 1 {
				rests = append(rests, first[s.depth:end])
				restNode = append(restNode, uint32(len(labels)-1))
			}
			louds.push(true)
			queue = append(queue, span{i, j, end})
			i = j
		}
		louds.push(false)
	}

	lv := &t.levels[L]
	lv.louds = louds.finish(true, true)
	lv.labels = labels[:len(labels):len(labels)]
	lv.link = link.finish(false, false)
	if L == 0 {
		lv.terminal = terminal.finish(false, true)
	}
	if len(rests) == 0 {
		lv.extras = newIntvec(nil)
		lv.fillCache(cands, L == 0, t.cacheDiv)
		return keyNode, nil
	}

	// Each linked node must reproduce its edge: forwards on level 0, where
	// edges are read root to leaf, and reversed below, where they are read
	// leaf to root. A level reads its own keys leaf to root, so it stores the
	// reverse of what it must reproduce; the tail stores it as is.
	for i, r := range rests {
		if L == 0 {
			rests[i] = reversed(r)
		}
	}
	// rests now hold what the next level stores; the tail stores the reverse.
	var vals []uint32
	if L+1 < maxLevels {
		order := make([]int, len(rests))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int { return bytes.Compare(rests[a], rests[b]) })
		uniq := make([][]byte, 0, len(rests))
		slot := make([]int, len(rests))
		for _, i := range order {
			if len(uniq) == 0 || !bytes.Equal(uniq[len(uniq)-1], rests[i]) {
				uniq = append(uniq, rests[i])
			}
			slot[i] = len(uniq) - 1
		}
		refs := make([]uint32, len(uniq))
		for _, k := range slot {
			refs[k]++
		}
		nodes, err := t.buildLevel(uniq, refs, maxLevels)
		if err != nil {
			return nil, err
		}
		vals = make([]uint32, len(rests))
		for i := range rests {
			vals[i] = nodes[slot[i]]
		}
	} else {
		strs := make([][]byte, len(rests))
		for i, r := range rests {
			strs[i] = reversed(r)
		}
		tl, offs, err := buildTail(strs, t.compressTail)
		if err != nil {
			return nil, err
		}
		t.tail, vals = tl, offs
	}
	lv = &t.levels[L]
	high := make([]uint32, len(vals))
	for i, x := range vals {
		lv.labels[restNode[i]] = byte(x)
		high[i] = x >> 8
	}
	lv.extras = newIntvec(high)
	lv.fillCache(cands, L == 0, t.cacheDiv)
	return keyNode, nil
}

func reversed(b []byte) []byte {
	r := make([]byte, len(b))
	for i, c := range b {
		r[len(b)-1-i] = c
	}
	return r
}

type cacheCand struct {
	parent, child uint32
	label         byte
	weight        uint64
}

// fillCache keeps, per slot, the transition with the most keys below it.
func (lv *level) fillCache(cands []cacheCand, down bool, div int) {
	if div < 0 || len(cands)/div < 16 {
		return
	}
	size := 16
	for size < len(cands)/div {
		size <<= 1
	}
	lv.cacheBits = uint(bits.TrailingZeros(uint(size)))
	lv.up = !down
	lv.cache = make([]cacheEntry, size)
	weight := make([]uint64, size)
	for i := range lv.cache {
		lv.cache[i].from = noNode
	}
	for _, c := range cands {
		var s uint32
		var e cacheEntry
		if down {
			s, e = lv.slot(c.parent, c.label), cacheEntry{c.parent, c.child, uint32(c.label)}
		} else {
			// child -> parent, with what the walk needs of the child
			x := uint32(lv.labels[c.child])
			if lv.link.get(int(c.child)) {
				if x = lv.linkOf(c.child); x >= cacheLinked {
					continue
				}
				x |= cacheLinked
			}
			s, e = lv.slot(c.child, 0), cacheEntry{c.child, c.parent, x}
		}
		if lv.cache[s].from == noNode || c.weight > weight[s] {
			lv.cache[s], weight[s] = e, c.weight
		}
	}
}
