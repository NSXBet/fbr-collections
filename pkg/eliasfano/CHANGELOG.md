# Changelog

## 0.1.0 (2026-12-19)

First release of `github.com/NSXBet/fbr-collections/pkg/eliasfano`.

### Features

* A static, non-decreasing sequence of `uint64` values in Elias-Fano form: `New`, `Len`, `Get`, `Pair`, `NextGEQ`, `PrevLEQ`, `Rank`, `Contains` and `All` ([af633b8](https://github.com/NSXBet/fbr-collections/commit/af633b80e48419f6574e2dc5984581af3f8259ed), [507fdf3](https://github.com/NSXBet/fbr-collections/commit/507fdf3643bd187c6c8757c6071dc7d0326da0cc)).
* Serialisation with `MarshalBinary`, `AppendBinary` and `WriteTo`; `Load` checks the structure and returns `ErrFormat` for broken input.

### Bug Fixes

* Compute low-bit offsets in `uint64`, so 32-bit platforms handle long sequences ([00fcc25](https://github.com/NSXBet/fbr-collections/commit/00fcc2501e05ba691b11618be30097c78fc52c85)).
