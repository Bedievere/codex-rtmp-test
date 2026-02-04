#!/usr/bin/env python3
import argparse
import json
import os
import shlex
import subprocess
import sys
from typing import List


def load_sources(config_path: str) -> List[dict]:
    with open(config_path, "r", encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, list) or not data:
        raise ValueError("config must be a non-empty list")
    for item in data:
        if "name" not in item or "type" not in item:
            raise ValueError("each source needs name and type")
        if item["type"] == "rtmp" and "url" not in item:
            raise ValueError("rtmp source missing url")
        if item["type"] == "file" and "path" not in item:
            raise ValueError("file source missing path")
    return data


def escape_filter_value(value: str) -> str:
    # FFmpeg filtergraph needs double escaping for ":" in ZMQ addresses.
    return value.replace("\\", "\\\\").replace(":", "\\\\:")


def build_filtergraph(num_inputs: int, zmq_video: str, zmq_audio: str) -> str:
    parts = []
    for i in range(num_inputs):
        parts.append(
            f"[{i}:v]scale=1280:720:force_original_aspect_ratio=decrease,"
            f"pad=1280:720:(ow-iw)/2:(oh-ih)/2,format=yuv420p,setsar=1,"
            f"setpts=PTS-STARTPTS[v{i}]"
        )
        parts.append(
            f"[{i}:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,"
            f"asetpts=PTS-STARTPTS[a{i}]"
        )

    v_inputs = "".join([f"[v{i}]" for i in range(num_inputs)])
    a_inputs = "".join([f"[a{i}]" for i in range(num_inputs)])

    parts.append(f"{v_inputs}streamselect@vs=inputs={num_inputs}:map=0[vsel]")
    parts.append(f"{a_inputs}astreamselect@as=inputs={num_inputs}:map=0[asel]")

    zmq_video_escaped = escape_filter_value(zmq_video)
    zmq_audio_escaped = escape_filter_value(zmq_audio)

    parts.append(f"[vsel]zmq=bind_address={zmq_video_escaped}[vout]")
    parts.append(f"[asel]azmq=bind_address={zmq_audio_escaped}[aout]")

    return ";".join(parts)


def build_inputs(sources: List[dict], root_dir: str) -> List[str]:
    args: List[str] = []
    for src in sources:
        args.extend(["-thread_queue_size", "1024"])
        if src["type"] == "file":
            path = src["path"]
            if not os.path.isabs(path):
                path = os.path.join(root_dir, path)
            args.extend(["-re", "-stream_loop", "-1", "-i", path])
        else:
            args.extend(["-i", src["url"]])
    return args


def main() -> int:
    parser = argparse.ArgumentParser(description="Run FFmpeg transcoder with dynamic source switching.")
    parser.add_argument("--config", default="config/sources.json", help="Path to sources.json")
    parser.add_argument("--output", default="rtmp://localhost/live/out", help="Output RTMP URL")
    parser.add_argument("--zmq-video", default="tcp://127.0.0.1:5555", help="ZMQ bind address for video")
    parser.add_argument("--zmq-audio", default="tcp://127.0.0.1:5556", help="ZMQ bind address for audio")
    parser.add_argument("--dry-run", action="store_true", help="Print ffmpeg command and exit")
    args = parser.parse_args()

    root_dir = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
    config_path = args.config
    if not os.path.isabs(config_path):
        config_path = os.path.join(root_dir, config_path)

    sources = load_sources(config_path)
    filtergraph = build_filtergraph(len(sources), args.zmq_video, args.zmq_audio)
    input_args = build_inputs(sources, root_dir)

    ffmpeg_bin = os.environ.get("FFMPEG_BIN", "ffmpeg")
    cmd = [
        ffmpeg_bin,
        "-hide_banner",
        "-loglevel",
        "info",
        *input_args,
        "-filter_complex",
        filtergraph,
        "-map",
        "[vout]",
        "-map",
        "[aout]",
        "-c:v",
        "libx264",
        "-preset",
        "veryfast",
        "-tune",
        "zerolatency",
        "-g",
        "60",
        "-keyint_min",
        "60",
        "-b:v",
        "3000k",
        "-maxrate",
        "3000k",
        "-bufsize",
        "6000k",
        "-c:a",
        "aac",
        "-b:a",
        "128k",
        "-ar",
        "48000",
        "-f",
        "flv",
        args.output,
    ]

    if args.dry_run:
        print(shlex.join(cmd))
        return 0

    return subprocess.call(cmd)


if __name__ == "__main__":
    raise SystemExit(main())
