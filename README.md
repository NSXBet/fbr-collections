<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-dark.svg">
  <img src="docs/assets/banner-hero-light.svg" alt="fbr-collections: compact data structures in pure Go, one module each." width="100%">
</picture>

<p align="center">
  <a href="#marisa">marisa</a> &nbsp;·&nbsp;
  <a href="#eliasfano">eliasfano</a> &nbsp;·&nbsp;
  <a href="#development">Development</a> &nbsp;·&nbsp;
  <a href="#license">License</a>
</p>

# fbr-collections

Compact data structures and the algorithms behind them, in pure Go, with no
dependencies. Each one is its own Go module under `pkg/`, versioned
and imported on its own; more will join them as they are needed.

| Package | What it is |
|---|---|
| [`pkg/marisa`](pkg/marisa) | MARISA trie: a static, space-efficient string dictionary |
| [`pkg/eliasfano`](pkg/eliasfano) | Elias-Fano: a static, compressed sequence of sorted integers |

```sh
go get github.com/NSXBet/fbr-collections/pkg/marisa
go get github.com/NSXBet/fbr-collections/pkg/eliasfano
```

While the repository is private, set
`GOPRIVATE=github.com/NSXBet/*` and give git access to GitHub.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-marisa-dark.svg">
  <img src="docs/assets/section-marisa-light.svg" alt="marisa" width="100%">
</picture>

## marisa

A static, space-efficient string dictionary for Go: a MARISA trie
(Matching Algorithm with Recursively Implemented StorAge), written from the
published design.

It maps each key of a fixed set to an ID in `[0, n)` and back. It answers
exact lookups, the keys that are prefixes of a string, the keys that start
with a prefix, and ASCII-case-insensitive lookups. The dictionary loads from
a byte slice in place, so a memory-mapped file is ready to query at once.

```go
import "github.com/NSXBet/fbr-collections/pkg/marisa"

t, _ := marisa.BuildStrings([]string{"app", "apple", "apply"}, nil)
id, ok := t.LookupString("apple") // 1, true (IDs are not in key order)
key := t.Key(id)                   // "apple"
for id, k := range t.WithPrefix([]byte("app")) { ... } // byte order
for id, k := range t.PrefixesOf([]byte("applesauce")) { ... }
for id, k := range t.EqualFold([]byte("APPLE")) { ... }

data, _ := t.MarshalBinary()
t2, err := marisa.Load(data) // checks the whole structure, then uses data in place
```

### How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-marisa-dark.svg">
  <img src="docs/assets/diagram-marisa-light.svg" alt="Patricia trie for app, apple, apply and applesauce. Apple lookup highlighted. LOUDS groups in breadth-first order: 10 10 110 10 0 0. Storage root sentinel omitted." width="100%">
</picture>

- **Patricia trie in LOUDS order.** Nodes are numbered breadth first. One
  bit vector spells the tree: for each node, a 1 per child, then a 0. The
  children of node `v` start after the `v`th 0 (`select0`), the parent of
  `v` is found from its 1 (`select1`), and a key's ID is the rank of its
  node among the nodes where keys end (`rank1`). Chains of single-child
  nodes collapse into one edge.
- **Rank and select.** One `uint32` per 512-bit block (one cache line)
  counts the ones before it: 6.25% overhead. Select samples every 512th one
  and zero, searches the blocks between two samples, then finds the bit with
  popcounts and a broadword select inside a 64-bit word.
- **Nested tries.** An edge of one byte is stored as its label. A longer
  edge is stored whole as a key of a second trie of the same kind, read
  from leaf to root, so edges that share text share storage. That trie nests
  again; the last level keeps the strings in a **tail** where a string that
  ends another one is stored once. A link to the next level keeps its low 8
  bits in the label slot and the rest in a bit-packed vector.
- **Beyond the original design:**
  - the tail is compressed with an FSST symbol table (Boncz, Neumann, Leis,
    VLDB 2020), up to 254 symbols of 1–8 bytes, decoded on the fly during a
    match, while compressed strings still share suffixes;
  - the transition cache is weighted by how many keys, or how many links of
    the level above, pass through each node, and on nested levels it also
    holds the node's label or link, so a cached step reads one cache line;
  - children are in byte order, so a lookup stops at the first larger
    sibling and binary-searches wide nodes, and `WithPrefix` and `All`
    yield keys in byte order;
  - `Load` validates every vector, index, link and cache entry, so a trie it
    returns cannot panic or loop on damaged input (checked on truncations
    every few bytes and 3,000 random bit flips);
  - `EqualFold` walks both cases of each byte with pruning, linear in the
    key length.

### Size and speed

Apple M-series, Go 1.25, random lookups of every key
(`mise run compare -- FILE...`). "C++ port" is a line-by-line Go port of
marisa-trie 0.3.1 with its default settings, and vellum is the FST that
fastvuln used for the same job. All three answer every lookup the same.

| Key set | keys | text | this module | C++ port | vellum |
|---|---:|---:|---:|---:|---:|
| English words | 235,976 | 2.49 MB | 767 KB, 366 ns | 743 KB, 322 ns | 1.50 MB, 246 ns |
| Go module file paths | 65,579 | 4.91 MB | 460 KB, 1.31 µs | 491 KB, 1.08 µs | 633 KB, 0.79 µs |
| npm package names | 229,306 | 4.99 MB | 1.45 MB, 701 ns | 1.49 MB, 608 ns | 2.79 MB, 357 ns |

