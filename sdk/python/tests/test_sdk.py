import http.server
import json
import tempfile
import threading
import unittest
from pathlib import Path

from doraeval import DoraEvalClient


class _TestDoraEvalHandler(http.server.BaseHTTPRequestHandler):
    received_otlp = []
    received_batch = []
    log_reads = 0

    def log_message(self, format, *args):
        return

    def _send_json(self, code: int, data):
        body = json.dumps(data).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path.startswith("/api/v1/traces/"):
            self.__class__.log_reads += 1
            self._send_json(200, {"trace": {"id": "tr_error"}, "entries": [], "revision": self.__class__.log_reads})
        elif self.path.startswith("/api/v1/traces?"):
            self._send_json(200, {"items": [], "total": 0, "query": self.path})
        elif self.path.startswith("/api/v1/prompts/by-slug/support-sys"):
            self._send_json(200, {
                "id": "prm_1", "name": "Support", "slug": "support-sys",
                "active_version": 2, "variables": ["brand"], "content": "Hello DoraEval!"
            })
        elif self.path.startswith("/api/v1/skills/by-slug/code-review/raw"):
            raw = b"---\nname: code-review\n---\n# Check tests"
            self.send_response(200)
            self.send_header("Content-Type", "text/markdown")
            self.end_headers()
            self.wfile.write(raw)
        elif self.path.startswith("/api/v1/skills/by-slug/code-review"):
            self._send_json(200, {
                "id": "sk_1", "name": "Code Review", "slug": "code-review", "version": "1.0.0",
                "description": "Review PR", "category": "dev", "skill_md": "# Check tests",
                "resources": {"scripts/lint.py": "print('ok')"}, "required_tools": ["git"], "enabled": True
            })
        elif self.path.startswith("/api/v1/mcp-servers/export-config"):
            self._send_json(200, {"mcpServers": {"github": {"type": "streamable_http", "url": "https://mcp.example.com"}}})
        elif self.path.startswith("/api/v1/registry/bundle"):
            self._send_json(200, {
                "prompt": {"id": "prm_1", "name": "Support", "slug": "support-sys", "active_version": 2, "active_content": "System Prompt"},
                "skills": [],
                "mcpServers": {"github": {"type": "streamable_http", "url": "https://mcp.example.com"}},
            })
        else:
            self._send_json(404, {"error": "not found"})

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        payload = json.loads(self.rfile.read(length).decode("utf-8"))
        if self.path.startswith("/v1/traces"):
            self.__class__.received_otlp.append(payload)
            self._send_json(200, {"status": "accepted", "ingested_traces": 1})
        elif self.path.startswith("/api/v1/ingest/batch"):
            self.__class__.received_batch.append(payload)
            self._send_json(200, {"ingested_count": 1})
        else:
            self._send_json(404, {"error": "not found"})


class TestDoraEvalPythonSDK(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _TestDoraEvalHandler)
        cls.port = cls.server.server_address[1]
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        _TestDoraEvalHandler.received_otlp.clear()
        _TestDoraEvalHandler.received_batch.clear()

    def test_hosting_and_trace_uploads(self):
        client = DoraEvalClient(base_url=f"http://127.0.0.1:{self.port}", service_name="unit-agent", agent_version="v1.0")

        # 1. Prompt
        p = client.get_prompt("support-sys", variables={"brand": "DoraEval"})
        self.assertEqual(p.content, "Hello DoraEval!")
        self.assertEqual(p.active_version, 2)

        # 2. Skill sync to local dir
        with tempfile.TemporaryDirectory() as tmp:
            files = client.sync_skills_to_dir(["code-review"], target_dir=tmp)
            self.assertEqual(len(files), 2)
            self.assertTrue((Path(tmp) / "code-review" / "SKILL.md").exists())
            self.assertTrue((Path(tmp) / "code-review" / "scripts" / "lint.py").exists())

        # 3. MCP & Bundle
        mcp = client.export_mcp_config()
        self.assertIn("github", mcp["mcpServers"])
        bundle = client.load_bundle(prompt_slug="support-sys", mcp_slugs=["github"])
        self.assertIsNotNone(bundle.prompt)
        self.assertIn("github", bundle.mcp_servers)

        # 4. OTLP Trace with wrapped tool
        with client.trace("OrderAgent", input_data="check order 123") as tr:
            @tr.wrap_tool("lookup_order")
            def lookup(oid: str):
                return {"id": oid, "ok": True}

            with tr.llm("gpt-4o", input_data="plan") as llm_sp:
                llm_sp.set_output("calling lookup_order").set_usage(input_tokens=100, output_tokens=20)
            res = lookup("123")
            tr.set_output(res)

        self.assertEqual(len(_TestDoraEvalHandler.received_otlp), 1)
        spans = _TestDoraEvalHandler.received_otlp[0]["resourceSpans"][0]["scopeSpans"][0]["spans"]
        self.assertEqual(len(spans), 3)  # AGENT + LLM + TOOL

        # 5. Batch Trace
        with client.trace("BatchAgent", input_data="hi", transport="batch") as tr2:
            with tr2.tool("ping") as sp:
                sp.set_output("pong")
            tr2.set_output("done")
        self.assertEqual(len(_TestDoraEvalHandler.received_batch), 1)

    def test_error_context_redaction_and_uncached_queries(self):
        client = DoraEvalClient(base_url=f"http://127.0.0.1:{self.port}")
        with client.trace("Failure", input_data="question", transport="batch") as trace:
            try:
                with trace.tool("provider") as span:
                    span.set_request({"instructions": "complete context", "headers": {"Authorization": "Bearer private-key"}})
                    raise RuntimeError("provider unavailable")
            except RuntimeError:
                pass
        payload = _TestDoraEvalHandler.received_batch[-1]
        raw = json.dumps(payload)
        self.assertNotIn("private-key", raw)
        self.assertIn("complete context", raw)
        self.assertIn("stacktrace", raw)
        self.assertIn("provider unavailable", raw)
        first = client.get_trace_logs("tr_error")
        second = client.get_trace_logs("tr_error")
        self.assertGreater(second["revision"], first["revision"])
        listed = client.list_traces(session_id="session/id", turn_id="turn-id", status="ERROR")
        self.assertIn("turn_id=turn-id", listed["query"])


if __name__ == "__main__":
    unittest.main()
