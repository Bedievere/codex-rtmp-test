#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUN_DIR="$ROOT_DIR/.run/fanout"
CONFIG_PATH="$ROOT_DIR/config/sources.json"
FFMPEG_BIN="${FFMPEG_BIN:-ffmpeg}"
FANOUT_ZMQ_VIDEO="${FANOUT_ZMQ_VIDEO:-tcp://127.0.0.1:5565}"
FANOUT_ZMQ_AUDIO="${FANOUT_ZMQ_AUDIO:-tcp://127.0.0.1:5566}"
FANOUT_FALLBACK_TEXT="${FANOUT_FALLBACK_TEXT:-SIGNAL LOST}"
FANOUT_CHECK_INTERVAL="${FANOUT_CHECK_INTERVAL:-2}"
FANOUT_FAILS="${FANOUT_FAILS:-3}"
FANOUT_SUCCESSES="${FANOUT_SUCCESSES:-3}"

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

escape_filter_value() {
  printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/:/\\\\:/g'
}

FONTFILE="${FANOUT_FONTFILE:-}"
if [[ -z "$FONTFILE" ]]; then
  if [[ -f "/System/Library/Fonts/Supplemental/Arial.ttf" ]]; then
    FONTFILE="/System/Library/Fonts/Supplemental/Arial.ttf"
  elif [[ -f "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf" ]]; then
    FONTFILE="/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
  fi
fi

FALLBACK_TEXT_SAFE="${FANOUT_FALLBACK_TEXT//:/ }"
FALLBACK_TEXT_SAFE="${FALLBACK_TEXT_SAFE//\'/ }"

if [[ -n "$FONTFILE" ]]; then
  FALLBACK_VIDEO="color=c=black:s=1280x720:r=30,format=yuv420p,drawtext=fontfile=${FONTFILE}:text='${FALLBACK_TEXT_SAFE}':fontcolor=white:fontsize=48:x=(w-text_w)/2:y=(h-text_h)/2"
else
  FALLBACK_VIDEO="color=c=black:s=1280x720:r=30,format=yuv420p"
fi

ZMQ_VIDEO_ESC="$(escape_filter_value "$FANOUT_ZMQ_VIDEO")"
ZMQ_AUDIO_ESC="$(escape_filter_value "$FANOUT_ZMQ_AUDIO")"

FILTER_COMPLEX_BASE="[2:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2,format=yuv420p,setsar=1,setpts=PTS-STARTPTS[v1];"
FILTER_COMPLEX_BASE+="[2:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asetpts=PTS-STARTPTS[a1];"
FILTER_COMPLEX_BASE+="[0:v]format=yuv420p,setsar=1,setpts=PTS-STARTPTS[v0];"
FILTER_COMPLEX_BASE+="[1:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asetpts=PTS-STARTPTS[a0];"
FILTER_COMPLEX_BASE+="[v0][v1]streamselect@vs=inputs=2:map=%MAP%[vsel];"
FILTER_COMPLEX_BASE+="[a0][a1]astreamselect@as=inputs=2:map=%MAP%[asel];"
FILTER_COMPLEX_BASE+="[vsel]zmq=bind_address=${ZMQ_VIDEO_ESC}[vout];"
FILTER_COMPLEX_BASE+="[asel]azmq=bind_address=${ZMQ_AUDIO_ESC}[aout]"

cat > "$RUN_DIR/consumer_runner.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
FFMPEG_BIN="$FFMPEG_BIN"
FIFO1="$FIFO1"
FIFO2="$FIFO2"

"\$FFMPEG_BIN" -hide_banner -loglevel info \\
  -thread_queue_size 1024 -fflags +genpts -i "\$FIFO1" \\
  -c:v libx264 -preset veryfast -tune zerolatency \\
  -g 60 -keyint_min 60 -b:v 3000k -maxrate 3000k -bufsize 6000k \\
  -c:a aac -b:a 128k -ar 48000 \\
  -f flv "rtmp://localhost/live/fanout1" \\
  >"$RUN_DIR/consumer1.log" 2>&1 &
echo \$! > "$RUN_DIR/consumer1.pid"

"\$FFMPEG_BIN" -hide_banner -loglevel info \\
  -thread_queue_size 1024 -fflags +genpts -i "\$FIFO2" \\
  -c:v libx264 -preset veryfast -tune zerolatency \\
  -g 60 -keyint_min 60 -b:v 3000k -maxrate 3000k -bufsize 6000k \\
  -c:a aac -b:a 128k -ar 48000 \\
  -f flv "rtmp://localhost/live/fanout2" \\
  >"$RUN_DIR/consumer2.log" 2>&1 &
echo \$! > "$RUN_DIR/consumer2.pid"
EOF

chmod +x "$RUN_DIR/consumer_runner.sh"

sleep 1

FALLBACK_VIDEO_ESC=$(printf '%q' "$FALLBACK_VIDEO")
FILTER_COMPLEX_FALLBACK="${FILTER_COMPLEX_BASE//%MAP%/0}"
FILTER_COMPLEX_MAIN="${FILTER_COMPLEX_BASE//%MAP%/1}"
FILTER_COMPLEX_FALLBACK_ESC=$(printf '%q' "$FILTER_COMPLEX_FALLBACK")
FILTER_COMPLEX_MAIN_ESC=$(printf '%q' "$FILTER_COMPLEX_MAIN")

