# Changelog

## 0.1.0 (2026-12-19)

First release of `github.com/NSXBet/fbr-collections/pkg/eliasfano`.

### Features

* A static, non-decreasing sequence of `uint64` values in Elias-Fano form: `New`, `Len`, `Get`, `Pair`, `NextGEQ`, `PrevLEQ`, `Rank`, `Contains` and `All` ([129d089](https://github.com/NSXBet/fbr-collections/commit/129d0898b275003e9e0e79a0c3f41aff0209815c), [49de620](https://github.com/NSXBet/fbr-collections/commit/49de6206e7cd93c8f8599b4de3a3647bc64cc9a5)).
* Serialisation with `MarshalBinary`, `AppendBinary` and `WriteTo`; `Load` checks the structure and returns `ErrFormat` for broken input.

### Bug Fixes

* Compute low-bit offsets in `uint64`, so 32-bit platforms handle long sequences ([fa5d934](https://github.com/NSXBet/fbr-collections/commit/fa5d93429da099dac0ab8ce8c5802579fbdc41a6)).
