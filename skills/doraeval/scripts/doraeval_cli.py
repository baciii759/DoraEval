#!/usr/bin/env python3
"""DoraEval Official Skill CLI (Zero third-party dependencies, Python 3 stdlib only).

Supports Query, Edit, and Execute workflows against any DoraEval instance.

Environment variables:
  DORAEVAL_BASE_URL      Base URL (e.g. https://<YOUR_DOMAIN>/doraeval or http://localhost:8080)
  DORAEVAL_PROJECT_ID    Default project_id (default: proj_default)
  DORAEVAL_INSECURE_TLS  Set to 1/true to skip TLS certificate verification (self-signed certs)
  DORAEVAL_API_TOKEN     Optional Bearer token if fronted by an auth gateway
"""

from __future__ import annotations

import argparse
import json
import os
import ssl
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from typing import Any


class DoraEvalError(RuntimeError):
    def __init__(self, message: str, status_code: int = 0, body: Any = None):
        super().__init__(message)
        self.status_code = status_code
        self.body = body


class DoraEvalClient:
    def __init__(
        self,
        base_url: str,
        project_id: str = "proj_default",
        insecure_tls: bool = False,
        timeout: float = 60.0,
        api_token: str = "",
    ):
        raw = (base_url or "").strip().rstrip("/")
        if raw.endswith("/api/v1"):
            raw = raw[: -len("/api/v1")]
        if not raw:
            raise DoraEvalError("Missing base URL: set DORAEVAL_BASE_URL or pass --base-url")
        self.base_url = raw
        self.project_id = project_id or "proj_default"
        self.timeout = timeout
        self.api_token = api_token
        self.ssl_ctx = ssl._create_unverified_context() if insecure_tls else None

    def _build_url(self, path: str, query: dict[str, Any] | None = None, include_project: bool = True) -> str:
        p = path if path.startswith("/") else "/" + path
        params: dict[str, str] = {}
        if include_project and p.startswith("/api/v1") and self.project_id:
            params["project_id"] = self.project_id
        if query:
            for k, v in query.items():
                if v is None or v == "":
                    continue
                if isinstance(v, bool):
                    params[k] = "true" if v else "false"
                else:
                    params[k] = str(v)
        qs = urllib.parse.urlencode(params)
        return f"{self.base_url}{p}" + (f"?{qs}" if qs else "")

    def request(
        self,
        method: str,
        path: str,
        *,
        query: dict[str, Any] | None = None,
        body: Any = None,
        expect_text: bool = False,
        include_project: bool = True,
    ) -> Any:
        url = self._build_url(path, query=query, include_project=include_project)
        headers = {"Accept": "*/*" if expect_text else "application/json"}
        if self.api_token:
            headers["Authorization"] = f"Bearer {self.api_token}"
        data: bytes | None = None
        if body is not None:
            headers["Content-Type"] = "application/json; charset=utf-8"
            data = json.dumps(body, ensure_ascii=False).encode("utf-8")

        req = urllib.request.Request(url, data=data, headers=headers, method=method.upper())
        try:
            with urllib.request.urlopen(req, timeout=self.timeout, context=self.ssl_ctx) as resp:
                raw = resp.read().decode("utf-8", errors="replace")
                if expect_text:
                    return raw
                if not raw.strip():
                    return {}
                try:
                    return json.loads(raw)
                except json.JSONDecodeError:
                    return {"raw": raw}
        except urllib.error.HTTPError as exc:
            err_raw = exc.read().decode("utf-8", errors="replace") if exc.fp else str(exc)
            try:
                parsed = json.loads(err_raw)
            except Exception:
                parsed = err_raw
            raise DoraEvalError(f"HTTP {exc.code} {method.upper()} {path}: {parsed}", status_code=exc.code, body=parsed) from exc
        except urllib.error.URLError as exc:
            raise DoraEvalError(f"Connection failed for {url}: {exc.reason}") from exc


def parse_bool_flag(value: str | None) -> bool | None:
    if value is None:
        return None
    low = value.strip().lower()
    if low in ("1", "true", "yes", "on"):
        return True
    if low in ("0", "false", "no", "off"):
        return False
    raise argparse.ArgumentTypeError(f"invalid boolean value: {value}")


def parse_csv(value: str | None) -> list[str]:
    if not value:
        return []
    return [part.strip() for part in value.split(",") if part.strip()]


def load_json_arg(raw: str | None, file_path: str | None = None) -> Any:
    if file_path:
        with open(file_path, "r", encoding="utf-8") as f:
            return json.load(f)
    if raw is not None and raw.strip() != "":
        return json.loads(raw)
    return None


def read_text_arg(inline: str | None, file_path: str | None) -> str | None:
    if file_path:
        with open(file_path, "r", encoding="utf-8") as f:
            return f.read()
    return inline


def emit(data: Any, *, raw_text: bool = False) -> None:
    if raw_text:
        sys.stdout.write(str(data))
        if not str(data).endswith("\n"):
            sys.stdout.write("\n")
        return
    sys.stdout.write(json.dumps(data, ensure_ascii=False, indent=2) + "\n")


# --- Subcommand Handlers ---


def cmd_health(client: DoraEvalClient, _args: argparse.Namespace) -> int:
    emit(client.request("GET", "/health", include_project=False))
    return 0


def cmd_analytics(client: DoraEvalClient, args: argparse.Namespace) -> int:
    emit(client.request("GET", f"/api/v1/analytics/{args.metric}"))
    return 0


