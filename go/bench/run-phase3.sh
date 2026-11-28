#!/bin/sh
# Phase 3: run the HTTP benchmark against the Go server (3 runs) and the TS-vs-Go parity harness.
# Needs bin/ts-server.mjs for parity (see docs/go-port/phase-0-baseline.md for how it is bundled).
set -e
cd "$(dirname "$0")/.."
go build -o bin/worldloom-server ./cmd/worldloom-server
go build -o bin/wlbench ./cmd/wlbench
go build -o bin/wlparity ./cmd/wlparity
for i in 1 2 3; do ./bin/wlbench -target go -bin bin/worldloom-server -repo .. -out ../docs/go-port/data/go-server-$i.json > /dev/null; done
./bin/wlparity -out ../docs/go-port/data/phase3-parity.json -show 0
go test -count=1 ./internal/server -v 2>&1 | grep -E '^(--- |ok|FAIL)|perf_test' > ../docs/go-port/data/phase3-tests.txt
