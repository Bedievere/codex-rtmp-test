#!/usr/bin/env python3
import argparse
import json
import os
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from typing import List, Dict

import zmq


def load_sources(config_path: str) -> List[Dict]:
    with open(config_path, "r", encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, list) or not data:
        raise ValueError("config must be a non-empty list")
    for item in data:
        if "name" not in item or "type" not in item:
            raise ValueError("each source needs name and type")
    return data


class SwitcherState:
    def __init__(self, sources: List[Dict]):
        self.sources = sources
        self.by_name = {s["name"]: idx for idx, s in enumerate(sources)}
        self.index = 0
        self.lock = threading.Lock()

    def set_index(self, idx: int) -> None:
        with self.lock:
            self.index = idx

    def get_status(self) -> Dict:
        with self.lock:
            idx = self.index
        src = self.sources[idx]
        return {"index": idx, "name": src.get("name"), "type": src.get("type")}


class ZmqController:
    def __init__(self, video_addr: str, audio_addr: str, timeout_ms: int = 2000):
        self.context = zmq.Context.instance()
        self.video = self.context.socket(zmq.REQ)
        self.audio = self.context.socket(zmq.REQ)
        self.video.setsockopt(zmq.RCVTIMEO, timeout_ms)
        self.audio.setsockopt(zmq.RCVTIMEO, timeout_ms)
        self.video.setsockopt(zmq.SNDTIMEO, timeout_ms)
        self.audio.setsockopt(zmq.SNDTIMEO, timeout_ms)
        self.video.connect(video_addr)
        self.audio.connect(audio_addr)

    def switch_to(self, idx: int) -> Dict:
        responses = {}
        responses["video"] = self._send(self.video, f"streamselect@vs map {idx}")
        responses["audio"] = self._send(self.audio, f"astreamselect@as map {idx}")
        return responses

    @staticmethod
    def _send(sock: zmq.Socket, message: str) -> str:
        sock.send_string(message)
        return sock.recv_string()


class RequestHandler(BaseHTTPRequestHandler):
    state: SwitcherState = None
    controller: ZmqController = None

    def _send_json(self, code: int, payload: Dict) -> None:
        body = json.dumps(payload).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self) -> None:  # noqa: N802
        if self.path == "/sources":
            sources = [
                {
                    "index": idx,
                    "name": s.get("name"),
                    "type": s.get("type"),
                    "url": s.get("url"),
                    "path": s.get("path"),
                }
                for idx, s in enumerate(self.state.sources)
            ]
            self._send_json(200, {"sources": sources})
            return

        if self.path == "/status":
            self._send_json(200, self.state.get_status())
            return

        self._send_json(404, {"error": "not found"})

    def do_POST(self) -> None:  # noqa: N802
        if self.path != "/switch":
            self._send_json(404, {"error": "not found"})
            return

        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length) if length else b"{}"
        try:
            payload = json.loads(raw.decode("utf-8")) if raw else {}
        except json.JSONDecodeError:
            self._send_json(400, {"error": "invalid json"})
            return

        target_index = None
        if "index" in payload:
            target_index = payload.get("index")
        elif "source" in payload:
            target_index = self.state.by_name.get(payload.get("source"))

        if target_index is None:
            self._send_json(400, {"error": "provide index or source"})
            return

        if not isinstance(target_index, int) or target_index < 0 or target_index >= len(self.state.sources):
            self._send_json(400, {"error": "index out of range"})
            return

        try:
            responses = self.controller.switch_to(target_index)
        except Exception as exc:  # pylint: disable=broad-except
            self._send_json(500, {"error": "zmq send failed", "detail": str(exc)})
            return

        self.state.set_index(target_index)
        status = self.state.get_status()
        self._send_json(200, {"status": status, "responses": responses})


def main() -> int:
    parser = argparse.ArgumentParser(description="HTTP control plane for FFmpeg source switching.")
    parser.add_argument("--config", default="config/sources.json", help="Path to sources.json")
    parser.add_argument("--host", default="127.0.0.1", help="Bind address")
    parser.add_argument("--port", type=int, default=8090, help="HTTP port")
    parser.add_argument("--zmq-video", default="tcp://127.0.0.1:5555", help="ZMQ address for video")
    parser.add_argument("--zmq-audio", default="tcp://127.0.0.1:5556", help="ZMQ address for audio")
    args = parser.parse_args()

    root_dir = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
    config_path = args.config
    if not os.path.isabs(config_path):
        config_path = os.path.join(root_dir, config_path)

    sources = load_sources(config_path)
    state = SwitcherState(sources)
    controller = ZmqController(args.zmq_video, args.zmq_audio)

    RequestHandler.state = state
    RequestHandler.controller = controller

    server = HTTPServer((args.host, args.port), RequestHandler)
    print(f"Control server listening on http://{args.host}:{args.port}")

    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("Shutting down...")
    finally:
        server.server_close()

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
