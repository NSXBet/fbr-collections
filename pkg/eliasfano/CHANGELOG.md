# Changelog

## 0.1.0 (2026-12-19)

First release of `github.com/NSXBet/fbr-collections/pkg/eliasfano`.

### Features

* A static, non-decreasing sequence of `uint64` values in Elias-Fano form: `New`, `Len`, `Get`, `Pair`, `NextGEQ`, `PrevLEQ`, `Rank`, `Contains` and `All` ([8160e8d](https://github.com/NSXBet/fbr-collections/commit/8160e8da1dbe288e26d3d00694c66dbac24aaee8), [f750649](https://github.com/NSXBet/fbr-collections/commit/f7506493e34b25351b2ae10e915ca2b0f9e1e385)).
* Serialisation with `MarshalBinary`, `AppendBinary` and `WriteTo`; `Load` checks the structure and returns `ErrFormat` for broken input.

### Bug Fixes

* Compute low-bit offsets in `uint64`, so 32-bit platforms handle long sequences ([7bced42](https://github.com/NSXBet/fbr-collections/commit/7bced42f54a62d2d286cfadf7317910dfd478bcc)).
