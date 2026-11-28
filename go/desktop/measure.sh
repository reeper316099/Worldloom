#!/bin/sh
# Phase 4 measurements: build with no Node on PATH, then launch the app hidden 5 times (smoke mode) and record
# time-to-first-API-response and memory (app process + its WebKit content process).
set -e
cd "$(dirname "$0")"
NOGO_PATH="$(dirname "$(command -v go)"):$(dirname "$(command -v wails)"):/usr/bin:/bin:/usr/sbin:/sbin"
echo "node on build PATH: $(PATH="$NOGO_PATH" command -v node || echo none)"
START=$(date +%s)
PATH="$NOGO_PATH" wails build -clean -trimpath > /tmp/wl-measure-build.log 2>&1 || { tail -20 /tmp/wl-measure-build.log; exit 1; }
echo "wails build (clean, no Node): $(( $(date +%s) - START ))s"
xattr -cr build/bin/Worldloom.app 2>/dev/null || true
du -sk build/bin/Worldloom.app | awk '{printf "app bundle: %.1f MB\n", $1/1024}'
(cd build/bin && ditto -c -k --keepParent Worldloom.app /tmp/wl-app.zip && ls -l /tmp/wl-app.zip | awk '{printf "zipped: %.1f MB\n", $5/1048576}')
APP=build/bin/Worldloom.app/Contents/MacOS/Worldloom
for i in 1 2 3 4 5; do
  TMP=$(mktemp -d)
  T0=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
  WORLDLOOM_SMOKE_HOLD=1 WORLDLOOM_DATA_DIR="$TMP/data" WORLDLOOM_SMOKE_FILE="$TMP/smoke.json" "$APP" > /dev/null 2>&1 &
  PID=$!
  while [ ! -s "$TMP/smoke.json" ]; do perl -e 'select(undef,undef,undef,0.02)'; done
  T1=$(perl -MTime::HiRes=time -e 'printf "%.3f", time')
  RSS_APP=$(ps -o rss= -p $PID 2>/dev/null || echo 0)
  WC=$(pgrep -n -f com.apple.WebKit.WebContent || echo "")
  RSS_WC=$( [ -n "$WC" ] && ps -o rss= -p $WC || echo 0)
  kill $PID 2>/dev/null || true
  wait $PID 2>/dev/null || true
  echo "run $i: ready $(echo "$T1 - $T0" | bc) s, app RSS $((RSS_APP/1024)) MB, webview RSS $((RSS_WC/1024)) MB"
  rm -rf "$TMP"
done
