import io
import json
import threading
import unittest
from contextlib import redirect_stdout
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import parse_qs, urlparse

import doraeval_cli as cli


class MockDoraEvalHandler(BaseHTTPRequestHandler):
    requests_log: list[dict] = []
    exp_polls = 0

    def log_message(self, format, *args):  # noqa: A002
        return

    def _send(self, code: int, body):
        raw = json.dumps(body, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def _record(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        body_raw = self.rfile.read(length).decode("utf-8") if length > 0 else ""
        body = json.loads(body_raw) if body_raw else None
        parsed = urlparse(self.path)
        entry = {
            "method": self.command,
            "path": parsed.path,
            "query": parse_qs(parsed.query),
            "body": body,
        }
        self.__class__.requests_log.append(entry)
        return parsed, body

    def do_GET(self):
        parsed, _ = self._record()
        if parsed.path == "/doraeval/health":
            return self._send(200, {"status": "ok", "service": "doraeval"})
        if parsed.path == "/doraeval/api/v1/evaluators":
            return self._send(
                200,
                {
                    "items": [
                        {
                            "id": "ev_task_comp",
                            "name": "任务完成度",
                            "metric_key": "task_completion",
                            "category": "L1_OUTCOME",
                            "type": "LLM_JUDGE",
                            "pass_threshold": 0.75,
                            "enabled": True,
                            "config": {"rubric": "old rubric", "cot": True},
                        }
                    ]
                },
            )
        if parsed.path == "/doraeval/api/v1/experiments/exp_skill":
            self.__class__.exp_polls += 1
            status = "RUNNING" if self.__class__.exp_polls == 1 else "COMPLETED"
            return self._send(200, {"id": "exp_skill", "status": status, "summary": {"pass_at_1": 0.9}})
        return self._send(404, {"error": "not found"})

    def do_PUT(self):
        parsed, body = self._record()
        if parsed.path == "/doraeval/api/v1/evaluators/ev_task_comp":
            return self._send(200, body)
        return self._send(404, {"error": "not found"})

    def do_POST(self):
        parsed, body = self._record()
        if parsed.path == "/doraeval/api/v1/traces/tr_err_1/diagnose":
            return self._send(200, {"id": "diag_1", "trace_id": "tr_err_1", "category": "NETWORK_GATEWAY", "mode": body.get("mode")})
        if parsed.path == "/doraeval/api/v1/experiments":
            return self._send(201, {"id": "exp_skill", "status": "RUNNING", "mode": body.get("mode")})
        if parsed.path == "/doraeval/api/v1/experiments/exp_skill/gate-check":
            return self._send(200, {"experiment_id": "exp_skill", "passed": False, "summary": "gate failed"})
        return self._send(404, {"error": "not found"})

    def do_PATCH(self):
        parsed, body = self._record()
        if parsed.path == "/doraeval/api/v1/diagnoses/diag_1":
            return self._send(200, {"id": "diag_1", **body})
        return self._send(404, {"error": "not found"})


class DoraEvalCLITest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = HTTPServer(("127.0.0.1", 0), MockDoraEvalHandler)
        cls.port = cls.server.server_address[1]
        cls.base_url = f"http://127.0.0.1:{cls.port}/doraeval"
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        MockDoraEvalHandler.requests_log.clear()
        MockDoraEvalHandler.exp_polls = 0

    def _run(self, *argv: str):
        buf = io.StringIO()
        with redirect_stdout(buf):
            code = cli.main(["--base-url", self.base_url, *argv])
        return code, json.loads(buf.getvalue())

    def test_health_and_url_normalization(self):
        client = cli.DoraEvalClient(self.base_url + "/api/v1/")
        self.assertEqual(client.base_url, self.base_url)
        code, data = self._run("health")
        self.assertEqual(code, 0)
        self.assertEqual(data["status"], "ok")

    def test_evaluator_safe_partial_update_preserves_existing_fields(self):
        code, data = self._run("evaluators", "update", "ev_task_comp", "--threshold", "0.85", "--rubric", "new rubric")
        self.assertEqual(code, 0)
        self.assertEqual(data["pass_threshold"], 0.85)
        self.assertEqual(data["config"]["rubric"], "new rubric")
        self.assertTrue(data["config"]["cot"])
        self.assertEqual(data["metric_key"], "task_completion")

    def test_execute_diagnose_and_update_status(self):
        code, diag = self._run("exec", "diagnose-trace", "tr_err_1", "--mode", "auto", "--extra-context", "gateway upgrade")
        self.assertEqual(code, 0)
        self.assertEqual(diag["category"], "NETWORK_GATEWAY")
        code2, updated = self._run("diagnoses", "update", "diag_1", "--status", "RESOLVED", "--note", "fixed timeout")
        self.assertEqual(code2, 0)
        self.assertEqual(updated["status"], "RESOLVED")
        self.assertEqual(updated["note"], "fixed timeout")

    def test_execute_skill_pair_experiment_wait_and_gate_fail_exit_code(self):
        code, exp = self._run(
            "exec",
            "run-experiment",
            "--name",
            "Skill A/B",
            "--mode",
            "skill_pair",
            "--dataset-id",
            "ds_1",
            "--target-id",
            "tgt_1",
            "--skill-id",
            "sk_1",
            "--evaluator-ids",
            "ev_task_comp",
            "--wait",
            "--poll-interval",
            "0.01",
        )
        self.assertEqual(code, 0)
        self.assertEqual(exp["status"], "COMPLETED")

        gate_code, gate = self._run("exec", "gate-check", "exp_skill", "--fail-on-gate")
        self.assertEqual(gate_code, 2)
        self.assertFalse(gate["passed"])


if __name__ == "__main__":
    unittest.main()
