import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer

from raven_alerts import Raven, RavenRequestError, attach_bytes


class Handler(BaseHTTPRequestHandler):
    status = 202
    body = {"alertId": "a1", "deduplicated": False, "deliveries": [{"id": "d1", "destination": "ops", "channel": "discord", "status": "pending"}]}
    headers_out = {}
    last = {}

    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        Handler.last = {"path": self.path, "headers": dict(self.headers), "json": json.loads(self.rfile.read(n) or b"{}")}
        self._reply()

    def do_GET(self):
        Handler.last = {"path": self.path, "headers": dict(self.headers)}
        self._reply()

    def _reply(self):
        self.send_response(Handler.status)
        for k, v in Handler.headers_out.items():
            self.send_header(k, v)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps(Handler.body).encode())

    def log_message(self, *_):
        pass


class ClientTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.url = f"http://127.0.0.1:{cls.srv.server_port}/"

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def setUp(self):
        Handler.status, Handler.headers_out = 202, {}
        Handler.body = {"alertId": "a1", "deduplicated": False, "deliveries": [{"id": "d1", "destination": "ops", "channel": "discord", "status": "pending"}]}

    def test_sends_alert(self):
        r = Raven(self.url, "k").critical("Down", "db-1", tags=["db"], metadata={"env": "prod"}, dedupe_key="db", attachments=[attach_bytes("a.csv", b"x,y")])
        self.assertTrue(r.ok)
        self.assertEqual(r.alert_id, "a1")
        last = Handler.last
        self.assertEqual(last["path"], "/v1/alerts")
        self.assertEqual(last["headers"]["Authorization"], "Bearer k")
        self.assertEqual(len(last["headers"]["Idempotency-Key"]), 36)
        body = last["json"]
        self.assertEqual((body["level"], body["subject"], body["dedupeKey"]), ("critical", "Down", "db"))
        self.assertEqual(body["attachments"][0]["contentType"], "text/csv")

    def test_never_raises_by_default(self):
        Handler.status, Handler.body, Handler.headers_out = 429, {"code": "rate_limited", "detail": "slow"}, {"Retry-After": "3"}
        r = Raven(self.url, "k").info("a", "b")
        self.assertFalse(r)
        self.assertEqual((r.error.code, r.error.status, r.error.retry_after), ("rate_limited", 429, 3.0))

    def test_raise_on_error(self):
        Handler.status, Handler.body = 401, {"code": "unauthorized", "detail": "bad key"}
        with self.assertRaises(RavenRequestError):
            Raven(self.url, "k", raise_on_error=True).info("a", "b")

    def test_network_error(self):
        r = Raven("http://127.0.0.1:1", "k", timeout=0.5).info("a", "b")
        self.assertFalse(r.ok)
        self.assertIn(r.error.code, ("network_error", "timeout"))

    def test_destinations(self):
        Handler.status, Handler.body = 200, {"destinations": [{"slug": "ops"}]}
        self.assertEqual(Raven(self.url, "k").destinations(), [{"slug": "ops"}])


if __name__ == "__main__":
    unittest.main()
