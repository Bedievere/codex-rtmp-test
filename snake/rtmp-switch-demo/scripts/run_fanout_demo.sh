#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="$ROOT_DIR/.run/fanout"
CONFIG_PATH="$ROOT_DIR/config/sources.json"
FFMPEG_BIN="${FFMPEG_BIN:-ffmpeg}"

mkdir -p "$RUN_DIR"

SRC_URL="$(
  python3 - "$CONFIG_PATH" <<'PY'
import json
import sys

config_path = sys.argv[1]
with open(config_path, "r", encoding="utf-8") as f:
    data = json.load(f)

for item in data:
    if item.get("name") == "src1":
        url = item.get("url")
        if not url:
            raise SystemExit("src1 url is empty")
        print(url)
        raise SystemExit(0)

raise SystemExit("src1 not found in sources.json")
PY
)"

FIFO1="$RUN_DIR/src1.fifo1.ts"
FIFO2="$RUN_DIR/src1.fifo2.ts"

rm -f "$FIFO1" "$FIFO2"
mkfifo "$FIFO1" "$FIFO2"

start_consumer() {
  local name="$1"
  local fifo="$2"
  local out_url="$3"

  "$FFMPEG_BIN" -hide_banner -loglevel info \
    -thread_queue_size 1024 -fflags +genpts -i "$fifo" \
    -c:v libx264 -preset veryfast -tune zerolatency \
    -g 60 -keyint_min 60 -b:v 3000k -maxrate 3000k -bufsize 6000k \
    -c:a aac -b:a 128k -ar 48000 \
    -f flv "$out_url" \
    >"$RUN_DIR/${name}.log" 2>&1 &

  echo $! > "$RUN_DIR/${name}.pid"
  echo "Started ${name} (pid $(cat "$RUN_DIR/${name}.pid")) -> $out_url"
}

start_consumer "consumer1" "$FIFO1" "rtmp://localhost/live/fanout1"
start_consumer "consumer2" "$FIFO2" "rtmp://localhost/live/fanout2"

sleep 1

"$FFMPEG_BIN" -hide_banner -loglevel info \
  -i "$SRC_URL" -map 0:v -map 0:a -c copy \
  -f tee "[f=mpegts]$FIFO1|[f=mpegts]$FIFO2" \
  >"$RUN_DIR/hub.log" 2>&1 &

echo $! > "$RUN_DIR/hub.pid"
echo "Started hub (pid $(cat "$RUN_DIR/hub.pid")) -> $SRC_URL"

echo "Fanout running."
echo "Outputs: rtmp://localhost/live/fanout1 , rtmp://localhost/live/fanout2"
