#!/usr/bin/env bash
set -euo pipefail

IMAGE="ossrs/srs:5"
NAME="srs-demo"

docker rm -f "$NAME" >/dev/null 2>&1 || true

docker run -d --name "$NAME" \
  -p 1935:1935 \
  -p 1985:1985 \
  -p 8080:8080 \
  --env CANDIDATE="172.17.101.252" -p 8000:8000/udp \
  "$IMAGE" >/dev/null

echo "SRS is running. RTMP: rtmp://localhost/live/*"
