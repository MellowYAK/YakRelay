"""Runs scripts/server-reset-password.py against a fake Keycloak on loopback."""
import contextlib
import http.server
import importlib.util
import io
import json
import os
import sys
import tempfile
import threading
import unittest
import urllib.parse
from unittest import mock

SCRIPT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "scripts", "server-reset-password.py")
spec = importlib.util.spec_from_file_location("reset_password", os.environ.get("RESET_SCRIPT", SCRIPT))
tool = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tool)
USERS = [{"id": "id-1", "username": "alice"}, {"id": "id-2", "username": "bob"}]
GOOD = "a-long-test-value-1"


class Fake(http.server.BaseHTTPRequestHandler):
    changes = []

    def log_message(self, *args):
        pass

    def answer(self, code, body=None):
        raw = b"" if body is None else json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def body(self):
        return self.rfile.read(int(self.headers["Content-Length"])).decode()

    def do_POST(self):
        if self.path.startswith("/auth/admin/"):
            self.body()
            if self.headers["Authorization"] != "Bearer t":
                return self.answer(401)
            Fake.changes.append(self.path)
            return self.answer(200, {})
        form = urllib.parse.parse_qs(self.body())
        ok = form["username"] == ["admin"] and form["password"] == ["p=w"]
        self.answer(200, {"access_token": "t"}) if ok else self.answer(401, {})

    def do_GET(self):
        if self.headers["Authorization"] != "Bearer t":
            return self.answer(401)
        self.answer(200, USERS if "/users" in self.path else {"passwordPolicy": "length(16)"})

    def do_PUT(self):
        value = json.loads(self.body())
        if self.headers["Authorization"] != "Bearer t":
            return self.answer(401)
        if len(value["value"]) < 16:
            return self.answer(400, {"error": "invalidPasswordMinLengthMessage"})
        Fake.changes.append((self.path, value))
        self.answer(204)


class ResetTest(unittest.TestCase):
    def setUp(self):
        Fake.changes = []
        server = http.server.HTTPServer(("127.0.0.1", 0), Fake)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        tool.BASE = f"http://127.0.0.1:{server.server_port}/auth"

    def run_tool(self, account, typed, admin="'p=w'"):
        with tempfile.TemporaryDirectory() as d:
            tool.ADMIN_FILE = os.path.join(d, "env")
            with open(tool.ADMIN_FILE, "w") as f:
                f.write(f"KC_BOOTSTRAP_ADMIN_USERNAME=admin\nKC_BOOTSTRAP_ADMIN_PASSWORD={admin}\n")
            out = io.StringIO()
            with mock.patch.object(tool.getpass, "getpass", side_effect=typed), \
                    mock.patch.object(sys, "argv", ["x", account]), contextlib.redirect_stdout(out):
                code = tool.main()
        self.output = out.getvalue()
        for value in typed:
            if isinstance(value, str) and value:
                self.assertNotIn(value, out.getvalue())
        return code

    def test_changes_only_the_named_account(self):
        self.assertEqual(self.run_tool("bob", [GOOD, GOOD]), 0)
        self.assertEqual(Fake.changes, [("/auth/admin/realms/yakrelay/users/id-2/reset-password",
                                         {"type": "password", "value": GOOD, "temporary": False})])

    def test_generates_a_password(self):
        self.assertEqual(self.run_tool("bob", [""]), 0)
        value = Fake.changes[0][1]["value"]
        self.assertRegex(value, r"^[a-z2-9]{5}(-[a-z2-9]{5}){3}$")
        self.assertEqual(self.output.count(value), 1)
        self.assertNotEqual(tool.generated(), value)

    def test_signs_everyone_out_of_the_yakrelay_realm_only(self):
        self.assertEqual(self.run_tool("--sign-out-all", [], "wrong"), 1)
        self.assertEqual(Fake.changes, [])
        self.assertEqual(self.run_tool("--sign-out-all", []), 0)
        self.assertEqual(Fake.changes, ["/auth/admin/realms/yakrelay/logout-all"])

    def test_asks_again(self):
        typed = ["\u05e9" * 16, GOOD, "mismatch-x", "tiny-pw", "tiny-pw", GOOD, GOOD]
        self.assertEqual(self.run_tool("alice", typed), 0)
        self.assertEqual(len(Fake.changes), 1)

    def test_no_change(self):
        for account, typed, admin in (("carol", [], "p=w"), ("../x", [], "p=w"), ("bob", [], "wrong"),
                                      ("bob", [KeyboardInterrupt()], "p=w")):
            self.assertEqual(self.run_tool(account, typed, admin), 1)
        self.assertEqual(Fake.changes, [])


if __name__ == "__main__":
    unittest.main()
