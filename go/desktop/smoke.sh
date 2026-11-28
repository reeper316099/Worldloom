#!/bin/sh
# Launches the built desktop app hidden on a throwaway data folder and checks that the page reached the
# API through the in-process handler. Never shows a window.
set -e
cd "$(dirname "$0")"
APP="build/bin/Worldloom.app/Contents/MacOS/Worldloom"
[ -x "$APP" ] || APP="build/bin/Worldloom"
TMP=$(mktemp -d)
WORLDLOOM_DATA_DIR="$TMP/data" WORLDLOOM_SMOKE_FILE="$TMP/smoke.json" "$APP" > "$TMP/app.log" 2>&1 &
PID=$!
i=0
while [ ! -s "$TMP/smoke.json" ] && [ $i -lt 60 ]; do sleep 0.5; i=$((i+1)); done
kill $PID 2>/dev/null || true
if [ ! -s "$TMP/smoke.json" ]; then echo "smoke: no report"; cat "$TMP/app.log"; exit 1; fi
cat "$TMP/smoke.json"; echo
grep -q '"starters":\["gloamreach-campaign","the-ashen-ascent"\]' "$TMP/smoke.json" && grep -q '"transport":"wails"' "$TMP/smoke.json" && echo "smoke: OK"
rm -rf "$TMP"
