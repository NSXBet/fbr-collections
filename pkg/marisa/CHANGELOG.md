# Changelog

## 0.1.0 (2026-12-19)

First release of `github.com/NSXBet/fbr-collections/pkg/marisa`.

### Features

* A static string dictionary as a MARISA trie, written from the published design: `Build` and `BuildStrings` map each key of a fixed set to an ID in `[0, n)`.
* Queries: `Lookup`, `LookupString`, `Key` and `AppendKey`, `PrefixesOf`, `WithPrefix`, `All`, and ASCII-case-insensitive `EqualFold`.
* Serialisation with `MarshalBinary`, `AppendBinary` and `WriteTo`; `Load` checks the whole structure, then uses the bytes in place, so a memory-mapped file is ready at once.
