import contextlib
import datetime
import importlib.util
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock


SPEC = importlib.util.spec_from_file_location("server_multi", Path(__file__).parents[1] / "server_multi.py")
BENCH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BENCH)


class FakeAPI:
    def __init__(self, failure=None):
        self.failure = failure
        self.logins = []
        self.gets = []
        self.active = 0
        self.peak = 0
        self.lock = threading.Lock()
        owner = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_POST(self):
                data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                with owner.lock:
                    owner.logins.append(data["phone"])
                    owner.active += 1
                    owner.peak = max(owner.peak, owner.active)
                try:
                    if data["password"] != "test-password":
                        self.send_response(401)
                        self.end_headers()
                        return
                    if owner.failure == "http":
                        self.send_response(401)
                        self.end_headers()
                        self.wfile.write(b'sensitive response should not be printed')
                        return
                    index = int(data["phone"][-4:])
                    result = {"id": 1 if owner.failure == "duplicate" else index,
                              "accessToken": "private-token-" + str(index),
                              "accessExpire": int(datetime.datetime.now(datetime.timezone.utc).timestamp()) + 3600}
                    self.send_response(200)
                    self.end_headers()
                    self.wfile.write(json.dumps(result).encode())
                finally:
                    with owner.lock:
                        owner.active -= 1

            def do_GET(self):
                owner.gets.append(self.headers.get("Authorization"))
                self.send_response(200)
                self.end_headers()
                self.wfile.write(b'{"list":[],"total":0}')

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)

    def __enter__(self):
        self.thread.start()
        self.url = "http://127.0.0.1:" + str(self.server.server_port)
        return self

    def __exit__(self, *_):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()


