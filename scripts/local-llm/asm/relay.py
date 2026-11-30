#!/usr/bin/env python3
"""relay.py — OpenAI-compatible HTTP wrapper around asm-llm --chat (Phase 1).

Community pattern from llm.asm PR #2 ("OpenAI-compatible HTTP relay over the
serial console"), adapted to the Phase 1 Linux ELF: instead of COM1 we speak to
`asm-llm --chat` over stdin/stdout pipes. The model stays loaded across
requests and the KV cache is persistent; /clear resets the conversation.

Standard library only (mirrors the fluxibri house rule). One request at a
time; a second request waits on a lock.

Endpoints:
    GET  /healthz
    GET  /v1/models
    POST /v1/chat/completions    (non-streaming; stream=true -> SSE chunks)

Usage (inside the Lima VM):
    ./relay.py --bin ./bin/asm-llm --model qwen3-0.6b-q8_0.asmbin \
               --port 8099 --threads 4
"""

import argparse
import json
import os
import queue
import signal
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

PROMPT_MARKER = "asm-llm> "
RECV_TIMEOUT = 120.0


class ChatProcess:
    """Owns one long-running `asm-llm --chat` process."""

    def __init__(self, binpath, model, threads, max_new_tokens=256):
        self.binpath = binpath
        self.model = model
        self.threads = threads
        self.max_new_tokens = max_new_tokens
        self.lock = threading.Lock()
        self._spawn()

    def _spawn(self):
        self.proc = subprocess.Popen(
            [self.binpath, "-m", self.model, "--chat", "-t", str(self.threads),
             "-n", str(self.max_new_tokens)],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            # chat UI (banner, "asm-llm> " marker, /clear notes, stats) goes to
            # stderr in main.asm (edi=2); answers go to stdout. Merge so one
            # ordered stream carries both.
            stderr=subprocess.STDOUT,
            bufsize=0,
        )
        # Handshake: consume the initial banner + first chat prompt marker.
        self._read_until_prompt(time.time() + RECV_TIMEOUT)

    def _ensure_engine(self):
        """Restart the engine if it died between requests.

        The engine has been observed to exit spontaneously under Rosetta
        after serving requests; a restart costs ~2 s of model load and
        clears the conversation (fresh KV cache), which we log loudly.
        Also reaps the zombie of the dead child.
        """
        if self.proc.poll() is None:
            return
        code = self.proc.poll()
        try:  # drain whatever the dying engine left on the merged stream
            leftover = os.read(self.proc.stdout.fileno(), 65536)
        except OSError:
            leftover = b""
        if leftover:
            print("[relay] dead engine output:\n"
                  + leftover.decode("utf-8", errors="replace"), file=sys.stderr)
        print(f"[relay] engine exited (rc={code}); restarting, "
              "conversation memory is lost", file=sys.stderr)
        self._spawn()

    def _read_until_prompt(self, deadline):
        """Read stdout until the chat prompt marker reappears; return text."""
        import os
        import select
        out = bytearray()
        marker = PROMPT_MARKER.encode()
        fd = self.proc.stdout.fileno()
        while True:
            remaining = deadline - time.time()
            if remaining <= 0:
                raise TimeoutError("no chat prompt within %.0fs" % RECV_TIMEOUT)
            r, _, _ = select.select([fd], [], [], min(0.5, remaining))
            if not r:
                continue
            chunk = os.read(fd, 4096)
            if not chunk:
                break  # EOF: engine died
            out += chunk
            # engine prints "\nasm-llm> " after each answer (marker + space)
            if out.endswith(marker):
                break
        text = out.decode("utf-8", errors="replace")
        # strip the marker itself
        idx = text.rfind(PROMPT_MARKER)
        text = text[:idx] if idx >= 0 else text
        # drop engine stats lines that ride stderr (merged into our stream)
        lines = [ln for ln in text.splitlines()
                 if not ln.startswith("[asm-llm]")]
        return "\n".join(lines)

    def _restart(self, why):
        """Kill a wedged engine and start a fresh one.

        A prompt left un-answered means the stdin/stdout handshake is out of
        step (queued lines, engine blocked mid-write). Restarting is the only
        reliable way back to a known state, and costs ~2 s of model load.
        """
        print("[relay] restarting engine: " + why, file=sys.stderr)
        try:
            self.proc.kill()
            self.proc.wait(timeout=5)
        except Exception:  # noqa: BLE001
            pass
        self._spawn()

    def ask(self, user_text, reset=False):
        with self.lock:
            self._ensure_engine()
            if reset:
                self.proc.stdin.write(b"/clear\n")
                self.proc.stdin.flush()
                self._read_until_prompt(time.time() + RECV_TIMEOUT)
            # The chat UI reads one line per turn. Flatten the prompt so a
            # multi-line message cannot be replayed as several turns.
            line = " ".join(str(user_text).split())
            if not line:
                return ""
            try:
                self.proc.stdin.write(line.encode("utf-8") + b"\n")
                self.proc.stdin.flush()
                answer = self._read_until_prompt(time.time() + RECV_TIMEOUT)
            except (TimeoutError, BrokenPipeError, OSError) as error:
                self._restart(repr(error))
                raise
            return answer.strip("\r\n")

    def clear(self):
        """Reset the conversation by restarting the engine.

        The engine's own /clear has been observed to leave a degraded state
        behind (every later turn answers with one token + EOS) once the
        session has gone odd; a fresh process is always clean. Costs ~2 s
        of model load and is what /reset and the CLI's /reset map to.
        """
        with self.lock:
            try:
                self.proc.kill()
                self.proc.wait(timeout=5)
            except Exception:  # noqa: BLE001
                pass
            self._spawn()

    def shutdown(self):
        try:
            self.proc.stdin.write(b"/quit\n")
            self.proc.stdin.flush()
            self.proc.wait(timeout=5)
        except Exception:
            self.proc.kill()


