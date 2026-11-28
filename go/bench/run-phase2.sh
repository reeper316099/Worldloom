#!/bin/sh
set -e
cd "$(dirname "$0")/../.."
OUT=docs/go-port/data
npx tsx go/bench/phase2.bench.ts > $OUT/phase2-ts-bench.jsonl
(cd go && go test ./internal/wikisyntax -run '^$' -bench . -benchtime 1500ms -benchmem) > $OUT/phase2-go-bench.txt
s=$(python3 -c 'import time;print(int(time.time()*1e9))'); npx vitest run packages/wikisyntax > /dev/null 2>&1; e=$(python3 -c 'import time;print(int(time.time()*1e9))')
echo "ts_tests_ms $(( (e - s) / 1000000 ))" > $OUT/phase2-tests.txt
(cd go && go clean -testcache)
s=$(python3 -c 'import time;print(int(time.time()*1e9))'); (cd go && go test ./internal/wikisyntax > /dev/null); e=$(python3 -c 'import time;print(int(time.time()*1e9))')
echo "go_tests_ms $(( (e - s) / 1000000 ))" >> $OUT/phase2-tests.txt
echo done
