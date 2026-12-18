#!/usr/bin/env python3
"""MARVEL HTTP inference service using the existing DouZero wire protocol."""

import json
import os
import traceback
from http.server import BaseHTTPRequestHandler, HTTPServer, ThreadingHTTPServer
from threading import BoundedSemaphore

from src.inference import legal_actions_for_request
from src.marvel_backend import MarvelBackend, POSITIONS

MODEL_DIR = os.environ.get(
    "DOUZERO_MODELS", os.path.join(os.path.dirname(__file__), "models")
)
PORT = int(os.environ.get("PORT", 2021))
BACKEND = os.environ.get("AI_BACKEND", "marvel")
backend = None


class InferenceServer(ThreadingHTTPServer):
    """Cap accepted connections before spawning worker threads."""

    def __init__(self, address, handler):
        self.slots = BoundedSemaphore(8)
        super().__init__(address, handler)

    def process_request(self, request, client_address):
        if not self.slots.acquire(blocking=False):
            self.shutdown_request(request)
            return
        try:
            request.settimeout(5)
            super().process_request(request, client_address)
        except Exception:
            self.slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            super().process_request_thread(request, client_address)
        finally:
            self.slots.release()


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        pass

    def do_GET(self):
        if self.path == "/health":
            self._json(
                200,
                {
                    "status": "ok",
                    "backend": BACKEND,
                    "agents": POSITIONS,
                    "models": backend.metadata if backend else {},
                },
            )
        else:
            self.send_error(404)

    def do_POST(self):
        if self.path != "/decide_play":
            self.send_error(404)
            return
        try:
            length = int(self.headers.get("Content-Length", 0))
            if not 0 < length <= 262144:
                self._json(400, {"error": "invalid request size"})
                return
            body = json.loads(self.rfile.read(length))
            body["position"]  # Required by the request contract, including empty hands.
            if BACKEND == "ggml":
                tier = body.get("tier", backend.default_tier)
                if not isinstance(tier, str) or tier not in backend.engines:
                    self._json(400, {"error": "invalid AI tier"})
                    return
            elif "tier" in body:
                self._json(400, {"error": "tier selection requires GGML"})
                return
            legal_actions = legal_actions_for_request(body)

            if not legal_actions:
                action = []
            elif BACKEND == "ggml" and sorted(body["hand"]) in legal_actions:
                # Native bombs and kickers can require multiple non-commit steps.
                action = sorted(body["hand"])
            elif len(legal_actions) == 1:
                action = legal_actions[0]
            else:
                if BACKEND == "ggml":
                    action = backend.decide(tier, body)
                else:
                    action = backend.act(body)
                action = list(action) if action is not None else []

            if sorted(action) not in legal_actions:
                raise ValueError("model returned an illegal action")
            self._json(200, {"action": action})
        except (BrokenPipeError, ConnectionResetError):
            return  # Client disconnected. A second response would also fail.
        except TimeoutError as err:
            self._json(503, {"error": str(err)})
        except Exception:
            traceback.print_exc()
            err = traceback.format_exc().splitlines()[-1]
            self._json(500, {"action": [], "error": err})

    def _json(self, code: int, obj: dict) -> None:
        body = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def main():
    global backend
    if BACKEND == "marvel":
        backend = MarvelBackend(MODEL_DIR)
        print("Loaded MARVEL landlord.pt and farmers.pt", flush=True)
    elif BACKEND == "ggml":
        from src.ggml_backend import TIERS, TierPool
        tier = os.environ.get("AI_TIER", "L5")
        tiers = TIERS if os.environ.get("AI_MULTI_TIER") == "1" else [tier]
        backend = TierPool(MODEL_DIR, tier, tiers)
        print(f"Loaded GGML {backend.metadata['tier']}", flush=True)
    else:
        raise ValueError(f"Unknown AI_BACKEND: {BACKEND}")
    server_type = InferenceServer if BACKEND == "ggml" else HTTPServer
    server = server_type((os.environ.get("DOUZERO_HOST", "0.0.0.0"), PORT), Handler)
    print(f"\nDouZero service listening on port {PORT}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nDouZero service stopped.")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
