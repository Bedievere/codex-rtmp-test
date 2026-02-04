#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ASSETS_DIR="$ROOT_DIR/assets"
mkdir -p "$ASSETS_DIR"

FFMPEG_BIN="${FFMPEG_BIN:-ffmpeg}"

make_clip() {
  local name="$1"
  local video_src="$2"
  local freq="$3"

  "$FFMPEG_BIN" -hide_banner -y \
    -f lavfi -i "$video_src" \
    -f lavfi -i "sine=frequency=${freq}:sample_rate=48000" \
    -t 12 \
    -shortest \
    -c:v libx264 -pix_fmt yuv420p -preset veryfast \
    -c:a aac -b:a 128k \
    "$ASSETS_DIR/$name"
}

make_clip "loop1.mp4" "testsrc2=size=1280x720:rate=30" 440
make_clip "loop2.mp4" "smptebars=size=1280x720:rate=30" 880

echo "Generated assets in $ASSETS_DIR"
