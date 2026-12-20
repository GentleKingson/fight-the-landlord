import http.client
import json
import os
from pathlib import Path
import subprocess
import sys
import threading
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import server


class HTTPTests(unittest.TestCase):
    def setUp(self):
        self.backend = mock.Mock(metadata={"landlord": {"architecture": "v1.3"}, "yomi": {"loaded": False}})
        patch = mock.patch.object(server, "backend", self.backend)
        patch.start()
        self.addCleanup(patch.stop)
        self.httpd = server.InferenceServer(("127.0.0.1", 0), server.Handler)
        thread = threading.Thread(target=self.httpd.serve_forever)
        thread.start()
        self.addCleanup(self.httpd.server_close)
        self.addCleanup(thread.join)
        self.addCleanup(self.httpd.shutdown)

    def request(self, method, path, data=None, headers=None):
        connection = http.client.HTTPConnection(*self.httpd.server_address)
        try:
            connection.request(method, path, data, headers or {})
            response = connection.getresponse()
            body = response.read()
            return response.status, json.loads(body) if response.getheader(
                "Content-Type"
            ) == "application/json" else body
        finally:
            connection.close()

    def test_connection_limit_timeout_and_slot_release(self):
        address = ("127.0.0.1", 1234)
        sockets = [mock.Mock() for _ in range(9)]
        # Pause dispatch before worker startup so no slot can be released early.
        with mock.patch.object(server.ThreadingHTTPServer, "process_request") as dispatch:
            for sock in sockets:
                self.httpd.process_request(sock, address)
            self.assertEqual(dispatch.call_count, 8)
            for sock in sockets[:8]:
                sock.settimeout.assert_called_once_with(5)
            sockets[8].close.assert_called_once()
            with mock.patch.object(server.ThreadingHTTPServer, "process_request_thread"):
                for sock in sockets[:8]:
                    self.httpd.process_request_thread(sock, address)
            self.httpd.process_request(mock.Mock(), address)
            self.assertEqual(dispatch.call_count, 9)

    def test_health_and_unknown_routes(self):
        status, body = self.request("GET", "/health")
        self.assertEqual(status, 200)
        self.assertEqual(
            body,
            {
                "status": "ok",
                "backend": "marvel",
                "agents": list(server.POSITIONS),
                "models": self.backend.metadata,
            },
        )
        for method in ("GET", "POST"):
            with self.subTest(method=method):
                self.assertEqual(self.request(method, "/missing")[0], 404)

    def test_play_pass_and_empty_hand(self):
        for hand, must_play, last_move, action in [
            ([3], True, [], [3]),
            ([3], False, [4], []),
        ]:
            with self.subTest(hand=hand, must_play=must_play):
                self.backend.reset_mock()
                self.backend.act.return_value = action
                payload = {
                    "position": "landlord",
                    "hand": hand,
                    "must_play": must_play,
                    "last_move": last_move,
                }
                self.assertEqual(
                    self.request("POST", "/decide_play", json.dumps(payload)),
                    (200, {"action": action}),
                )
                self.backend.act.assert_not_called()
        self.assertEqual(
            self.request("POST", "/decide_play", json.dumps({"position": "landlord", "hand": []})),
            (400, {"error": "invalid hand"}),
        )
        self.backend.act.assert_not_called()

    def test_invalid_fields_do_not_reach_model(self):
        valid = {"position": "landlord", "hand": [3, 4]}
        for body in [None, [], {}, {"hand": [3]}, {"position": "landlord"},
                     dict(valid, position="dealer"), dict(valid, hand=[3.0]),
                     dict(valid, hand=[20, 20]), dict(valid, hand=[15]),
                     dict(valid, hand=[3] * 21), dict(valid, must_play=1),
                     dict(valid, last_move=[3, 4]), dict(valid, card_play_action_seq=[1]),
                     dict(valid, bottom_cards=[3]), dict(valid, tier="L0")]:
            with self.subTest(body=body):
                status, error = self.request("POST", "/decide_play", json.dumps(body))
                self.assertEqual(status, 400)
                self.assertIn("error", error)
        self.backend.act.assert_not_called()

    def test_marvel_reuses_legal_actions_and_rejects_invalid_history(self):
        model = server.MarvelBackend.__new__(server.MarvelBackend)
        model.engines = {"landlord": mock.Mock()}
        model.engines["landlord"].act_batch.return_value = ["3"]
        model.search_engines = {}
        body = {"position": "landlord", "hand": list(range(3, 13)) * 2,
                "bottom_cards": [3, 4, 5]}
        with mock.patch.object(server, "backend", model), mock.patch(
            "src.marvel_backend.legal_actions_for_request",
            side_effect=AssertionError("duplicated legal action generation"),
        ):
            self.assertEqual(self.request("POST", "/decide_play", json.dumps(body)),
                             (200, {"action": [3]}))
            body["card_play_action_seq"] = [[3]]
            self.assertEqual(self.request("POST", "/decide_play", json.dumps(body))[0], 400)
        model.engines["landlord"].act_batch.assert_called_once()

    def test_illegal_action_and_backend_error(self):
        payload = json.dumps({"position": "landlord", "hand": [3, 5]})
        self.backend.act.return_value = [4]
        with mock.patch.object(server.traceback, "print_exc"):
            self.assertEqual(
                self.request("POST", "/decide_play", payload),
                (
                    500,
                    {
                        "action": [],
                        "error": "ValueError: model returned an illegal action",
                    },
                ),
            )
            self.backend.act.side_effect = ValueError("inconsistent history")
            self.assertEqual(
                self.request("POST", "/decide_play", payload),
                (500, {"action": [], "error": "ValueError: inconsistent history"}),
            )

    def test_full_ai_queue_returns_503(self):
        self.backend.act.side_effect = TimeoutError("AI queue full")
        payload = json.dumps({"position": "landlord", "hand": [3, 5]})
        self.assertEqual(
            self.request("POST", "/decide_play", payload),
            (503, {"error": "AI queue full"}),
        )

    def test_invalid_request_size_and_json(self):
        for length in (0, 262145):
            with self.subTest(length=length):
                self.assertEqual(
                    self.request(
                        "POST", "/decide_play", headers={"Content-Length": str(length)}
                    ),
                    (400, {"error": "invalid request size"}),
                )
        status, body = self.request("POST", "/decide_play", "{")
        self.assertEqual(status, 400)
        self.assertIn("error", body)
        self.assertEqual(self.request(
            "POST", "/decide_play", headers={"Content-Length": "bad"}
        )[0], 400)

    def test_backend_configuration(self):
        for value in (None, "marvel", "onnx", "unknown"):
            with self.subTest(value=value):
                env = os.environ.copy()
                env.pop("AI_BACKEND", None)
                if value is not None:
                    env["AI_BACKEND"] = value
                result = subprocess.run(
                    [
                        sys.executable,
                        "-c",
                        "from unittest.mock import patch; import server; print(server.BACKEND)\nwith patch.object(server, 'MarvelBackend'), patch.object(server, 'InferenceServer') as httpd: server.main(); httpd.assert_called_once()",
                    ],
                    cwd=Path(server.__file__).parent,
                    env=env,
                    timeout=10,
                    capture_output=True,
                    text=True,
                )
                if value in (None, "marvel"):
                    self.assertEqual(result.stdout.splitlines()[0], "marvel")
                    self.assertEqual(result.returncode, 0, result.stderr)
                else:
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(f"Unknown AI_BACKEND: {value}", result.stderr)