class ServerMultiTests(unittest.TestCase):
    def test_defaults_and_validation(self):
        args = BENCH.arguments([])
        phones = BENCH.accounts_for(args)
        self.assertEqual((phones[0], phones[-1], len(phones)), ("wsbench0001", "wsbench0100", 100))
        self.assertEqual(args.levels, [20, 30, 50])
        for options in [["--levels", "50,20"], ["--levels", "20,20"], ["--threads", "17"],
                        ["--users", "1"], ["--path", "/api/user/delete"],
                        ["--api", "http://user:secret@localhost"], ["--duration", "0"]]:
            with self.assertRaises(BENCH.BenchError):
                BENCH.arguments(options)
        with tempfile.TemporaryDirectory() as folder:
            manifest = Path(folder) / "accounts.json"
            manifest.write_text(json.dumps({"accounts": [{"phone": "one"}, {"phone": "two", "passwordEnv": "ignored"}]}))
            args = BENCH.arguments(["--accounts", str(manifest)])
            self.assertEqual(BENCH.accounts_for(args), ["one", "two"])
            manifest.write_text('["one","one"]')
            with self.assertRaises(BENCH.BenchError):
                BENCH.accounts_for(args)
            manifest.write_text('{"accounts":"abcdef"}')
            with self.assertRaises(BENCH.BenchError):
                BENCH.accounts_for(args)

    def test_login_distinct_id_preflight_and_no_proxy(self):
        with FakeAPI() as api, mock.patch.dict(os.environ, {"http_proxy": "http://127.0.0.1:1"}):
            args = BENCH.arguments(["--login-api", api.url, "--api", api.url, "--users", "8"])
            phones = BENCH.accounts_for(args)
            with contextlib.redirect_stdout(io.StringIO()):
                tokens = BENCH.login_pool(args, phones, "test-password")
            self.assertEqual(tokens, ["private-token-" + str(i) for i in range(1, 9)])
            self.assertEqual(len(api.logins), 8)
            self.assertLessEqual(api.peak, 4)
            BENCH.request_json(api.url + args.path, 2, token=tokens[0])
            self.assertEqual(api.gets, ["Bearer private-token-1"])

    def test_failed_or_duplicate_login_does_not_start_queries(self):
        for failure in ["http", "duplicate"]:
            with self.subTest(failure=failure), FakeAPI(failure) as api:
                args = BENCH.arguments(["--login-api", api.url, "--users", "8"])
                with contextlib.redirect_stdout(io.StringIO()), self.assertRaises(BENCH.BenchError) as caught:
                    BENCH.login_pool(args, BENCH.accounts_for(args), "test-password")
                self.assertEqual(api.gets, [])
                self.assertNotIn("sensitive", str(caught.exception))
                self.assertNotIn("private-token", str(caught.exception))

    def test_runner_reports_and_token_cleanup(self):
        with tempfile.TemporaryDirectory() as folder, FakeAPI() as api:
            token_paths = []
            calls = []

            def fake_wrk(command, *, env, check):
                self.assertFalse(check)
                self.assertNotIn("BAIYUN_HTTP_PASSWORD", env)
                self.assertNotIn("http_proxy", env)
                self.assertNotIn("private-token", " ".join(command))
                token_file = Path(env["BAIYUN_HTTP_TOKEN_FILE"])
                self.assertEqual(len(token_file.read_text().splitlines()), 4)
                if os.name != "nt":
                    self.assertEqual(token_file.stat().st_mode & 0o777, 0o600)
                token_paths.append(token_file)
                calls.append(command)
                result = {"elapsedSeconds": 1, "completed": 100, "qps": 100,
                          "httpResponses": 100, "succeeded2xx": 100, "non2xx": 0,
                          "accountsUsed": 4, "p95Ms": 1, "p99Ms": 2,
                          "socketErrors": {"connect": 0, "read": 0, "write": 0, "timeout": 0}, "statuses": {"200": 100}}
                Path(env["BAIYUN_HTTP_STAGE_REPORT"]).write_text(json.dumps(result))
                return subprocess.CompletedProcess(command, 0)

            args = BENCH.arguments(["--login-api", api.url, "--api", api.url, "--users", "4", "--levels", "2,4",
                                    "--duration", "1", "--output", folder])
            with mock.patch.dict(os.environ, {"BAIYUN_HTTP_PASSWORD": "test-password", "http_proxy": "http://127.0.0.1:1"}), \
                    mock.patch.object(BENCH.shutil, "which", return_value="mock-wrk"), \
                    mock.patch.object(BENCH.subprocess, "run", side_effect=fake_wrk), \
                    contextlib.redirect_stdout(io.StringIO()) as console:
                self.assertEqual(BENCH.run(args), 0)
            self.assertEqual(len(calls), 2)
            self.assertEqual(len(api.logins), 4)
            self.assertTrue(all(not p.exists() for p in token_paths))
            reports = list(Path(folder).rglob("summary.json"))
            self.assertEqual(len(reports), 1)
            content = reports[0].read_text()
            report = json.loads(content)
            self.assertEqual(report["status"], "completed")
            self.assertEqual(report["settings"]["accountCount"], 4)
            for secret in ["test-password", "private-token", "wsbench0001"]:
                self.assertNotIn(secret, content)
                self.assertNotIn(secret, console.getvalue())

    def test_unauthorized_stops_later_stages_and_cleans_up(self):
        with tempfile.TemporaryDirectory() as folder, FakeAPI() as api:
            token_paths = []

            def fake_wrk(command, *, env, check):
                token_paths.append(Path(env["BAIYUN_HTTP_TOKEN_FILE"]))
                Path(env["BAIYUN_HTTP_STAGE_REPORT"]).write_text(json.dumps({"statuses": {"401": 1}}))
                return subprocess.CompletedProcess(command, 0)

            args = BENCH.arguments(["--api", api.url, "--login-api", api.url, "--users", "2", "--levels", "2,4", "--output", folder])
            with mock.patch.dict(os.environ, {"BAIYUN_HTTP_PASSWORD": "test-password"}), \
                    mock.patch.object(BENCH.shutil, "which", return_value="mock-wrk"), \
                    mock.patch.object(BENCH.subprocess, "run", side_effect=fake_wrk) as runner, \
                    contextlib.redirect_stdout(io.StringIO()), self.assertRaises(BENCH.BenchError):
                BENCH.run(args)
            self.assertEqual(runner.call_count, 1)
            self.assertTrue(all(not p.exists() for p in token_paths))
            summary = json.loads(next(Path(folder).rglob("summary.json")).read_text())
            self.assertEqual(summary["status"], "failed")

    def test_dry_run_does_not_login_or_need_wrk(self):
        with mock.patch.object(BENCH, "login_pool") as login, \
                mock.patch.object(BENCH.shutil, "which") as which, contextlib.redirect_stdout(io.StringIO()) as console:
            self.assertEqual(BENCH.run(BENCH.arguments(["--dry-run"])), 0)
            login.assert_not_called()
            which.assert_not_called()
            self.assertEqual(json.loads(console.getvalue())["accountCount"], 100)


if __name__ == "__main__":
    unittest.main()