The numbers use `CacheDivisor: 128`; the default (256) is a little smaller
and slower. With `Levels: 1` the npm set takes 1.81 MB and looks up in
451 ns. More levels and a smaller cache save space; fewer levels and a
bigger cache save time.

### Command line

From a clone (the CLI is not released yet):

```sh
go install ./apps/cli/cmd/marisa
marisa build -o words.dic /usr/share/dict/words
echo apple | marisa lookup words.dic
marisa predict -n 5 words.dic <<< app
marisa dump words.dic | head
```

### Format and limits

The serialised form is little-endian on every host and 8-byte aligned
section by section, so `Load` uses the data in place on little-endian
machines and copies it on big-endian ones. It is not the C++ library's
format. A trie holds up to 2³² − 2 nodes per level and a tail of up to
4 GiB. `Trie` is immutable and safe for concurrent use.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-eliasfano-dark.svg">
  <img src="docs/assets/section-eliasfano-light.svg" alt="eliasfano" width="100%">
</picture>

## eliasfano

A static, non-decreasing sequence of `uint64` values in Elias-Fano form
(Elias 1974, Fano 1971): about 2 + log₂(max/n) bits per value, against 64
for a plain slice. Use it for sorted offsets, row ends, posting lists, or any
monotone column you would otherwise store as `[]uint64`.

```go
import "github.com/NSXBet/fbr-collections/pkg/eliasfano"

s, _ := eliasfano.New([]uint64{3, 3, 9, 40, 1 << 40}) // must not decrease
s.Get(2)                // 9
s.NextGEQ(10)           // 3, 40, true: first value at or above 10
s.PrevLEQ(10)           // 2, 9, true: last value at or below 10
s.Rank(40)              // 3 values below 40
s.Contains(41)          // false
for i, v := range s.All() { ... }

b, _ := s.MarshalBinary()
s, err := eliasfano.Load(b) // checks the structure; broken structure is an error
```

### How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-eliasfano-dark.svg">
  <img src="docs/assets/diagram-eliasfano-light.svg" alt="README sequence 3, 3, 9, 40, 1 &lt;&lt; 40 splits into 37-bit lows and highs 0, 0, 0, 0, 8. Unary high bits: 11110000000010; bit positions increase left to right." width="100%">
</picture>

Each value splits into its low `l = ⌊log₂(max/n)⌋` bits and the rest. The low
parts sit packed, `l` bits each. The high parts go in unary into a bit
vector: value `i` sets bit `i + (v >> l)`. That vector holds `n` ones and
about `max >> l ≤ 2n` zeros, so it costs about 2 bits per value.

`Get(i)` finds the `i`-th one (select₁), and its position minus `i` is the
high part. `NextGEQ(x)` finds where the bucket `x >> l` starts (select₀) and
scans that bucket only. Both selects start from a sample every 256 ones or
zeros, then count bits a word at a time.

### Size and speed

One million random values below 2³⁶ on an Apple M4 Pro, Go 1.25
(`go test -bench . ./pkg/eliasfano`; size from `MarshalBinary`):

| | |
|---|---:|
| Size | 18.05 bits per value, 2.26 MB (`[]uint64`: 64 bits, 8 MB) |
| `Get` | 35 ns |
| `NextGEQ` | 44 ns |
| `All`, whole sequence | 3.7 ms (3.7 ns per value) |

At 100,000 values below 2³² the test suite measures 17.3 bits per value; the
bound is 2 + log₂(2³²/10⁵) ≈ 17.4.

### Format and limits

The encoding is little-endian: a header (magic, count, high-bit length, low
width) and the two arrays of 64-bit words. `Load` copies the words, rebuilds
the select samples and checks the sizes, the bit counts, the padding and
that values never decrease, so a sequence it returns never panics. There is
no checksum: damage that keeps the structure valid, such as a flipped low
bit, changes values silently, so check the bytes' integrity first when that
matters. `Seq` is immutable and safe for concurrent use.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-development-dark.svg">
  <img src="docs/assets/section-development-light.svg" alt="Development" width="100%">
</picture>

## Development

Turborepo runs the tasks of every Go module in `go.work` (`pkg/*`,
`apps/*`); each module's `turbo.json` says how.

```sh
mise run install   # bun install: turbo
mise run ci        # lint, test and build every module and app, through turbo
mise run docs      # the docs site (apps/docs) with live reload
mise run fuzz      # FuzzNew and FuzzLoad of pkg/eliasfano
mise run compare -- /usr/share/dict/words
```

`apps/docs` is a Vite + React site that explains the structures in stepped
figures. They are drawn from `pkg/marisa/testdata/explain.json`, a dump of a
real trie that `go test -run TestExplain` keeps in step with the code; run it
with `-update` after changing the layout.

`apps/bench` depends on the C++ port (this repository's history at
`06c70ce`) and on vellum; it is not part of CI.

### Releases

Each module under `pkg/` is versioned on its own, with tags such as
`pkg/marisa/v0.1.0`. [release-please](https://github.com/googleapis/release-please)
reads the Conventional Commits on `main` and keeps one release PR open: for
each module with user-facing changes, its `CHANGELOG.md` and next version.
Merging that PR tags each module and writes its GitHub Release; the Go proxy
picks the tags up.

A squash merge makes the PR title the commit, so CI checks that the title
follows Conventional Commits too (`feat(marisa): …`, `fix(eliasfano): …`). While a
module is below 1.0, a breaking change (`!`) bumps the minor version.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

## License

MIT. See [LICENSE](LICENSE).