def cmd_traces(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        q = {
            "search": args.search,
            "status": args.status,
            "has_loop": args.has_loop,
            "tool": args.tool,
            "agent_version": args.agent_version,
            "session_id": args.session_id,
            "turn_id": args.turn_id,
            "limit": args.limit,
            "offset": args.offset,
        }
        emit(client.request("GET", "/api/v1/traces", query=q))
    elif act == "get":
        emit(client.request("GET", f"/api/v1/traces/{args.id}"))
    elif act == "logs":
        emit(client.request("GET", f"/api/v1/traces/{args.id}/logs"))
    elif act == "graph":
        emit(client.request("GET", f"/api/v1/traces/{args.id}/graph"))
    elif act == "diagnoses":
        emit(client.request("GET", f"/api/v1/traces/{args.id}/diagnoses"))
    return 0


def cmd_sessions(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        q = {
            "search": args.search,
            "status": args.status,
            "has_loop": args.has_loop,
            "agent_version": args.agent_version,
            "min_turns": args.min_turns,
            "limit": args.limit,
            "offset": args.offset,
        }
        emit(client.request("GET", "/api/v1/sessions", query=q))
    elif act == "get":
        emit(client.request("GET", f"/api/v1/sessions/{urllib.parse.quote(args.session_id, safe='')}"))
    return 0


def cmd_diagnoses(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        q = {
            "trace_id": args.trace_id,
            "status": args.status,
            "category": args.category,
            "severity": args.severity,
            "search": args.search,
            "limit": args.limit,
        }
        emit(client.request("GET", "/api/v1/diagnoses", query=q))
    elif act == "update":
        payload: dict[str, Any] = {}
        if args.status:
            payload["status"] = args.status.upper()
        if args.note is not None:
            payload["note"] = args.note
        if not payload:
            raise DoraEvalError("Provide at least one of --status or --note")
        emit(client.request("PATCH", f"/api/v1/diagnoses/{args.id}", body=payload))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/diagnoses/{args.id}"))
    return 0


def cmd_scores(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        q = {
            "metric": args.metric,
            "source": args.source,
            "passed": args.passed,
            "search": args.search,
            "limit": args.limit,
        }
        emit(client.request("GET", "/api/v1/scores", query=q))
    elif act == "create":
        payload = {
            "trace_id": args.trace_id,
            "name": args.metric,
            "value_numeric": args.score,
            "passed": args.passed if args.passed is not None else args.score >= 0.7,
            "reasoning": args.reasoning or "",
            "source": args.source or "HUMAN",
            "author": args.author or "doraeval_skill",
        }
        emit(client.request("POST", "/api/v1/scores", body=payload))
    elif act == "export-human":
        text = client.request("GET", "/api/v1/scores/human-export", expect_text=True)
        if args.output:
            with open(args.output, "w", encoding="utf-8") as f:
                f.write(text)
            emit({"exported_to": args.output, "lines": len([ln for ln in text.splitlines() if ln.strip()])})
        else:
            emit(text, raw_text=True)
    return 0


def cmd_datasets(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/datasets"))
    elif act == "get":
        emit(client.request("GET", f"/api/v1/datasets/{args.id}"))
    elif act == "create":
        payload = {
            "name": args.name,
            "description": args.description or "",
            "version": args.version or "v1.0",
            "tags": parse_csv(args.tags),
        }
        emit(client.request("POST", "/api/v1/datasets", body=payload))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/datasets/{args.id}"))
    elif act == "add-item":
        payload: dict[str, Any] = {
            "input": args.input,
            "expected_output": args.expected or "",
            "expected_trajectory": parse_csv(args.trajectory),
        }
        spec = load_json_arg(args.spec_json)
        if spec is not None:
            payload["spec"] = spec
        meta = load_json_arg(args.metadata_json)
        if meta is not None:
            payload["metadata"] = meta
        emit(client.request("POST", f"/api/v1/datasets/{args.dataset_id}/items", body=payload))
    elif act == "update-item":
        # Safe read-before-write merge
        items_resp = client.request("GET", f"/api/v1/datasets/{args.dataset_id}/items")
        existing = next((it for it in items_resp.get("items", []) if it.get("id") == args.item_id), None)
        if existing is None:
            raise DoraEvalError(f"Dataset item not found: {args.item_id}")
        merged = dict(existing)
        if args.input is not None:
            merged["input"] = args.input
        if args.expected is not None:
            merged["expected_output"] = args.expected
        if args.trajectory is not None:
            merged["expected_trajectory"] = parse_csv(args.trajectory)
        if args.spec_json is not None:
            spec_patch = load_json_arg(args.spec_json)
            cur_spec = dict(merged.get("spec") or {})
            if isinstance(spec_patch, dict):
                cur_spec.update(spec_patch)
            merged["spec"] = cur_spec
        if args.metadata_json is not None:
            merged["metadata"] = load_json_arg(args.metadata_json)
        emit(client.request("PUT", f"/api/v1/datasets/{args.dataset_id}/items/{args.item_id}", body=merged))
    elif act == "delete-item":
        emit(client.request("DELETE", f"/api/v1/datasets/{args.dataset_id}/items/{args.item_id}"))
    elif act == "import":
        jsonl_text = read_text_arg(args.jsonl, args.file)
        if not jsonl_text:
            raise DoraEvalError("Provide --file or --jsonl")
        emit(client.request("POST", f"/api/v1/datasets/{args.dataset_id}/import", body={"jsonl": jsonl_text}))
    return 0


def cmd_evaluators(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/evaluators"))
    elif act == "calibration":
        emit(client.request("GET", f"/api/v1/evaluators/{args.id}/calibration"))
    elif act == "create":
        cfg = load_json_arg(args.config_json) or {}
        if args.rubric is not None:
            cfg["rubric"] = args.rubric
        if args.mode is not None:
            cfg["mode"] = args.mode
        if args.webhook_url is not None:
            cfg["webhook_url"] = args.webhook_url
        payload = {
            "name": args.name,
            "metric_key": args.metric_key,
            "category": args.category,
            "type": args.type,
            "description": args.description or "",
            "pass_threshold": args.threshold,
            "config": cfg,
        }
        emit(client.request("POST", "/api/v1/evaluators", body=payload))
    elif act == "update":
        # Safe read-before-write merge so PUT never drops existing fields
        all_evs = client.request("GET", "/api/v1/evaluators").get("items", [])
        existing = next((e for e in all_evs if e.get("id") == args.id), None)
        if existing is None:
            raise DoraEvalError(f"Evaluator not found: {args.id}")
        merged = dict(existing)
        cfg = dict(merged.get("config") or {})
        if args.name is not None:
            merged["name"] = args.name
        if args.description is not None:
            merged["description"] = args.description
        if args.category is not None:
            merged["category"] = args.category
        if args.threshold is not None:
            merged["pass_threshold"] = args.threshold
        if args.enabled is not None:
            merged["enabled"] = args.enabled
        if args.rubric is not None:
            cfg["rubric"] = args.rubric
        if args.mode is not None:
            cfg["mode"] = args.mode
        if args.webhook_url is not None:
            cfg["webhook_url"] = args.webhook_url
        if args.config_json is not None:
            cfg.update(load_json_arg(args.config_json) or {})
        merged["config"] = cfg
        emit(client.request("PUT", f"/api/v1/evaluators/{args.id}", body=merged))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/evaluators/{args.id}"))
    return 0


def cmd_experiments(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/experiments"))
    elif act == "get":
        emit(client.request("GET", f"/api/v1/experiments/{args.id}"))
    elif act == "runs":
        emit(client.request("GET", f"/api/v1/experiments/{args.id}/runs"))
    elif act == "snapshot":
        emit(client.request("GET", f"/api/v1/experiments/{args.id}/snapshot"))
    elif act == "compare":
        emit(client.request("GET", "/api/v1/experiments/compare", query={"ids": f"{args.baseline_id},{args.candidate_id}"}))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/experiments/{args.id}"))
    return 0


def cmd_prompts(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/prompts"))
    elif act == "get":
        emit(client.request("GET", f"/api/v1/prompts/{args.id}"))
    elif act == "by-slug":
        q = {}
        for item in args.var or []:
            if "=" in item:
                k, v = item.split("=", 1)
                q[f"var_{k}"] = v
        emit(client.request("GET", f"/api/v1/prompts/by-slug/{args.slug}", query=q))
    elif act == "create":
        content = read_text_arg(args.content, args.content_file)
        if not content:
            raise DoraEvalError("Provide --content or --content-file")
        payload = {
            "name": args.name,
            "slug": args.slug or "",
            "description": args.description or "",
            "tags": parse_csv(args.tags),
            "content": content,
            "model_hint": args.model_hint or "",
            "commit_message": args.commit or "initial version",
        }
        emit(client.request("POST", "/api/v1/prompts", body=payload))
    elif act == "add-version":
        content = read_text_arg(args.content, args.content_file)
        if not content:
            raise DoraEvalError("Provide --content or --content-file")
        payload = {
            "content": content,
            "model_hint": args.model_hint or "",
            "commit_message": args.commit or "",
            "activate": bool(args.activate),
        }
        emit(client.request("POST", f"/api/v1/prompts/{args.id}/versions", body=payload))
    elif act == "activate":
        emit(client.request("POST", f"/api/v1/prompts/{args.id}/activate", body={"version": args.version}))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/prompts/{args.id}"))
    return 0


def cmd_skills(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/skills"))
    elif act == "by-slug":
        emit(client.request("GET", f"/api/v1/skills/by-slug/{args.slug}"))
    elif act == "raw":
        emit(client.request("GET", f"/api/v1/skills/by-slug/{args.slug}/raw", expect_text=True), raw_text=True)
    elif act == "create":
        skill_md = read_text_arg(args.skill_md, args.skill_md_file)
        if not skill_md:
            raise DoraEvalError("Provide --skill-md or --skill-md-file")
        payload = {
            "name": args.name,
            "slug": args.slug or "",
            "version": args.version or "1.0.0",
            "description": args.description or "",
            "category": args.category or "general",
            "tags": parse_csv(args.tags),
            "skill_md": skill_md,
            "resources": load_json_arg(args.resources_json) or {},
            "required_tools": parse_csv(args.required_tools),
        }
        emit(client.request("POST", "/api/v1/skills", body=payload))
    elif act == "update":
        all_sk = client.request("GET", "/api/v1/skills").get("items", [])
        existing = next((s for s in all_sk if s.get("id") == args.id), None)
        if existing is None:
            raise DoraEvalError(f"Skill not found: {args.id}")
        merged = dict(existing)
        if args.name is not None:
            merged["name"] = args.name
        if args.slug is not None:
            merged["slug"] = args.slug
        if args.version is not None:
            merged["version"] = args.version
        if args.description is not None:
            merged["description"] = args.description
        if args.category is not None:
            merged["category"] = args.category
        if args.tags is not None:
            merged["tags"] = parse_csv(args.tags)
        md = read_text_arg(args.skill_md, args.skill_md_file)
        if md is not None:
            merged["skill_md"] = md
        if args.resources_json is not None:
            merged["resources"] = load_json_arg(args.resources_json)
        if args.required_tools is not None:
            merged["required_tools"] = parse_csv(args.required_tools)
        if args.enabled is not None:
            merged["enabled"] = args.enabled
        emit(client.request("PUT", f"/api/v1/skills/{args.id}", body=merged))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/skills/{args.id}"))
    return 0


def cmd_mcp(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/mcp-servers"))
    elif act == "export-config":
        emit(client.request("GET", "/api/v1/mcp-servers/export-config", query={"slugs": args.slugs}))
    elif act == "create":
        payload = {
            "name": args.name,
            "slug": args.slug or "",
            "version": args.version or "1.0.0",
            "description": args.description or "",
            "transport": args.transport or "streamable_http",
            "endpoint_url": args.endpoint_url or "",
            "command": args.command or "",
            "args": parse_csv(args.cmd_args),
            "headers": load_json_arg(args.headers_json) or {},
            "env": load_json_arg(args.env_json) or {},
        }
        emit(client.request("POST", "/api/v1/mcp-servers", body=payload))
    elif act == "update":
        all_m = client.request("GET", "/api/v1/mcp-servers").get("items", [])
        existing = next((m for m in all_m if m.get("id") == args.id), None)
        if existing is None:
            raise DoraEvalError(f"MCP Server not found: {args.id}")
        merged = dict(existing)
        if args.name is not None:
            merged["name"] = args.name
        if args.description is not None:
            merged["description"] = args.description
        if args.endpoint_url is not None:
            merged["endpoint_url"] = args.endpoint_url
        if args.transport is not None:
            merged["transport"] = args.transport
        if args.enabled is not None:
            merged["enabled"] = args.enabled
        if args.headers_json is not None:
            merged["headers"] = load_json_arg(args.headers_json)
        emit(client.request("PUT", f"/api/v1/mcp-servers/{args.id}", body=merged))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/mcp-servers/{args.id}"))
    return 0


def cmd_registry(client: DoraEvalClient, args: argparse.Namespace) -> int:
    q = {
        "prompt_slug": args.prompt_slug,
        "skill_slugs": args.skill_slugs,
        "mcp_slugs": args.mcp_slugs,
    }
    emit(client.request("GET", "/api/v1/registry/bundle", query=q))
    return 0


def cmd_targets(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/targets"))
    elif act == "create":
        payload = {
            "name": args.name,
            "type": args.type,
            "endpoint_url": args.endpoint_url,
            "model": args.model or "",
            "prompt_version": args.prompt_version or "v1.0",
            "system_prompt": read_text_arg(args.system_prompt, args.system_prompt_file) or "",
            "config": load_json_arg(args.config_json) or {},
        }
        emit(client.request("POST", "/api/v1/targets", body=payload))
    elif act == "update":
        all_t = client.request("GET", "/api/v1/targets").get("items", [])
        existing = next((t for t in all_t if t.get("id") == args.id), None)
        if existing is None:
            raise DoraEvalError(f"Target not found: {args.id}")
        merged = dict(existing)
        if args.name is not None:
            merged["name"] = args.name
        if args.endpoint_url is not None:
            merged["endpoint_url"] = args.endpoint_url
        if args.model is not None:
            merged["model"] = args.model
        if args.prompt_version is not None:
            merged["prompt_version"] = args.prompt_version
        sp = read_text_arg(args.system_prompt, args.system_prompt_file)
        if sp is not None:
            merged["system_prompt"] = sp
        if args.config_json is not None:
            cfg = dict(merged.get("config") or {})
            cfg.update(load_json_arg(args.config_json) or {})
            merged["config"] = cfg
        emit(client.request("PUT", f"/api/v1/targets/{args.id}", body=merged))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/targets/{args.id}"))
    return 0


def cmd_online_rules(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "list":
        emit(client.request("GET", "/api/v1/online-rules"))
    elif act == "create":
        payload = {
            "name": args.name,
            "enabled": True if args.enabled is None else args.enabled,
            "sample_rate": args.sample_rate,
            "filter_agent_version": args.agent_version or "",
            "filter_status": args.status or "",
            "evaluator_ids": parse_csv(args.evaluator_ids),
            "alert_threshold": args.alert_threshold,
        }
        emit(client.request("POST", "/api/v1/online-rules", body=payload))
    elif act == "update":
        all_r = client.request("GET", "/api/v1/online-rules").get("items", [])
        existing = next((r for r in all_r if r.get("id") == args.id), None)
        if existing is None:
            raise DoraEvalError(f"Online rule not found: {args.id}")
        merged = dict(existing)
        if args.name is not None:
            merged["name"] = args.name
        if args.enabled is not None:
            merged["enabled"] = args.enabled
        if args.sample_rate is not None:
            merged["sample_rate"] = args.sample_rate
        if args.agent_version is not None:
            merged["filter_agent_version"] = args.agent_version
        if args.status is not None:
            merged["filter_status"] = args.status
        if args.evaluator_ids is not None:
            merged["evaluator_ids"] = parse_csv(args.evaluator_ids)
        if args.alert_threshold is not None:
            merged["alert_threshold"] = args.alert_threshold
        emit(client.request("PUT", f"/api/v1/online-rules/{args.id}", body=merged))
    elif act == "delete":
        emit(client.request("DELETE", f"/api/v1/online-rules/{args.id}"))
    return 0


def cmd_annotations(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "queues":
        emit(client.request("GET", "/api/v1/annotation-queues"))
    elif act == "create-queue":
        payload = {
            "name": args.name,
            "description": args.description or "",
            "rubric_metrics": parse_csv(args.metrics),
        }
        emit(client.request("POST", "/api/v1/annotation-queues", body=payload))
    elif act == "tasks":
        emit(client.request("GET", f"/api/v1/annotation-queues/{args.queue_id}/tasks"))
    elif act == "submit":
        payload = {
            "status": args.status or "COMPLETED",
            "rubric_scores": load_json_arg(args.scores_json) or {},
            "passed": bool(args.passed),
            "corrected_output": args.corrected_output or "",
            "notes": args.notes or "",
            "promote_dataset_id": args.promote_dataset_id or "",
        }
        emit(client.request("POST", f"/api/v1/annotation-tasks/{args.task_id}/submit", body=payload))
    return 0


def cmd_judge(client: DoraEvalClient, args: argparse.Namespace) -> int:
    if args.action == "get":
        emit(client.request("GET", "/api/v1/settings/judge"))
        return 0
    existing = client.request("GET", "/api/v1/settings/judge")
    payload = dict(existing)
    if args.provider:
        payload["provider"] = args.provider
    if args.base_url:
        payload["base_url"] = args.base_url
    if args.model:
        payload["model"] = args.model
    if args.api_key_env:
        key_val = os.environ.get(args.api_key_env, "").strip()
        if not key_val:
            raise DoraEvalError(f"Environment variable {args.api_key_env} is empty or unset")
        payload["api_key"] = key_val
        payload["has_api_key"] = True
    emit(client.request("PUT", "/api/v1/settings/judge", body=payload))
    return 0


def _wait_experiment(client: DoraEvalClient, exp_id: str, poll_interval: float, max_wait: float) -> dict[str, Any]:
    deadline = time.monotonic() + max_wait
    while True:
        exp = client.request("GET", f"/api/v1/experiments/{exp_id}")
        status = str(exp.get("status", "")).upper()
        if status in ("COMPLETED", "FAILED"):
            return exp
        if time.monotonic() >= deadline:
            raise DoraEvalError(f"Timed out waiting for experiment {exp_id} (last status: {status})")
        time.sleep(poll_interval)


def cmd_exec(client: DoraEvalClient, args: argparse.Namespace) -> int:
    act = args.action
    if act == "evaluate-trace":
        payload: dict[str, Any] = {}
        if args.evaluator_ids:
            payload["evaluator_ids"] = parse_csv(args.evaluator_ids)
        if args.expected:
            payload["expected_output"] = args.expected
        if args.trajectory:
            payload["expected_trajectory"] = parse_csv(args.trajectory)
        spec = load_json_arg(args.spec_json)
        if spec is not None:
            payload["spec"] = spec
        emit(client.request("POST", f"/api/v1/traces/{args.trace_id}/evaluate", body=payload))
    elif act == "evaluate-session":
        payload = {}
        if args.evaluator_ids:
            payload["evaluator_ids"] = parse_csv(args.evaluator_ids)
        emit(client.request("POST", f"/api/v1/sessions/{urllib.parse.quote(args.session_id, safe='')}/evaluate", body=payload))
    elif act == "diagnose-trace":
        payload = {"mode": args.mode or "auto", "extra_context": args.extra_context or ""}
        emit(client.request("POST", f"/api/v1/traces/{args.trace_id}/diagnose", body=payload))
    elif act == "promote-trace":
        payload = {
            "target": args.target,
            "dataset_id": args.dataset_id or "",
            "queue_id": args.queue_id or "",
            "expected_output": args.expected or "",
        }
        emit(client.request("POST", f"/api/v1/traces/{args.trace_id}/promote", body=payload))
    elif act == "dry-run":
        payload = {
            "input": args.input or "",
            "actual_output": args.actual or "",
            "expected_output": args.expected or "",
            "expected_trajectory": parse_csv(args.expected_tools),
            "actual_tools": parse_csv(args.actual_tools),
        }
        spec = load_json_arg(args.spec_json)
        if spec is not None:
            payload["spec"] = spec
        emit(client.request("POST", f"/api/v1/evaluators/{args.evaluator_id}/dry-run", body=payload))
    elif act == "run-experiment":
        payload = {
            "name": args.name,
            "description": args.description or "",
            "mode": args.mode,
            "dataset_id": args.dataset_id,
            "target_id": args.target_id or "",
            "skill_id": args.skill_id or "",
            "evaluator_ids": parse_csv(args.evaluator_ids),
            "trials_per_item": args.trials,
            "auto_run": not args.no_auto_run,
        }
        policy = load_json_arg(args.policy_json)
        if policy is not None:
            payload["policy"] = policy
        created = client.request("POST", "/api/v1/experiments", body=payload)
        if args.wait and payload["auto_run"]:
            final_exp = _wait_experiment(client, created["id"], args.poll_interval, args.max_wait)
            emit(final_exp)
            return 0 if str(final_exp.get("status", "")).upper() == "COMPLETED" else 1
        emit(created)
    elif act == "trigger-experiment":
        if args.sync:
            emit(client.request("POST", f"/api/v1/experiments/{args.experiment_id}/run", query={"sync": "true"}))
        else:
            res = client.request("POST", f"/api/v1/experiments/{args.experiment_id}/run")
            if args.wait:
                final_exp = _wait_experiment(client, args.experiment_id, args.poll_interval, args.max_wait)
                emit(final_exp)
                return 0 if str(final_exp.get("status", "")).upper() == "COMPLETED" else 1
            emit(res)
    elif act == "gate-check":
        rules = load_json_arg(args.rules_json, args.rules_file)
        body = {"rules": rules} if rules is not None else {}
        res = client.request("POST", f"/api/v1/experiments/{args.experiment_id}/gate-check", body=body)
        emit(res)
        if args.fail_on_gate and not res.get("passed"):
            return 2
    elif act == "ping-mcp":
        emit(client.request("POST", f"/api/v1/mcp-servers/{args.mcp_id}/ping"))
    elif act == "render-prompt":
        variables: dict[str, str] = {}
        for item in args.var or []:
            if "=" in item:
                k, v = item.split("=", 1)
                variables[k] = v
        emit(client.request("POST", f"/api/v1/prompts/{args.prompt_id}/render", body={"variables": variables, "version": args.version or 0}))
    return 0


def cmd_raw(client: DoraEvalClient, args: argparse.Namespace) -> int:
    body = load_json_arg(args.json, args.file)
    emit(client.request(args.method, args.path, body=body))
    return 0


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(prog="doraeval_cli.py", description="DoraEval Official Skill CLI (Query / Edit / Execute)")
    p.add_argument("--base-url", default=os.environ.get("DORAEVAL_BASE_URL", ""), help="DoraEval base URL (env: DORAEVAL_BASE_URL)")
    p.add_argument("--project-id", default=os.environ.get("DORAEVAL_PROJECT_ID", "proj_default"), help="Project ID (default: proj_default)")
    p.add_argument("--insecure", action="store_true", default=os.environ.get("DORAEVAL_INSECURE_TLS", "").lower() in ("1", "true", "yes"), help="Skip TLS verification")
    p.add_argument("--timeout", type=float, default=60.0, help="HTTP request timeout in seconds")

    sub = p.add_subparsers(dest="command", required=True)

    # health
    sub.add_parser("health", help="Check platform health").set_defaults(func=cmd_health)

    # analytics
    pa = sub.add_parser("analytics", help="Query dashboard analytics")
    pa.add_argument("metric", choices=["overview", "trends", "pareto", "failure-modes"])
    pa.set_defaults(func=cmd_analytics)

    # traces
    pt = sub.add_parser("traces", help="Query traces, call logs, graphs and trace diagnoses")
    pt_sub = pt.add_subparsers(dest="action", required=True)
    pt_list = pt_sub.add_parser("list")
    pt_list.add_argument("--search")
    pt_list.add_argument("--status", choices=["OK", "ERROR"])
    pt_list.add_argument("--has-loop", choices=["true", "false"])
    pt_list.add_argument("--tool")
    pt_list.add_argument("--agent-version")
    pt_list.add_argument("--session-id")
    pt_list.add_argument("--turn-id")
    pt_list.add_argument("--limit", type=int, default=20)
    pt_list.add_argument("--offset", type=int, default=0)
    for act in ("get", "logs", "graph", "diagnoses"):
        sp = pt_sub.add_parser(act)
        sp.add_argument("id")
    pt.set_defaults(func=cmd_traces)

    # sessions (multi-turn aggregation)
    pse = sub.add_parser("sessions", help="Query aggregated multi-turn Sessions")
    pse_sub = pse.add_subparsers(dest="action", required=True)
    pse_list = pse_sub.add_parser("list")
    pse_list.add_argument("--search")
    pse_list.add_argument("--status", choices=["OK", "ERROR"])
    pse_list.add_argument("--has-loop", choices=["true", "false"])
    pse_list.add_argument("--agent-version")
    pse_list.add_argument("--min-turns", type=int, default=0)
    pse_list.add_argument("--limit", type=int, default=20)
    pse_list.add_argument("--offset", type=int, default=0)
    pse_get = pse_sub.add_parser("get")
    pse_get.add_argument("session_id")
    pse.set_defaults(func=cmd_sessions)

    # diagnoses
    pd = sub.add_parser("diagnoses", help="Query or update saved ERROR trace diagnosis records")
    pd_sub = pd.add_subparsers(dest="action", required=True)
    pd_list = pd_sub.add_parser("list")
    pd_list.add_argument("--trace-id")
    pd_list.add_argument("--status", choices=["OPEN", "RESOLVED", "IGNORED"])
    pd_list.add_argument("--category")
    pd_list.add_argument("--severity", choices=["CRITICAL", "HIGH", "MEDIUM", "LOW"])
    pd_list.add_argument("--search")
    pd_list.add_argument("--limit", type=int, default=50)
    pd_upd = pd_sub.add_parser("update")
    pd_upd.add_argument("id")
    pd_upd.add_argument("--status", choices=["OPEN", "RESOLVED", "IGNORED"])
    pd_upd.add_argument("--note")
    pd_del = pd_sub.add_parser("delete")
    pd_del.add_argument("id")
    pd.set_defaults(func=cmd_diagnoses)

    # scores
    ps = sub.add_parser("scores", help="Query, create, or export evaluation scores")
    ps_sub = ps.add_subparsers(dest="action", required=True)
    ps_list = ps_sub.add_parser("list")
    ps_list.add_argument("--metric")
    ps_list.add_argument("--source")
    ps_list.add_argument("--passed", choices=["true", "false"])
    ps_list.add_argument("--search")
    ps_list.add_argument("--limit", type=int, default=50)
    ps_cr = ps_sub.add_parser("create")
    ps_cr.add_argument("--trace-id", required=True)
    ps_cr.add_argument("--metric", required=True)
    ps_cr.add_argument("--score", type=float, required=True)
    ps_cr.add_argument("--passed", type=parse_bool_flag)
    ps_cr.add_argument("--reasoning")
    ps_cr.add_argument("--source", default="HUMAN")
    ps_cr.add_argument("--author")
    ps_exp = ps_sub.add_parser("export-human")
    ps_exp.add_argument("--output")
    ps.set_defaults(func=cmd_scores)

    # datasets
    pds = sub.add_parser("datasets", help="Query and edit Golden Datasets and cases")
    pds_sub = pds.add_subparsers(dest="action", required=True)
    pds_sub.add_parser("list")
    pds_sub.add_parser("get").add_argument("id")
    pds_cr = pds_sub.add_parser("create")
    pds_cr.add_argument("--name", required=True)
    pds_cr.add_argument("--description")
    pds_cr.add_argument("--version", default="v1.0")
    pds_cr.add_argument("--tags")
    pds_sub.add_parser("delete").add_argument("id")
    pds_ai = pds_sub.add_parser("add-item")
    pds_ai.add_argument("dataset_id")
    pds_ai.add_argument("--input", required=True)
    pds_ai.add_argument("--expected")
    pds_ai.add_argument("--trajectory")
    pds_ai.add_argument("--spec-json")
    pds_ai.add_argument("--metadata-json")
    pds_ui = pds_sub.add_parser("update-item")
    pds_ui.add_argument("dataset_id")
    pds_ui.add_argument("item_id")
    pds_ui.add_argument("--input")
    pds_ui.add_argument("--expected")
    pds_ui.add_argument("--trajectory")
    pds_ui.add_argument("--spec-json")
    pds_ui.add_argument("--metadata-json")
    pds_di = pds_sub.add_parser("delete-item")
    pds_di.add_argument("dataset_id")
    pds_di.add_argument("item_id")
    pds_imp = pds_sub.add_parser("import")
    pds_imp.add_argument("dataset_id")
    pds_imp.add_argument("--file")
    pds_imp.add_argument("--jsonl")
    pds.set_defaults(func=cmd_datasets)

    # evaluators
    pev = sub.add_parser("evaluators", help="Query, create, update evaluators & check Kappa calibration")
    pev_sub = pev.add_subparsers(dest="action", required=True)
    pev_sub.add_parser("list")
    pev_sub.add_parser("calibration").add_argument("id")
    pev_cr = pev_sub.add_parser("create")
    pev_cr.add_argument("--name", required=True)
    pev_cr.add_argument("--metric-key", required=True)
    pev_cr.add_argument("--category", default="L1_OUTCOME")
    pev_cr.add_argument("--type", default="LLM_JUDGE", choices=["LLM_JUDGE", "TRAJECTORY", "DETERMINISTIC", "WEBHOOK"])
    pev_cr.add_argument("--description")
    pev_cr.add_argument("--threshold", type=float, default=0.75)
    pev_cr.add_argument("--rubric")
    pev_cr.add_argument("--mode")
    pev_cr.add_argument("--webhook-url")
    pev_cr.add_argument("--config-json")
    pev_up = pev_sub.add_parser("update")
    pev_up.add_argument("id")
    pev_up.add_argument("--name")
    pev_up.add_argument("--description")
    pev_up.add_argument("--category")
    pev_up.add_argument("--threshold", type=float)
    pev_up.add_argument("--enabled", type=parse_bool_flag)
    pev_up.add_argument("--rubric")
    pev_up.add_argument("--mode")
    pev_up.add_argument("--webhook-url")
    pev_up.add_argument("--config-json")
    pev_sub.add_parser("delete").add_argument("id")
    pev.set_defaults(func=cmd_evaluators)

    # experiments
    pex = sub.add_parser("experiments", help="Query, compare, or delete experiments")
    pex_sub = pex.add_subparsers(dest="action", required=True)
    pex_sub.add_parser("list")
    for act in ("get", "runs", "snapshot", "delete"):
        pex_sub.add_parser(act).add_argument("id")
    pex_cmp = pex_sub.add_parser("compare")
    pex_cmp.add_argument("baseline_id")
    pex_cmp.add_argument("candidate_id")
    pex.set_defaults(func=cmd_experiments)

    # prompts
    ppr = sub.add_parser("prompts", help="Query and edit hosted System Prompts")
    ppr_sub = ppr.add_subparsers(dest="action", required=True)
    ppr_sub.add_parser("list")
    ppr_sub.add_parser("get").add_argument("id")
    ppr_slug = ppr_sub.add_parser("by-slug")
    ppr_slug.add_argument("slug")
    ppr_slug.add_argument("--var", action="append", help="k=v template substitution")
    ppr_cr = ppr_sub.add_parser("create")
    ppr_cr.add_argument("--name", required=True)
    ppr_cr.add_argument("--slug")
    ppr_cr.add_argument("--description")
    ppr_cr.add_argument("--tags")
    ppr_cr.add_argument("--content")
    ppr_cr.add_argument("--content-file")
    ppr_cr.add_argument("--model-hint")
    ppr_cr.add_argument("--commit")
    ppr_av = ppr_sub.add_parser("add-version")
    ppr_av.add_argument("id")
    ppr_av.add_argument("--content")
    ppr_av.add_argument("--content-file")
    ppr_av.add_argument("--model-hint")
    ppr_av.add_argument("--commit")
    ppr_av.add_argument("--activate", action="store_true")
    ppr_ac = ppr_sub.add_parser("activate")
    ppr_ac.add_argument("id")
    ppr_ac.add_argument("--version", type=int, required=True)
    ppr_sub.add_parser("delete").add_argument("id")
    ppr.set_defaults(func=cmd_prompts)

    # skills
    psk = sub.add_parser("skills", help="Query and edit hosted Skills (SKILL.md)")
    psk_sub = psk.add_subparsers(dest="action", required=True)
    psk_sub.add_parser("list")
    psk_sub.add_parser("by-slug").add_argument("slug")
    psk_sub.add_parser("raw").add_argument("slug")
    psk_cr = psk_sub.add_parser("create")
    psk_cr.add_argument("--name", required=True)
    psk_cr.add_argument("--slug")
    psk_cr.add_argument("--version", default="1.0.0")
    psk_cr.add_argument("--description")
    psk_cr.add_argument("--category", default="general")
    psk_cr.add_argument("--tags")
    psk_cr.add_argument("--skill-md")
    psk_cr.add_argument("--skill-md-file")
    psk_cr.add_argument("--resources-json")
    psk_cr.add_argument("--required-tools")
    psk_up = psk_sub.add_parser("update")
    psk_up.add_argument("id")
    psk_up.add_argument("--name")
    psk_up.add_argument("--slug")
    psk_up.add_argument("--version")
    psk_up.add_argument("--description")
    psk_up.add_argument("--category")
    psk_up.add_argument("--tags")
    psk_up.add_argument("--skill-md")
    psk_up.add_argument("--skill-md-file")
    psk_up.add_argument("--resources-json")
    psk_up.add_argument("--required-tools")
    psk_up.add_argument("--enabled", type=parse_bool_flag)
    psk_sub.add_parser("delete").add_argument("id")
    psk.set_defaults(func=cmd_skills)

    # mcp
    pm = sub.add_parser("mcp", help="Query and edit hosted MCP Servers")
    pm_sub = pm.add_subparsers(dest="action", required=True)
    pm_sub.add_parser("list")
    pm_ex = pm_sub.add_parser("export-config")
    pm_ex.add_argument("--slugs")
    pm_cr = pm_sub.add_parser("create")
    pm_cr.add_argument("--name", required=True)
    pm_cr.add_argument("--slug")
    pm_cr.add_argument("--version", default="1.0.0")
    pm_cr.add_argument("--description")
    pm_cr.add_argument("--transport", choices=["streamable_http", "sse", "stdio"], default="streamable_http")
    pm_cr.add_argument("--endpoint-url")
    pm_cr.add_argument("--command")
    pm_cr.add_argument("--cmd-args")
    pm_cr.add_argument("--headers-json")
    pm_cr.add_argument("--env-json")
    pm_up = pm_sub.add_parser("update")
    pm_up.add_argument("id")
    pm_up.add_argument("--name")
    pm_up.add_argument("--description")
    pm_up.add_argument("--transport", choices=["streamable_http", "sse", "stdio"])
    pm_up.add_argument("--endpoint-url")
    pm_up.add_argument("--headers-json")
    pm_up.add_argument("--enabled", type=parse_bool_flag)
    pm_sub.add_parser("delete").add_argument("id")
    pm.set_defaults(func=cmd_mcp)

    # registry bundle
    preg = sub.add_parser("registry", help="Fetch combined runtime asset bundle")
    preg_sub = preg.add_subparsers(dest="action", required=True)
    preg_b = preg_sub.add_parser("bundle")
    preg_b.add_argument("--prompt-slug")
    preg_b.add_argument("--skill-slugs")
    preg_b.add_argument("--mcp-slugs")
    preg.set_defaults(func=cmd_registry)

    # targets
    ptg = sub.add_parser("targets", help="Query and edit Agent Targets")
    ptg_sub = ptg.add_subparsers(dest="action", required=True)
    ptg_sub.add_parser("list")
    ptg_cr = ptg_sub.add_parser("create")
    ptg_cr.add_argument("--name", required=True)
    ptg_cr.add_argument("--type", required=True, choices=["OPENAI_COMPATIBLE", "HTTP_WEBHOOK"])
    ptg_cr.add_argument("--endpoint-url", required=True)
    ptg_cr.add_argument("--model")
    ptg_cr.add_argument("--prompt-version", default="v1.0")
    ptg_cr.add_argument("--system-prompt")
    ptg_cr.add_argument("--system-prompt-file")
    ptg_cr.add_argument("--config-json")
    ptg_up = ptg_sub.add_parser("update")
    ptg_up.add_argument("id")
    ptg_up.add_argument("--name")
    ptg_up.add_argument("--endpoint-url")
    ptg_up.add_argument("--model")
    ptg_up.add_argument("--prompt-version")
    ptg_up.add_argument("--system-prompt")
    ptg_up.add_argument("--system-prompt-file")
    ptg_up.add_argument("--config-json")
    ptg_sub.add_parser("delete").add_argument("id")
    ptg.set_defaults(func=cmd_targets)

    # online-rules
    por = sub.add_parser("online-rules", help="Query and edit Online Evaluation Rules")
    por_sub = por.add_subparsers(dest="action", required=True)
    por_sub.add_parser("list")
    por_cr = por_sub.add_parser("create")
    por_cr.add_argument("--name", required=True)
    por_cr.add_argument("--sample-rate", type=float, default=1.0)
    por_cr.add_argument("--agent-version")
    por_cr.add_argument("--status")
    por_cr.add_argument("--evaluator-ids", required=True)
    por_cr.add_argument("--alert-threshold", type=float, default=0.75)
    por_cr.add_argument("--enabled", type=parse_bool_flag)
    por_up = por_sub.add_parser("update")
    por_up.add_argument("id")
    por_up.add_argument("--name")
    por_up.add_argument("--sample-rate", type=float)
    por_up.add_argument("--agent-version")
    por_up.add_argument("--status")
    por_up.add_argument("--evaluator-ids")
    por_up.add_argument("--alert-threshold", type=float)
    por_up.add_argument("--enabled", type=parse_bool_flag)
    por_sub.add_parser("delete").add_argument("id")
    por.set_defaults(func=cmd_online_rules)

    # annotations
    pan = sub.add_parser("annotations", help="Query and submit Human Annotation Queues/Tasks")
    pan_sub = pan.add_subparsers(dest="action", required=True)
    pan_sub.add_parser("queues")
    pan_cq = pan_sub.add_parser("create-queue")
    pan_cq.add_argument("--name", required=True)
    pan_cq.add_argument("--description")
    pan_cq.add_argument("--metrics", default="task_completion,faithfulness,policy_compliance")
    pan_sub.add_parser("tasks").add_argument("queue_id")
    pan_sb = pan_sub.add_parser("submit")
    pan_sb.add_argument("task_id")
    pan_sb.add_argument("--status", default="COMPLETED", choices=["COMPLETED", "SKIPPED"])
    pan_sb.add_argument("--passed", type=parse_bool_flag, required=True)
    pan_sb.add_argument("--scores-json")
    pan_sb.add_argument("--corrected-output")
    pan_sb.add_argument("--notes")
    pan_sb.add_argument("--promote-dataset-id")
    pan.set_defaults(func=cmd_annotations)

    # judge settings
    pj = sub.add_parser("judge", help="Query or update LLM-as-a-Judge settings")
    pj_sub = pj.add_subparsers(dest="action", required=True)
    pj_sub.add_parser("get")
    pj_set = pj_sub.add_parser("set")
    pj_set.add_argument("--provider", default="openai_compatible")
    pj_set.add_argument("--base-url")
    pj_set.add_argument("--model")
    pj_set.add_argument("--api-key-env", help="Name of env var containing the Judge API key")
    pj.set_defaults(func=cmd_judge)

    # exec (Execute workflows)
    px = sub.add_parser("exec", help="Execute evaluations, error diagnosis, experiments, gates & probes")
    px_sub = px.add_subparsers(dest="action", required=True)

    px_ev = px_sub.add_parser("evaluate-trace")
    px_ev.add_argument("trace_id")
    px_ev.add_argument("--evaluator-ids")
    px_ev.add_argument("--expected")
    px_ev.add_argument("--trajectory")
    px_ev.add_argument("--spec-json")

    px_sev = px_sub.add_parser("evaluate-session")
    px_sev.add_argument("session_id")
    px_sev.add_argument("--evaluator-ids")

    px_dg = px_sub.add_parser("diagnose-trace")
    px_dg.add_argument("trace_id")
    px_dg.add_argument("--mode", choices=["auto", "rule_only"], default="auto")
    px_dg.add_argument("--extra-context")

    px_pr = px_sub.add_parser("promote-trace")
    px_pr.add_argument("trace_id")
    px_pr.add_argument("--target", required=True, choices=["dataset", "annotation_queue"])
    px_pr.add_argument("--dataset-id")
    px_pr.add_argument("--queue-id")
    px_pr.add_argument("--expected")

    px_dr = px_sub.add_parser("dry-run")
    px_dr.add_argument("evaluator_id")
    px_dr.add_argument("--input")
    px_dr.add_argument("--actual")
    px_dr.add_argument("--expected")
    px_dr.add_argument("--expected-tools")
    px_dr.add_argument("--actual-tools")
    px_dr.add_argument("--spec-json")

    px_re = px_sub.add_parser("run-experiment")
    px_re.add_argument("--name", required=True)
    px_re.add_argument("--description")
    px_re.add_argument("--mode", default="execute", choices=["execute", "replay", "skill_pair"])
    px_re.add_argument("--dataset-id", required=True)
    px_re.add_argument("--target-id")
    px_re.add_argument("--skill-id")
    px_re.add_argument("--evaluator-ids", required=True)
    px_re.add_argument("--trials", type=int, default=1)
    px_re.add_argument("--policy-json")
    px_re.add_argument("--no-auto-run", action="store_true")
    px_re.add_argument("--wait", action="store_true")
    px_re.add_argument("--poll-interval", type=float, default=2.0)
    px_re.add_argument("--max-wait", type=float, default=300.0)

    px_te = px_sub.add_parser("trigger-experiment")
    px_te.add_argument("experiment_id")
    px_te.add_argument("--sync", action="store_true")
    px_te.add_argument("--wait", action="store_true")
    px_te.add_argument("--poll-interval", type=float, default=2.0)
    px_te.add_argument("--max-wait", type=float, default=300.0)

    px_gc = px_sub.add_parser("gate-check")
    px_gc.add_argument("experiment_id")
    px_gc.add_argument("--rules-json")
    px_gc.add_argument("--rules-file")
    px_gc.add_argument("--fail-on-gate", action="store_true", help="Exit with code 2 when gate fails")

    px_pm = px_sub.add_parser("ping-mcp")
    px_pm.add_argument("mcp_id")

    px_rp = px_sub.add_parser("render-prompt")
    px_rp.add_argument("prompt_id")
    px_rp.add_argument("--var", action="append", help="k=v template variable")
    px_rp.add_argument("--version", type=int, default=0)

    px.set_defaults(func=cmd_exec)

    # raw escape hatch
    praw = sub.add_parser("raw", help="Raw HTTP call to any DoraEval endpoint")
    praw.add_argument("method", choices=["GET", "POST", "PUT", "PATCH", "DELETE"])
    praw.add_argument("path")
    praw.add_argument("--json")
    praw.add_argument("--file")
    praw.set_defaults(func=cmd_raw)

    return p


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        client = DoraEvalClient(
            base_url=args.base_url,
            project_id=args.project_id,
            insecure_tls=args.insecure,
            timeout=args.timeout,
            api_token=os.environ.get("DORAEVAL_API_TOKEN", ""),
        )
        return int(args.func(client, args) or 0)
    except DoraEvalError as exc:
        sys.stderr.write(f"[doraeval error] {exc}\n")
        return 1
    except json.JSONDecodeError as exc:
        sys.stderr.write(f"[doraeval json error] {exc}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