class Relay:
    def __init__(self, chat, model_alias):
        self.chat = chat
        self.model_alias = model_alias

    def handlers(self):
        relay = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def _json(self, code, obj):
                body = json.dumps(obj).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_GET(self):
                if self.path == "/healthz":
                    alive = relay.chat.proc.poll() is None
                    self._json(200, {"status": "ok" if alive else "degraded",
                                     "engine": "alive" if alive else "dead",
                                     "backend": "asm-llm"})
                elif self.path == "/reset":
                    try:
                        relay.chat.clear()
                        self._json(200, {"status": "cleared"})
                    except TimeoutError as e:
                        self._json(504, {"error": {"message": str(e)}})
                    except Exception as e:  # noqa: BLE001
                        self._json(500, {"error": {"message": repr(e)}})
                elif self.path == "/v1/models":
                    self._json(200, {"object": "list", "data": [
                        {"id": relay.model_alias, "object": "model",
                         "owned_by": "llm.asm"}]})
                else:
                    self._json(404, {"error": {"message": "not found"}})

            def do_POST(self):
                if self.path != "/v1/chat/completions":
                    self._json(404, {"error": {"message": "not found"}})
                    return
                try:
                    length = int(self.headers.get("Content-Length", 0))
                    req = json.loads(self.rfile.read(length))
                    messages = req.get("messages", [])
                    # The engine keeps the conversation itself (persistent KV
                    # cache), so only the newest user turn belongs in the
                    # prompt. Re-sending history or the system prompt makes the
                    # context grow without bound and, once it contains line
                    # breaks, the chat UI treats one request as several turns.
                    user_text = ""
                    for message in reversed(messages):
                        if message.get("role") != "user":
                            continue
                        content = message.get("content", "")
                        if isinstance(content, list):
                            content = " ".join(
                                str(block.get("text", ""))
                                for block in content
                                if isinstance(block, dict))
                        user_text = str(content)
                        break
                    if not user_text.strip():
                        self._json(400, {"error": {"message": "no user text"}})
                        return
                    reset = bool(req.get("reset", False))
                    t0 = time.time()
                    answer = relay.chat.ask(user_text, reset=reset)
                    print("[relay] prompt %d chars -> answer %d chars in %.2fs"
                          % (len(user_text), len(answer), time.time() - t0),
                          file=sys.stderr)
                    usage = {"prompt_tokens": 0, "completion_tokens": 0,
                             "total_tokens": 0}
                    if req.get("stream"):
                        self._stream_sse(answer)
                    else:
                        self._json(200, {
                            "id": "chatcmpl-asm-llm",
                            "object": "chat.completion",
                            "model": req.get("model", relay.model_alias),
                            "choices": [{"index": 0,
                                         "message": {"role": "assistant",
                                                     "content": answer},
                                         "finish_reason": "stop"}],
                            "usage": usage,
                            "relay_wall_s": round(time.time() - t0, 3),
                        })
                except TimeoutError as e:
                    self._json(504, {"error": {"message": str(e)}})
                except Exception as e:  # noqa: BLE001
                    self._json(500, {"error": {"message": repr(e)}})

            def _stream_sse(self, answer):
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                # No Content-Length: end the stream by closing the connection.
                self.send_header("Connection", "close")
                self.close_connection = True
                self.end_headers()
                step = 8
                for i in range(0, len(answer), step):
                    piece = answer[i:i + step]
                    chunk = {"id": "chatcmpl-asm-llm", "object": "chat.completion.chunk",
                             "model": relay.model_alias,
                             "choices": [{"index": 0,
                                          "delta": {"content": piece},
                                          "finish_reason": None}]}
                    self.wfile.write(b"data: " + json.dumps(chunk).encode() + b"\n\n")
                end = {"id": "chatcmpl-asm-llm", "object": "chat.completion.chunk",
                       "model": relay.model_alias,
                       "choices": [{"index": 0, "delta": {},
                                    "finish_reason": "stop"}]}
                self.wfile.write(b"data: " + json.dumps(end).encode() + b"\n\n")
                self.wfile.write(b"data: [DONE]\n\n")

            def log_message(self, *args):  # silence request log
                pass

        return Handler


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", required=True)
    ap.add_argument("--model", required=True)
    ap.add_argument("--port", type=int, default=8099)
    ap.add_argument("--threads", type=int, default=4)
    ap.add_argument("--alias", default="asm-qwen3-0.6b")
    ap.add_argument("--max-new-tokens", type=int, default=256,
                    help="Per-turn generation cap passed to the engine (-n).")
    args = ap.parse_args()

    chat = ChatProcess(args.bin, args.model, args.threads, args.max_new_tokens)
    relay = Relay(chat, args.alias)
    httpd = ThreadingHTTPServer(("127.0.0.1", args.port), relay.handlers())
    print("relay listening on 127.0.0.1:%d (backend %s)" % (args.port, args.bin),
          flush=True)
    try:
        httpd.serve_forever()
    finally:
        chat.shutdown()


if __name__ == "__main__":
    main()
