# Switch Demo

New demo workspace that implements:
- FFmpeg `streamselect`/`astreamselect` switching controlled via ZMQ
- FIFO fanout (hub -> tee -> per-output FIFOs)
- WebRTC preview via SRS (WHEP)

## Structure
- `backend/` Go API + process manager
- `web/` React + shadcn/ui test UI

## Backend

### .env support

The backend automatically loads `.env` from:
- `/Users/bedi/Documents/codex-test/switchdemo/backend/.env`
- `/Users/bedi/Documents/codex-test/switchdemo/.env`

Copy the template:
```bash
cp /Users/bedi/Documents/codex-test/switchdemo/.env.example /Users/bedi/Documents/codex-test/switchdemo/.env
```

```bash
cd /Users/bedi/Documents/codex-test/switchdemo/backend

go mod tidy

go run .
```

Environment variables:
- `API_ADDR` (default `:8090`)
- `FFMPEG_BIN` (default `ffmpeg`)
- `FFPROBE_BIN` (default `ffprobe`)
- `SRS_RTMP_URL` (default `rtmp://localhost/live`)
- `SRS_WHEP_BASE` (default `http://localhost:1985/rtc/v1/whep/`)
- `SRS_APP` (default `live`)
- `FIFO_DIR` (default `/tmp/switchdemo/fifo`)
- `RUN_DIR` (default `/tmp/switchdemo/run`)
- `ZMQ_BASE_PORT` (default `5600`)
- `PROBE_INTERVAL` (seconds, default `2`)
- `PROBE_FAILS` (default `3`)
- `PROBE_SUCCESSES` (default `3`)

## Frontend

```bash
cd /Users/bedi/Documents/codex-test/switchdemo/web

npm install
npm run dev
```

The UI expects the backend at `http://localhost:8090` and proxies `/api` and `/ws`.

Vite reads `.env` automatically if you need to customize the frontend. Use `VITE_` prefixes.

## Notes
- FFmpeg must be built with `libzmq`.
- SRS should be running and accepting RTMP on `rtmp://localhost/live`.
- WHEP previews are built from `SRS_WHEP_BASE` + `?app=<SRS_APP>&stream=<name>`.
