# Changelog

## [0.1.3](https://github.com/NSXBet/fbr-collections/compare/pkg/marisa/v0.1.2...pkg/marisa/v0.1.3) (2026-12-19)


### Bug Fixes

* **marisa:** refuse padding bits after a whole last word and an upward mark with no cache ([#5](https://github.com/NSXBet/fbr-collections/issues/5)) ([58959a0](https://github.com/NSXBet/fbr-collections/commit/58959a0ba58a2c4872327e67c14cef27bfd0ade2))

## [0.1.2](https://github.com/NSXBet/fbr-collections/compare/pkg/marisa/v0.1.1...pkg/marisa/v0.1.2) (2026-12-19)


### Performance

* **marisa:** read each level-0 link once while checking a trie ([#3](https://github.com/NSXBet/fbr-collections/issues/3)) ([8edc712](https://github.com/NSXBet/fbr-collections/commit/8edc712c149c623052e6d7238a26083622c30adb))

## [0.1.1](https://github.com/NSXBet/fbr-collections/compare/pkg/marisa/v0.1.0...pkg/marisa/v0.1.1) (2026-12-19)


### Bug Fixes

* **marisa:** reject tries whose siblings, cache or tail edges break lookups ([#1](https://github.com/NSXBet/fbr-collections/issues/1)) ([23e77d6](https://github.com/NSXBet/fbr-collections/commit/23e77d68cf055be6e8a3c797d75ca2253433bab3))

## 0.1.0 (2026-12-19)

First release of `github.com/NSXBet/fbr-collections/pkg/marisa`.

### Features

* A static string dictionary as a MARISA trie, written from the published design: `Build` and `BuildStrings` map each key of a fixed set to an ID in `[0, n)`.
* Queries: `Lookup`, `LookupString`, `Key` and `AppendKey`, `PrefixesOf`, `WithPrefix`, `All`, and ASCII-case-insensitive `EqualFold`.
* Serialisation with `MarshalBinary`, `AppendBinary` and `WriteTo`; `Load` checks the whole structure, then uses the bytes in place, so a memory-mapped file is ready at once.
