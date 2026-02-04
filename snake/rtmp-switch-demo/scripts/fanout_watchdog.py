#!/usr/bin/env python3
import argparse
import os
import subprocess
import time

import zmq


def probe_ok(ffprobe_bin: str, url: str, timeout_ms: int) -> bool:
    cmd = [
        ffprobe_bin,
        "-v",
        "error",
        "-rw_timeout",
        str(timeout_ms * 1000),
        "-show_entries",
        "stream=codec_type",
        "-of",
        "json",
        url,
    ]
    try:
        result = subprocess.run(
            cmd,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=timeout_ms / 1000.0 + 1,
            check=False,
        )
        return result.returncode == 0
    except subprocess.TimeoutExpired:
        return False


def main() -> int:
    parser = argparse.ArgumentParser(description="Watchdog for fanout hub source health.")
    parser.add_argument("--src-url", required=True, help="Source RTMP URL")
    parser.add_argument("--zmq-video", default="tcp://127.0.0.1:5565", help="ZMQ address for video")
    parser.add_argument("--zmq-audio", default="tcp://127.0.0.1:5566", help="ZMQ address for audio")
    parser.add_argument("--interval", type=float, default=2.0, help="Probe interval in seconds")
    parser.add_argument("--fail-threshold", type=int, default=3, help="Consecutive failures to switch to fallback")
    parser.add_argument("--success-threshold", type=int, default=3, help="Consecutive successes to switch to main")
    parser.add_argument("--timeout-ms", type=int, default=3000, help="Probe timeout in ms")
    parser.add_argument("--hub-runner", default="", help="Optional hub runner script path")
    parser.add_argument("--hub-pid", default="", help="Optional hub pid file path")
    parser.add_argument("--restart-runner", default="", help="Optional full restart script path")
    args = parser.parse_args()

    ffprobe_bin = os.environ.get("FFPROBE_BIN")
    if not ffprobe_bin:
        ffmpeg_bin = os.environ.get("FFMPEG_BIN", "ffmpeg")
        ffprobe_bin = os.path.join(os.path.dirname(ffmpeg_bin), "ffprobe") if "/" in ffmpeg_bin else "ffprobe"

    context = zmq.Context.instance()

    def make_socket(addr: str) -> zmq.Socket:
        sock = context.socket(zmq.REQ)
        sock.setsockopt(zmq.RCVTIMEO, 2000)
        sock.setsockopt(zmq.SNDTIMEO, 2000)
        sock.setsockopt(zmq.LINGER, 0)
        sock.connect(addr)
        return sock

    video = make_socket(args.zmq_video)
    audio = make_socket(args.zmq_audio)

    def send_command(sock: zmq.Socket, addr: str, message: str) -> tuple[zmq.Socket, bool]:
        try:
            sock.send_string(message)
            sock.recv_string()
            return sock, True
        except Exception:
            try:
                sock.close(0)
            except Exception:
                pass
            return make_socket(addr), False

    def hub_running() -> bool:
        if not args.hub_pid:
            return False
        try:
            with open(args.hub_pid, "r", encoding="utf-8") as f:
                pid = int(f.read().strip())
            return os.kill(pid, 0) is None  # type: ignore[func-returns-value]
        except Exception:
            return False

    def restart_hub() -> None:
        if not args.hub_runner:
            return
        try:
            if args.hub_pid:
                with open(args.hub_pid, "r", encoding="utf-8") as f:
                    pid = int(f.read().strip())
                try:
                    os.kill(pid, 15)
                except Exception:
                    pass
        except Exception:
            pass

        try:
            subprocess.run([args.hub_runner], check=False)
        except Exception as exc:
            print(f"watchdog: hub restart failed: {exc}", flush=True)

    def restart_and_switch(target_map: int) -> bool:
        nonlocal video, audio
        if args.restart_runner:
            try:
                subprocess.run([args.restart_runner], check=False)
            except Exception as exc:
                print(f"watchdog: restart runner failed: {exc}", flush=True)
                return False
        elif not args.hub_runner:
            return False
        else:
            restart_hub()
        time.sleep(1)
        if target_map == 0:
            return True
        try:
            video_sock, ok_v = send_command(video, args.zmq_video, "streamselect@vs map 1")
            audio_sock, ok_a = send_command(audio, args.zmq_audio, "astreamselect@as map 1")
            video = video_sock
            audio = audio_sock
            return ok_v and ok_a
        except Exception:
            return False

    consecutive_failures = 0
    consecutive_successes = 0
    current_map = 0  # start with fallback
    mode = "fallback"

    print("watchdog: started", flush=True)

    while True:
        ok = probe_ok(ffprobe_bin, args.src_url, args.timeout_ms)
        if ok:
            consecutive_successes += 1
            consecutive_failures = 0
        else:
            consecutive_failures += 1
            consecutive_successes = 0

        if args.restart_runner:
            if ok and mode != "main" and consecutive_successes >= args.success_threshold:
                try:
                    subprocess.run([args.restart_runner, "main"], check=False)
                    mode = "main"
                    current_map = 1
                    print("watchdog: restarted pipeline to main", flush=True)
                except Exception as exc:
                    print(f"watchdog: restart to main failed: {exc}", flush=True)
            if (not ok) and mode != "fallback" and consecutive_failures >= args.fail_threshold:
                try:
                    subprocess.run([args.restart_runner, "fallback"], check=False)
                    mode = "fallback"
                    current_map = 0
                    print("watchdog: restarted pipeline to fallback", flush=True)
                except Exception as exc:
                    print(f"watchdog: restart to fallback failed: {exc}", flush=True)
            time.sleep(args.interval)
            continue

        if ok and current_map != 1 and consecutive_successes >= args.success_threshold:
            try:
                if args.hub_runner and not hub_running():
                    restart_hub()
                    time.sleep(1)
                video, ok_v = send_command(video, args.zmq_video, "streamselect@vs map 1")
                audio, ok_a = send_command(audio, args.zmq_audio, "astreamselect@as map 1")
                if ok_v and ok_a:
                    current_map = 1
                    print("watchdog: switched to main", flush=True)
                else:
                    if restart_and_switch(1):
                        current_map = 1
                        print("watchdog: restarted hub and switched to main", flush=True)
                    else:
                        print("watchdog: switch to main failed", flush=True)
            except Exception as exc:  # pylint: disable=broad-except
                print(f"watchdog: switch to main failed: {exc}", flush=True)

        if (not ok) and current_map != 0 and consecutive_failures >= args.fail_threshold:
            try:
                video, ok_v = send_command(video, args.zmq_video, "streamselect@vs map 0")
                audio, ok_a = send_command(audio, args.zmq_audio, "astreamselect@as map 0")
                if ok_v and ok_a:
                    current_map = 0
                    print("watchdog: switched to fallback", flush=True)
                else:
                    print("watchdog: switch to fallback failed", flush=True)
            except Exception as exc:  # pylint: disable=broad-except
                print(f"watchdog: switch to fallback failed: {exc}", flush=True)

        time.sleep(args.interval)


if __name__ == "__main__":
    raise SystemExit(main())
