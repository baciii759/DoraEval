from __future__ import annotations

import atexit
import json
import os
import queue
import threading
import time
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any

from .models import HostedPrompt, HostedSkill, RuntimeBundle, SpanRecord, TraceRecord
from .tracer import TraceContext
from .diagnostics import redact


def _otlp_kv(key: str, value: Any) -> dict[str, Any]:
    if isinstance(value, bool):
        return {"key": key, "value": {"boolValue": value}}
    if isinstance(value, int):
        return {"key": key, "value": {"intValue": str(value)}}
    if isinstance(value, float):
        return {"key": key, "value": {"doubleValue": value}}
    return {"key": key, "value": {"stringValue": json.dumps(value, ensure_ascii=False) if isinstance(value, (dict,list)) else str(value)}}


class DoraEvalClient:
    """
    Official zero-dependency DoraEval Python Client.

    Supports:
      1) Hosted Agent Assets: System Prompts (with TTL cache & variable rendering),
         Skills (SKILL.md + local directory sync), MCP Servers (`mcpServers` export),
         and unified Runtime Bundles.
      2) Multi-Step Trace Uploading: OTLP/HTTP JSON (`/v1/traces`) or Native Batch
         (`/api/v1/ingest/batch`), with optional non-blocking background worker.
    """

    def __init__(
        self,
        base_url: str | None = None,
        project_id: str = "proj_default",
        service_name: str = "python-agent",
        agent_version: str = "v1.0",
        transport: str = "otlp",  # "otlp" | "batch"
        timeout: float = 15.0,
        cache_ttl: float = 60.0,
        async_upload: bool = False,
        headers: dict[str, str] | None = None,
    ):
        raw_url = base_url or os.getenv("DORAEVAL_BASE_URL", "http://localhost:8080")
        self.base_url = raw_url.rstrip("/")
        self.project_id = project_id
        self.service_name = service_name
        self.agent_version = agent_version
        self.transport = transport.lower()
        self.timeout = timeout
        self.cache_ttl = cache_ttl
        self.async_upload = async_upload
        self.headers = dict(headers or {})

        self._cache: dict[str, tuple[float, Any]] = {}
        self._cache_lock = threading.Lock()
        self._queue: queue.Queue[tuple[TraceRecord, str] | None] | None = None
        self._worker: threading.Thread | None = None

        if self.async_upload:
            self._queue = queue.Queue(maxsize=1000)
            self._worker = threading.Thread(target=self._worker_loop, name="doraeval-uploader", daemon=True)
            self._worker.start()
            atexit.register(self.close)

    # ==================== Internal HTTP & Cache ====================

    def _api_url(self, path: str, params: dict[str, str] | None = None) -> str:
        q = {"project_id": self.project_id}
        if params:
            for k, v in params.items():
                if v is not None and v != "":
                    q[k] = str(v)
        qs = urllib.parse.urlencode(q)
        sep = "&" if "?" in path else "?"
        return f"{self.base_url}{path}{sep}{qs}"

    def _request(self, method: str, path: str, body: Any = None, params: dict[str, str] | None = None, raw_text: bool = False) -> Any:
        url = self._api_url(path, params)
        data = None
        hdrs = {"Accept": "application/json", **self.headers}
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode("utf-8")
            hdrs["Content-Type"] = "application/json"
        req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
        with urllib.request.urlopen(req, timeout=self.timeout) as resp:
            content = resp.read().decode("utf-8")
            return content if raw_text else json.loads(content)

    def _cache_get(self, key: str) -> Any | None:
        if self.cache_ttl <= 0:
            return None
        with self._cache_lock:
            entry = self._cache.get(key)
            if entry and time.monotonic() < entry[0]:
                return entry[1]
        return None

    def _cache_set(self, key: str, value: Any) -> None:
        if self.cache_ttl <= 0:
            return
        with self._cache_lock:
            self._cache[key] = (time.monotonic() + self.cache_ttl, value)

    def clear_cache(self) -> None:
        with self._cache_lock:
            self._cache.clear()

    # ==================== 1. Hosted System Prompts ====================

    def get_prompt(
        self,
        slug: str,
        variables: dict[str, str] | None = None,
        force_refresh: bool = False,
    ) -> HostedPrompt:
        """Fetch active System Prompt by slug with optional {{variable}} substitution."""
        params = {f"var_{k}": str(v) for k, v in (variables or {}).items()}
        cache_key = f"prompt:{slug}:{json.dumps(params, sort_keys=True)}"
        if not force_refresh:
            cached = self._cache_get(cache_key)
            if cached is not None:
                return cached
        data = self._request("GET", f"/api/v1/prompts/by-slug/{urllib.parse.quote(slug)}", params=params)
        prompt = HostedPrompt(
            id=data["id"],
            name=data["name"],
            slug=data["slug"],
            active_version=int(data.get("active_version", 1)),
            content=data.get("content", ""),
            variables=list(data.get("variables") or []),
            updated_at=data.get("updated_at", ""),
        )
        self._cache_set(cache_key, prompt)
        return prompt

    # ==================== 2. Hosted Skills (SKILL.md) ====================

    def get_skill(self, slug: str, force_refresh: bool = False) -> HostedSkill:
        """Fetch structured Skill metadata, SKILL.md body, and attached script resources."""
        cache_key = f"skill:{slug}"
        if not force_refresh:
            cached = self._cache_get(cache_key)
            if cached is not None:
                return cached
        data = self._request("GET", f"/api/v1/skills/by-slug/{urllib.parse.quote(slug)}")
        skill = HostedSkill(
            id=data["id"],
            name=data["name"],
            slug=data["slug"],
            version=data.get("version", "1.0.0"),
            description=data.get("description", ""),
            category=data.get("category", "general"),
            skill_md=data.get("skill_md", ""),
            resources=dict(data.get("resources") or {}),
            required_tools=list(data.get("required_tools") or []),
            enabled=bool(data.get("enabled", True)),
        )
        self._cache_set(cache_key, skill)
        return skill

    def get_skill_raw(self, slug: str) -> str:
        """Fetch standard SKILL.md markdown text including YAML frontmatter."""
        return self._request("GET", f"/api/v1/skills/by-slug/{urllib.parse.quote(slug)}/raw", raw_text=True)

    def sync_skills_to_dir(self, slugs: list[str], target_dir: str | Path = ".agent/skills") -> list[Path]:
        """Download hosted skills (SKILL.md + scripts/resources) into a local directory."""
        base = Path(target_dir)
        written: list[Path] = []
        for slug in slugs:
            sk = self.get_skill(slug, force_refresh=True)
            raw_md = self.get_skill_raw(slug)
            skill_dir = base / sk.slug
            skill_dir.mkdir(parents=True, exist_ok=True)
            md_path = skill_dir / "SKILL.md"
            md_path.write_text(raw_md, encoding="utf-8")
            written.append(md_path)
            for rel_path, content in sk.resources.items():
                clean_rel = Path(rel_path.lstrip("/\\"))
                res_file = (skill_dir / clean_rel).resolve()
                if not str(res_file).startswith(str(skill_dir.resolve())):
                    continue
                res_file.parent.mkdir(parents=True, exist_ok=True)
                res_file.write_text(content, encoding="utf-8")
                written.append(res_file)
        return written

    # ==================== 3. Hosted MCP Servers ====================

    def export_mcp_config(self, slugs: list[str] | None = None, save_path: str | Path | None = None) -> dict[str, Any]:
        """Export standard {'mcpServers': {...}} client config JSON."""
        params = {"slugs": ",".join(slugs)} if slugs else None
        cfg = self._request("GET", "/api/v1/mcp-servers/export-config", params=params)
        if save_path is not None:
            p = Path(save_path)
            p.parent.mkdir(parents=True, exist_ok=True)
            p.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
        return cfg

    # ==================== 4. Combined Runtime Bundle ====================

    def load_bundle(
        self,
        prompt_slug: str | None = None,
        skill_slugs: list[str] | None = None,
        mcp_slugs: list[str] | None = None,
        force_refresh: bool = False,
    ) -> RuntimeBundle:
        """Load System Prompt + Skills + MCP Server configs in a single HTTP roundtrip."""
        params: dict[str, str] = {}
        if prompt_slug:
            params["prompt_slug"] = prompt_slug
        if skill_slugs:
            params["skill_slugs"] = ",".join(skill_slugs)
        if mcp_slugs:
            params["mcp_slugs"] = ",".join(mcp_slugs)
        cache_key = f"bundle:{json.dumps(params, sort_keys=True)}"
        if not force_refresh:
            cached = self._cache_get(cache_key)
            if cached is not None:
                return cached
        data = self._request("GET", "/api/v1/registry/bundle", params=params)
        p_raw = data.get("prompt")
        prompt = None
        if p_raw:
            prompt = HostedPrompt(
                id=p_raw["id"],
                name=p_raw["name"],
                slug=p_raw["slug"],
                active_version=int(p_raw.get("active_version", 1)),
                content=p_raw.get("active_content", ""),
                variables=list(p_raw.get("variables") or []),
                updated_at=p_raw.get("updated_at", ""),
            )
        skills = [
            HostedSkill(
                id=s["id"],
                name=s["name"],
                slug=s["slug"],
                version=s.get("version", "1.0.0"),
                description=s.get("description", ""),
                category=s.get("category", "general"),
                skill_md=s.get("skill_md", ""),
                resources=dict(s.get("resources") or {}),
                required_tools=list(s.get("required_tools") or []),
                enabled=bool(s.get("enabled", True)),
            )
            for s in (data.get("skills") or [])
        ]
        bundle = RuntimeBundle(
            prompt=prompt,
            skills=skills,
            mcp_servers=dict(data.get("mcpServers") or {}),
            generated_at=data.get("generated_at", ""),
        )
        self._cache_set(cache_key, bundle)
        return bundle

    def get_trace(self, trace_id: str) -> dict[str, Any]:
        return self._request("GET", "/api/v1/traces/" + urllib.parse.quote(trace_id, safe=""))

    def get_trace_logs(self, trace_id: str) -> dict[str, Any]:
        return self._request("GET", "/api/v1/traces/" + urllib.parse.quote(trace_id, safe="") + "/logs")

    def list_traces(self, *, session_id: str = "", turn_id: str = "", status: str = "", limit: int = 50, offset: int = 0) -> dict[str, Any]:
        return self._request("GET", "/api/v1/traces", params={"session_id": session_id, "turn_id": turn_id, "status": status, "limit": str(limit), "offset": str(offset)})

    # ==================== 5. Multi-Step Trace & Score Uploading ====================

    def trace(
        self,
        name: str,
        input_data: Any = "",
        agent_version: str = "",
        session_id: str = "",
        user_id: str = "",
        tags: list[str] | None = None,
        metadata: dict[str, Any] | None = None,
        transport: str | None = None,
        auto_flush: bool = True,
    ) -> TraceContext:
        """Start a new multi-step Agent Trace context manager."""
        return TraceContext(
            client=self,
            name=name,
            agent_version=agent_version or self.agent_version,
            session_id=session_id,
            user_id=user_id,
            input_data=input_data,
            tags=tags,
            metadata=metadata,
            transport=transport,
            auto_flush=auto_flush,
        )

    def upload_trace(self, trace: TraceRecord, transport: str | None = None) -> dict[str, Any] | None:
        mode = (transport or self.transport).lower()
        if self.async_upload and self._queue is not None:
            try:
                self._queue.put_nowait((trace, mode))
            except queue.Full:
                pass
            return None
        return self._send_trace_sync(trace, mode)

    def _send_trace_sync(self, trace: TraceRecord, mode: str) -> dict[str, Any]:
        if mode == "batch":
            return self._upload_batch(trace)
        return self._upload_otlp(trace)

    def _upload_otlp(self, trace: TraceRecord) -> dict[str, Any]:
        spans_json = []
        for sp in trace.spans:
            attrs = [
                _otlp_kv("openinference.span.kind", "CHAIN" if sp.type == "PLAN" else sp.type),
            ]
            if sp.type == "LLM":
                attrs.append(_otlp_kv("gen_ai.operation.name", "chat"))
            elif sp.type == "TOOL":
                attrs.append(_otlp_kv("gen_ai.operation.name", "execute_tool"))
                attrs.append(_otlp_kv("gen_ai.tool.name", sp.name))
            elif sp.type == "AGENT":
                attrs.append(_otlp_kv("gen_ai.operation.name", "invoke_agent"))
            if sp.model:
                attrs.append(_otlp_kv("gen_ai.request.model", sp.model))
            if sp.provider:
                attrs.append(_otlp_kv("gen_ai.provider.name", sp.provider))
            if sp.input:
                attrs.append(_otlp_kv("input.value", sp.input))
            if sp.output:
                attrs.append(_otlp_kv("output.value", sp.output))
            if sp.input_tokens:
                attrs.append(_otlp_kv("gen_ai.usage.input_tokens", sp.input_tokens))
            if sp.output_tokens:
                attrs.append(_otlp_kv("gen_ai.usage.output_tokens", sp.output_tokens))
            for k, v in sp.attributes.items():
                if v is not None and v != "":
                    attrs.append(_otlp_kv(k, v))

            spans_json.append(
                {
                    "traceId": trace.id,
                    "spanId": sp.id,
                    "parentSpanId": sp.parent_observation_id,
                    "name": sp.name,
                    "startTimeUnixNano": str(sp.start_ns),
                    "endTimeUnixNano": str(sp.end_ns or sp.start_ns),
                    "status": {"code": 2 if sp.status == "ERROR" else 1, "message": sp.status_message},
                    "attributes": attrs,
                }
            )

        payload = {
            "resourceSpans": [
                {
                    "resource": {
                        "attributes": [
                            _otlp_kv("service.name", self.service_name),
                            _otlp_kv("service.version", trace.agent_version or self.agent_version),
                        ]
                    },
                    "scopeSpans": [{"scope": {"name": "doraeval-python-sdk"}, "spans": spans_json}],
                }
            ]
        }
        return self._request("POST", "/v1/traces", body=redact(payload))

    def _upload_batch(self, trace: TraceRecord) -> dict[str, Any]:
        obs_list = [
            {
                "id": sp.id,
                "parent_observation_id": sp.parent_observation_id,
                "type": sp.type,
                "name": sp.name,
                "model": sp.model,
                "provider": sp.provider,
                "input": sp.input,
                "output": sp.output,
                "attributes": sp.attributes,
                "status": sp.status,
                "status_message": sp.status_message,
                "latency_ms": sp.latency_ms,
                "ttft_ms": sp.ttft_ms,
                "input_tokens": sp.input_tokens,
                "output_tokens": sp.output_tokens,
                "cost_usd": sp.cost_usd,
            }
            for sp in trace.spans
        ]
        payload = {
            "traces": [
                {
                    "id": trace.id,
                    "name": trace.name,
                    "agent_version": trace.agent_version or self.agent_version,
                    "session_id": trace.session_id,
                    "user_id": trace.user_id,
                    "input": trace.input,
                    "output": trace.output,
                    "status": trace.status,
                    "tags": trace.tags,
                    "metadata": trace.metadata,
                    "observations": obs_list,
                }
            ]
        }
        return self._request("POST", "/api/v1/ingest/batch", body=redact(payload))

    def submit_score(
        self,
        trace_id: str,
        name: str,
        value: float,
        passed: bool = True,
        reasoning: str = "",
        source: str = "AUTO_RULE",
    ) -> dict[str, Any]:
        """Attach a custom evaluation score to an existing Trace."""
        return self._request(
            "POST",
            "/api/v1/scores",
            body={
                "trace_id": trace_id,
                "name": name,
                "value_numeric": value,
                "passed": passed,
                "reasoning": reasoning,
                "source": source,
            },
        )

    def _worker_loop(self) -> None:
        assert self._queue is not None
        while True:
            item = self._queue.get()
            if item is None:
                self._queue.task_done()
                break
            trace, mode = item
            try:
                self._send_trace_sync(trace, mode)
            except Exception:
                pass
            finally:
                self._queue.task_done()

    def flush(self) -> None:
        """Block until all queued async traces have been uploaded."""
        if self._queue is not None:
            self._queue.join()

    def close(self) -> None:
        """Flush pending async traces and stop the background uploader thread."""
        if self._queue is not None and self._worker is not None and self._worker.is_alive():
            self._queue.put(None)
            self._worker.join(timeout=5.0)
