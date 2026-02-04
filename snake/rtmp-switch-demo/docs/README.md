# RTMP Switch Demo (SRS + FFmpeg + ZMQ)

## Overview
This demo runs a single FFmpeg transcoder that can switch between multiple RTMP and file inputs without restarting. Switching is controlled via an HTTP API that sends ZMQ commands to FFmpeg's `streamselect` and `astreamselect` filters.

## Prerequisites
- Docker (for SRS)
- FFmpeg with `libzmq` enabled
- Python 3.9+ and `pip`

Check that FFmpeg has ZMQ enabled:
```bash
ffmpeg -filters | grep zmq
```
You should see `zmq` and `azmq` filters.

If you installed `ffmpeg-full` via Homebrew, use it by setting:
```bash
export FFMPEG_BIN=/opt/homebrew/opt/ffmpeg-full/bin/ffmpeg
```

## Quick Start
1. Start SRS:
```bash
./scripts/run_srs.sh
```

2. Generate local looping file assets:
```bash
FFMPEG_BIN=/opt/homebrew/opt/ffmpeg-full/bin/ffmpeg ./scripts/gen_assets.sh
```

3. Start two RTMP test sources:
```bash
FFMPEG_BIN=/opt/homebrew/opt/ffmpeg-full/bin/ffmpeg ./scripts/run_sources.sh
```

4. Start the transcoder:
```bash
FFMPEG_BIN=/opt/homebrew/opt/ffmpeg-full/bin/ffmpeg ./scripts/run_transcoder.sh
```

5. Install control dependencies and start the control server:
```bash
python3 -m venv .venv
. .venv/bin/activate
pip install -r control/requirements.txt
./scripts/run_control.sh
```

6. Play the output stream in another terminal:
```bash
ffplay rtmp://localhost/live/out
```

7. Switch sources:
```bash
curl -X POST http://127.0.0.1:8090/switch \
  -H "Content-Type: application/json" \
  -d '{"source":"src2"}'
```

## HTTP API
- `GET /sources`
- `GET /status`
- `POST /switch` with JSON body
  - `{ "index": 1 }` or `{ "source": "file1" }`

## Configuration
Sources are defined in `config/sources.json`. The order in this file defines the index used for switching.

Example:
```json
[
  { "name": "src1", "type": "rtmp", "url": "rtmp://localhost/live/src1" },
  { "name": "file1", "type": "file", "path": "assets/loop1.mp4" }
]
```

## Troubleshooting
- If the control API returns ZMQ errors, confirm FFmpeg was started with the same ZMQ addresses used by the control server.
- If FFmpeg reports missing `zmq` filter, install a build with `--enable-libzmq`.
- If input audio is missing, ensure your sources include audio (the demo sources do).

## Optional: Timed Rotation (Sendcmd Example)
If you want to rotate sources on a fixed schedule, you can add a `sendcmd` filter to the graph. Example (conceptual):
```text
sendcmd=commands='0.0 streamselect@vs map 0; 10.0 streamselect@vs map 1'
```
This is not enabled by default in the demo, but the filtergraph can be extended with `sendcmd` if needed.

## Cleanup
Stop test sources:
```bash
./scripts/stop_sources.sh
```

Stop SRS:
```bash
docker rm -f srs-demo
```
