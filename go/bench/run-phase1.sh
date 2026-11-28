#!/bin/sh
# Runs the Phase 1 micro-benchmarks for both implementations and the two unit-test suites.
set -e
cd "$(dirname "$0")/../.."
OUT=docs/go-port/data
mkdir -p $OUT
npx tsx go/bench/phase1.bench.ts > $OUT/phase1-ts-bench.jsonl
(cd go && go test ./internal/shared ./internal/jsonstore -run '^$' -bench . -benchtime 1500ms -benchmem) > $OUT/phase1-go-bench.txt
s=$(date +%s%N 2>/dev/null || python3 -c 'import time;print(int(time.time()*1e9))')
npx vitest run packages/shared packages/jsonstore > /dev/null 2>&1
e=$(python3 -c 'import time;print(int(time.time()*1e9))')
echo "ts_tests_ms $(( (e - s) / 1000000 ))" > $OUT/phase1-tests.txt
(cd go && go clean -testcache)
s=$(python3 -c 'import time;print(int(time.time()*1e9))')
(cd go && go test ./internal/shared ./internal/jsonstore > /dev/null)
e=$(python3 -c 'import time;print(int(time.time()*1e9))')
echo "go_tests_ms $(( (e - s) / 1000000 ))" >> $OUT/phase1-tests.txt
echo done
