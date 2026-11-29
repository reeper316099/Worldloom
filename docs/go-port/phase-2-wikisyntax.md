# Phase 2: wiki syntax engine

**Status:** done. `go/internal/wikisyntax` covers everything `packages/wikisyntax` does:

- `[[links]]` in all forms (label, section, `type:` disambiguation).
- `{{src:}}` citations and `{{claim:}}…{{/claim}}` markers.
- `{{toc}}`, `{{infobox}}` and `{{embed:}}`.
- Directive blocks: `:::spoiler`, `:::continuity`, `:::dm`, `::::diff`, `:::callout`.
- GitHub-flavoured Markdown, including tables, task lists, strikethrough and footnotes.
- Heading anchors, spoiler redaction for search indexing, the cheap claim scanner, and link extraction and rewriting.

The Markdown parser is [goldmark](https://github.com/yuin/goldmark), extended with inline parsers for `[[` and `{{` and a tree transform for claims and block macros. Directive blocks are handled by a small line scanner that skips fenced code. Output is sanitized with [bluemonday](https://github.com/microcosm-cc/bluemonday), and raw HTML in Markdown is dropped completely, as before.

## Compatibility with the TypeScript renderer
`parity_test.go` renders every page of both starter worlds twice, once with all continuities visible and once as Web Novel + player view, giving 136 renders. Each is checked against the TypeScript renderer's output for:
- visible text
- headings and their anchor ids
- the links found in visible content
- claims (kind, text, cited)
- the keys of withheld spoiler blocks
- the redacted source used for reader search

**All 136 match.** Spoiler keys matching matters most, because per-item "reveal this" choices are saved under those keys and have to keep working after the switch.

Two edge cases now behave slightly better than in the TS version:
- A spoiler nested directly inside a continuity block with the same fence length (`:::` inside `:::`) works. The TS parser needed `::::` on the outer block.
- `{{src: <html>}}` is ignored instead of half-parsed.

The XSS tests carry over: script tags, event handlers, `javascript:` links in any case, and iframes and SVG all render inert.

## Speed (same inputs, ns per operation, lower is better)
| Operation | TypeScript | Go | Go vs TS |
| --- | ---: | ---: | --- |
| Render a rich page (`Kael Marrow`: diff, continuity, spoiler, claims, citations) | 605,125 | 132,442 | **4.6× faster** |
| Render a typical page (perf world page) | 312,594 | 48,330 | **6.5× faster** |
| Redact spoilers for the search index | 290,980 | 2,734 | **106× faster** |
| Extract links | 1,919 | 631 | **3.0× faster** |
| Rewrite links (rename) | 1,985 | 932 | **2.1× faster** |
| This package's unit tests | 1,353 ms | 995 ms | 1.4× faster |

Redaction is much faster because the TS version runs a full Markdown parse to find directive blocks, while Go uses a line scanner. Redaction runs for every visible page whenever the reader-mode search index is built, so this is the main reason the reader index should build much faster in Phase 3.

The first Go link extractor was 3× **slower** than the TS one. Go's regex engine is safe but slower than V8's, and the code-masking step copied the string once per code span. A hand-written scanner fixed both.

## Size
| | TypeScript | Go |
| --- | ---: | ---: |
| Markdown stack | unified/remark/rehype/micromark: 82 packages, 6.7 MB on disk | goldmark + bluemonday, compiled in |
| A program that renders wiki Markdown | Node (212 MB) + 6.7 MB of packages | **3.4 MB single binary** |
| Source lines (excluding tests) | 434 | 1,131 |

## Raw data
[data/phase2-ts-bench.jsonl](data/phase2-ts-bench.jsonl), [data/phase2-go-bench.txt](data/phase2-go-bench.txt), [data/phase2-tests.txt](data/phase2-tests.txt). Regenerate the fixture with `npx tsx go/bench/gen-wikisyntax-fixture.ts`. Re-run the benchmarks with `go/bench/run-phase2.sh`.

> The TypeScript side of these benchmarks was removed in Phase 6; check out the `ts-final` tag to re-run it.
