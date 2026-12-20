#!/usr/bin/env python3
"""MARVEL HTTP inference service using the existing DouZero wire protocol."""

from collections import Counter
import json
import os
import traceback
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import BoundedSemaphore

from src.inference import legal_actions_for_request
from src.marvel_backend import InvalidGameState, MarvelBackend, POSITIONS, RANKS
from src.move_detector import get_move_type
from src.utils import TYPE_15_WRONG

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


def validate_cards(cards, field, *, move=False):
    if not isinstance(cards, list) or len(cards) > 20 or any(
        type(rank) is not int or rank not in RANKS for rank in cards
    ):
        raise ValueError(f"invalid {field}")
    if move:
        if get_move_type(cards)["type"] == TYPE_15_WRONG:
            raise ValueError(f"invalid {field}")
    elif any(count > (1 if rank in (20, 30) else 4)
             for rank, count in Counter(cards).items()):
        raise ValueError(f"invalid {field}")


def validate_request(body):
    if not isinstance(body, dict) or body.get("position") not in POSITIONS:
        raise ValueError("invalid position")
    if not body.get("hand"):
        raise ValueError("invalid hand")
    validate_cards(body["hand"], "hand")
    if not isinstance(body.get("must_play", True), bool):
        raise ValueError("invalid must_play")
    # Go encodes a nil last move as null on a fresh lead.
    if body.get("last_move") is not None:
        validate_cards(body["last_move"], "last_move", move=True)
    if "bottom_cards" in body:
        validate_cards(body["bottom_cards"], "bottom_cards")
        if len(body["bottom_cards"]) != 3:
            raise ValueError("invalid bottom_cards")
    history = body.get("card_play_action_seq", [])
    # Each non-pass consumes a card and can be followed by at most two passes.
    if not isinstance(history, list) or len(history) > 54 * 3:
        raise ValueError("invalid card_play_action_seq")
    for move in history:
        validate_cards(move, "card_play_action_seq", move=True)
    if BACKEND == "ggml":
        tier = body.get("tier", backend.default_tier)
        if not isinstance(tier, str) or tier not in backend.engines:
            raise ValueError("invalid AI tier")
        return tier
    if "tier" in body:
        raise ValueError("tier selection requires GGML")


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
            try:
                length = int(self.headers.get("Content-Length", 0))
                if not 0 < length <= 262144:
                    raise ValueError("invalid request size")
                raw = self.rfile.read(length)
                if len(raw) != length:
                    raise ValueError("incomplete request")
                body = json.loads(raw)
                tier = validate_request(body)
            except (ValueError, RecursionError) as err:
                self._json(400, {"error": str(err)})
                return

            legal_actions = legal_actions_for_request(body)
            if BACKEND == "ggml" and sorted(body["hand"]) in legal_actions:
                # Native bombs and kickers can require multiple non-commit steps.
                action = sorted(body["hand"])
            elif len(legal_actions) == 1:
                action = legal_actions[0]
            else:
                if BACKEND == "ggml":
                    action = backend.decide(tier, body)
                else:
                    action = backend.act(body, legal_actions=legal_actions)
                action = list(action) if action is not None else []

            if sorted(action) not in legal_actions:
                raise ValueError("model returned an illegal action")
            self._json(200, {"action": action})
        except (BrokenPipeError, ConnectionResetError):
            return  # Client disconnected. A second response would also fail.
        except InvalidGameState as err:
            self._json(400, {"error": str(err)})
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
    server = InferenceServer((os.environ.get("DOUZERO_HOST", "0.0.0.0"), PORT), Handler)
    print(f"\nDouZero service listening on port {PORT}")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\nDouZero service stopped.")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
