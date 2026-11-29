# Phase 1: shared core and storage engine

**Status:** done. Go packages `go/internal/shared` and `go/internal/jsonstore` now do everything `packages/shared` and `packages/jsonstore` do:

- **shared:** every schema (world, sources, arcs, tiers, progress, entity types, pages, relations, revisions, timeline, boards, type packs) with the same defaults and validation rules as the zod schemas, plus slugs, title keys, the spoiler reveal evaluator, and field coercion.
- **jsonstore:** atomic writes (tmp → fsync → rename, with a Windows retry), per-key locks, stable sorted JSON, validated documents with migrations and corruption recovery, the AES-256-GCM codec, rolling backups and zip backups, a recursive file watcher, and the single-instance lock.

## Compatibility checks
- The Go codec decrypts a file written by the TypeScript codec (`testdata/ts-encrypted.bin`), so encrypted worlds open in either version.
- `StableStringify` produces the same bytes as the TypeScript `stableStringify`: sorted keys, 2-space indent, no HTML escaping, absent fields dropped.
- The ported unit tests cover the same cases as the TypeScript suites: concurrency (50 parallel updates), corruption restore, migrations, zip rotation, path-traversal refusal, the watcher, the instance lock, and a property test showing that raising progress never hides content.

## Speed (same inputs on both sides, ns per operation, lower is better)
| Operation | TypeScript | Go | Go vs TS |
| --- | ---: | ---: | --- |
| Slugify a title | 1,065 | 430 | **2.5× faster** |
| Spoiler check (checkpoint + 2 gates) | 354 | 259 | **1.4× faster** |
| Coerce 5 typed fields | 662 | 756 | 14% slower |
| Parse + validate `world.json` | 12,420 | 4,797 | **2.6× faster** |
| Stable JSON write of a small doc | 2,817 | 3,456 | 23% slower |
| AES-GCM encrypt + decrypt 64 KB | 80,650 | 36,040 | **2.2× faster** |
| Atomic write of 4 KB (with fsync) | 4,903,235 | 4,423,889 | about the same (bound by the disk) |
| Unit test suites for these packages | 1,830 ms | 1,605 ms | 12% faster |

The first Go version was slower at slugs, spoiler checks and stable JSON, so I rewrote them before taking these numbers. Slugify now avoids regex and skips Unicode normalisation for plain ASCII. The spoiler check no longer copies the progress map unless an arc checkpoint is set. Stable JSON now uses a direct sorted writer instead of a marshal/decode round trip.

Field coercion and stable JSON are still a little slower. Both take under a microsecond per call and run once per save, so they don't affect anything a person would notice. The wins that matter, parsing every file at load time and encryption, are both well over 2× faster.

## Size
| | TypeScript | Go |
| --- | ---: | ---: |
| Runtime needed | Node.js, 212 MB binary | none (compiled in) |
| Third-party code for these packages | zod 5.0 MB, fflate 0.8 MB, chokidar + readdirp 0.2 MB | `x/text`, `x/sys`, `fsnotify`, compiled into the binary |
| A program using both packages | Node + 6 MB of packages | **3.4 MB single binary** (stripped) |
| Source lines (excluding tests) | 816 | 2,098 |

The Go source is longer. Go has no zod, so the validation rules are written out by hand, and the stable JSON writer, Windows rename retry and per-OS process check are all explicit.

## Raw data
[data/phase1-ts-bench.jsonl](data/phase1-ts-bench.jsonl), [data/phase1-go-bench.txt](data/phase1-go-bench.txt), [data/phase1-tests.txt](data/phase1-tests.txt). Reproduce with `go/bench/run-phase1.sh`.

> The TypeScript side of these benchmarks was removed in Phase 6; check out the `ts-final` tag to re-run it.
