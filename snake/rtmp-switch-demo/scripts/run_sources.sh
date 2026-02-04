#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="$ROOT_DIR/.run"
mkdir -p "$RUN_DIR"

FFMPEG_BIN="${FFMPEG_BIN:-ffmpeg}"

start_source() {
  local name="$1"
  local video_src="$2"
  local freq="$3"
  local url="$4"

  "$FFMPEG_BIN" -hide_banner -loglevel info -re \
    -f lavfi -i "$video_src" \
    -f lavfi -i "sine=frequency=${freq}:sample_rate=48000" \
    -shortest \
    -c:v libx264 -preset veryfast -tune zerolatency -pix_fmt yuv420p \
    -g 60 -keyint_min 60 -b:v 2500k -maxrate 2500k -bufsize 5000k \
    -c:a aac -b:a 128k -ar 48000 \
    -f flv "$url" \
    >"$RUN_DIR/${name}.log" 2>&1 &

  echo $! > "$RUN_DIR/${name}.pid"
  echo "Started $name (pid $(cat "$RUN_DIR/${name}.pid")) -> $url"
}

start_source "src1" "testsrc2=size=1280x720:rate=30" 440 "rtmp://localhost/live/src1"
start_source "src2" "smptebars=size=1280x720:rate=30" 880 "rtmp://localhost/live/src2"
