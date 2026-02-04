#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="$ROOT_DIR/.run"

if [[ ! -d "$RUN_DIR" ]]; then
  echo "No run directory found."
  exit 0
fi

for pidfile in "$RUN_DIR"/src*.pid; do
  [[ -e "$pidfile" ]] || continue
  pid=$(cat "$pidfile")
  if kill -0 "$pid" >/dev/null 2>&1; then
    kill "$pid" || true
    echo "Stopped process $pid"
  fi
  rm -f "$pidfile"
done
