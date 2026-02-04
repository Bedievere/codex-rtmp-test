#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="$ROOT_DIR/.run/fanout"

if [[ ! -d "$RUN_DIR" ]]; then
  echo "No fanout run directory found."
  exit 0
fi

for pidfile in "$RUN_DIR"/consumer*.pid "$RUN_DIR"/hub.pid "$RUN_DIR"/watchdog.pid; do
  [[ -e "$pidfile" ]] || continue
  pid=$(cat "$pidfile")
  if kill -0 "$pid" >/dev/null 2>&1; then
    kill "$pid" || true
    echo "Stopped process $pid"
  fi
  rm -f "$pidfile"
done

rm -f "$RUN_DIR"/*.ts
echo "Fanout stopped."