cat > "$RUN_DIR/hub_main.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
FFMPEG_BIN="$FFMPEG_BIN"
SRC_URL="$SRC_URL"
FIFO1="$FIFO1"
FIFO2="$FIFO2"
FALLBACK_VIDEO=$FALLBACK_VIDEO_ESC
FILTER_COMPLEX=$FILTER_COMPLEX_MAIN_ESC

"\$FFMPEG_BIN" -hide_banner -loglevel info \\
  -f lavfi -i "\$FALLBACK_VIDEO" \\
  -f lavfi -i "anullsrc=channel_layout=stereo:sample_rate=48000" \\
  -thread_queue_size 1024 -i "\$SRC_URL" \\
  -filter_complex "\$FILTER_COMPLEX" \\
  -map "[vout]" -map "[aout]" \\
  -c:v libx264 -preset veryfast -tune zerolatency \\
  -g 60 -keyint_min 60 -b:v 3000k -maxrate 3000k -bufsize 6000k \\
  -c:a aac -b:a 128k -ar 48000 \\
  -f tee "[f=mpegts]\$FIFO1|[f=mpegts]\$FIFO2" \\
  >"$RUN_DIR/hub.log" 2>&1 &

echo \$! > "$RUN_DIR/hub.pid"
EOF

cat > "$RUN_DIR/hub_fallback.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
FFMPEG_BIN="$FFMPEG_BIN"
FIFO1="$FIFO1"
FIFO2="$FIFO2"
FALLBACK_VIDEO=$FALLBACK_VIDEO_ESC

"\$FFMPEG_BIN" -hide_banner -loglevel info \\
  -f lavfi -i "\$FALLBACK_VIDEO" \\
  -f lavfi -i "anullsrc=channel_layout=stereo:sample_rate=48000" \\
  -map 0:v -map 1:a \\
  -c:v libx264 -preset veryfast -tune zerolatency \\
  -g 60 -keyint_min 60 -b:v 3000k -maxrate 3000k -bufsize 6000k \\
  -c:a aac -b:a 128k -ar 48000 \\
  -f tee "[f=mpegts]\$FIFO1|[f=mpegts]\$FIFO2" \\
  >"$RUN_DIR/hub.log" 2>&1 &

echo \$! > "$RUN_DIR/hub.pid"
EOF

chmod +x "$RUN_DIR/hub_main.sh" "$RUN_DIR/hub_fallback.sh"

cat > "$RUN_DIR/restart_all.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
MODE="\${1:-main}"
pkill -f "$FIFO1" || true
pkill -f "$FIFO2" || true
for pidfile in "$RUN_DIR"/consumer*.pid "$RUN_DIR"/hub.pid; do
  [[ -e "\$pidfile" ]] || continue
  pid=\$(cat "\$pidfile")
  if kill -0 "\$pid" >/dev/null 2>&1; then
    kill "\$pid" || true
    for _ in {1..10}; do
      if kill -0 "\$pid" >/dev/null 2>&1; then
        sleep 0.2
      else
        break
      fi
    done
    if kill -0 "\$pid" >/dev/null 2>&1; then
      kill -9 "\$pid" || true
    fi
  fi
  rm -f "\$pidfile"
done

"$RUN_DIR/consumer_runner.sh"
if [[ "\$MODE" == "fallback" ]]; then
  "$RUN_DIR/hub_fallback.sh"
else
  "$RUN_DIR/hub_main.sh"
fi
EOF

chmod +x "$RUN_DIR/restart_all.sh"

"$RUN_DIR/restart_all.sh" main
echo "Started consumers + hub (hub pid $(cat "$RUN_DIR/hub.pid")) -> $SRC_URL"

PYTHON_BIN="${PYTHON_BIN:-python3}"
if [[ -x "$ROOT_DIR/.venv/bin/python" ]]; then
  PYTHON_BIN="$ROOT_DIR/.venv/bin/python"
fi

PYTHONUNBUFFERED=1 "$PYTHON_BIN" "$ROOT_DIR/scripts/fanout_watchdog.py" \
  --src-url "$SRC_URL" \
  --zmq-video "$FANOUT_ZMQ_VIDEO" \
  --zmq-audio "$FANOUT_ZMQ_AUDIO" \
  --interval "$FANOUT_CHECK_INTERVAL" \
  --fail-threshold "$FANOUT_FAILS" \
  --success-threshold "$FANOUT_SUCCESSES" \
  --hub-runner "$RUN_DIR/hub_main.sh" \
  --hub-pid "$RUN_DIR/hub.pid" \
  --restart-runner "$RUN_DIR/restart_all.sh" \
  >"$RUN_DIR/watchdog.log" 2>&1 &

echo $! > "$RUN_DIR/watchdog.pid"
echo "Started watchdog (pid $(cat "$RUN_DIR/watchdog.pid"))"

echo "Fanout running."
echo "Outputs: rtmp://localhost/live/fanout1 , rtmp://localhost/live/fanout2"
