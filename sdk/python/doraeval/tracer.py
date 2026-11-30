from __future__ import annotations

import functools
import json
import time
import uuid
from typing import TYPE_CHECKING, Any, Callable

from .models import SpanRecord, TraceRecord
from .diagnostics import redact, error_info

if TYPE_CHECKING:
    from .client import DoraEvalClient


def _stringify(val: Any) -> str:
    if val is None:
        return ""
    if isinstance(val, str):
        return val
    try:
        return json.dumps(val, ensure_ascii=False, default=str)
    except Exception:
        return str(val)


class SpanContext:
    """Context manager for recording an individual Agent Span (PLAN/LLM/TOOL/RETRIEVER/GUARDRAIL)."""

    def __init__(self, trace_ctx: "TraceContext", record: SpanRecord):
        self._trace_ctx = trace_ctx
        self.record = record

    @property
    def span_id(self) -> str:
        return self.record.id

    def set_input(self, value: Any) -> "SpanContext":
        self.record.input = _stringify(value)
        return self

    def set_output(self, value: Any) -> "SpanContext":
        self.record.output = _stringify(value)
        return self

    def set_usage(
        self,
        input_tokens: int = 0,
        output_tokens: int = 0,
        cost_usd: float = 0.0,
        ttft_ms: int = 0,
    ) -> "SpanContext":
        self.record.input_tokens = input_tokens
        self.record.output_tokens = output_tokens
        self.record.cost_usd = cost_usd
        self.record.ttft_ms = ttft_ms
        return self

    def set_attribute(self, key: str, value: Any) -> "SpanContext":
        self.record.attributes[key] = value
        return self

    def set_request(self, value: Any) -> "SpanContext":
        self.record.attributes["doraeval.call.request"] = redact(value)
        return self

    def set_response(self, value: Any) -> "SpanContext":
        self.record.attributes["doraeval.call.response"] = redact(value)
        return self

    def record_exception(self, error: BaseException) -> "SpanContext":
        self.record.attributes["doraeval.error"] = error_info(error)
        self.record.status = "ERROR"
        self.record.status_message = str(error)
        return self

    def set_error(self, message: str) -> "SpanContext":
        self.record.status = "ERROR"
        self.record.status_message = message
        return self

    def __enter__(self) -> "SpanContext":
        self._trace_ctx._push_span(self.record.id)
        return self

    def __exit__(self, exc_type, exc_val, exc_tb) -> None:
        self.record.end_ns = time.time_ns()
        if exc_val is not None:
            self.record.status = "ERROR"
            self.record.status_message = str(exc_val)
            self.record.attributes["doraeval.error"] = error_info(exc_val)
        self._trace_ctx._pop_span()
        self._trace_ctx.record.spans.append(self.record)


class TraceContext:
    """Context manager representing an end-to-end multi-step Agent execution Trace."""

    def __init__(
        self,
        client: "DoraEvalClient",
        name: str,
        agent_version: str = "",
        session_id: str = "",
        user_id: str = "",
        input_data: Any = "",
        tags: list[str] | None = None,
        metadata: dict[str, Any] | None = None,
        transport: str | None = None,
        auto_flush: bool = True,
    ):
        self._client = client
        self._transport = transport
        self._auto_flush = auto_flush
        self._span_stack: list[str] = []

        trace_id = "tr_" + uuid.uuid4().hex[:12]
        self._root_span_id = "sp_" + uuid.uuid4().hex[:10]
        self._start_ns = time.time_ns()
        self.record = TraceRecord(
            id=trace_id,
            name=name,
            agent_version=agent_version or client.agent_version,
            session_id=session_id,
            user_id=user_id,
            input=_stringify(input_data),
            tags=list(tags or []),
            metadata=dict(metadata or {}),
        )

    @property
    def trace_id(self) -> str:
        return self.record.id

    def _current_parent(self) -> str:
        return self._span_stack[-1] if self._span_stack else self._root_span_id

    def _push_span(self, span_id: str) -> None:
        self._span_stack.append(span_id)

    def _pop_span(self) -> None:
        if self._span_stack:
            self._span_stack.pop()

    def set_output(self, value: Any) -> "TraceContext":
        self.record.output = _stringify(value)
        return self

    def set_error(self, message: str) -> "TraceContext":
        self.record.status = "ERROR"
        self.record.metadata["error"] = message
        return self

    def span(
        self,
        name: str,
        kind: str = "TOOL",
        input_data: Any = "",
        model: str = "",
        provider: str = "",
        attributes: dict[str, Any] | None = None,
    ) -> SpanContext:
        rec = SpanRecord(
            id="sp_" + uuid.uuid4().hex[:10],
            trace_id=self.record.id,
            parent_observation_id=self._current_parent(),
            type=kind.upper(),
            name=name,
            start_ns=time.time_ns(),
            input=_stringify(input_data),
            model=model,
            provider=provider,
            attributes=dict(attributes or {}),
        )
        return SpanContext(self, rec)

    def plan(self, name: str = "plan_steps", input_data: Any = "") -> SpanContext:
        return self.span(name=name, kind="PLAN", input_data=input_data)

    def llm(self, model: str, provider: str = "openai", name: str = "", input_data: Any = "") -> SpanContext:
        return self.span(name=name or f"chat {model}", kind="LLM", input_data=input_data, model=model, provider=provider)

    def tool(self, tool_name: str, input_data: Any = "") -> SpanContext:
        return self.span(name=tool_name, kind="TOOL", input_data=input_data, attributes={"gen_ai.tool.name": tool_name})

    def retriever(self, name: str = "retrieve_context", input_data: Any = "") -> SpanContext:
        return self.span(name=name, kind="RETRIEVER", input_data=input_data)

    def guardrail(self, name: str = "safety_guard", input_data: Any = "") -> SpanContext:
        return self.span(name=name, kind="GUARDRAIL", input_data=input_data)

    def wrap_tool(self, tool_name: str | None = None) -> Callable:
        """Decorator that automatically records any Python tool function call as a TOOL span."""
        def decorator(fn: Callable) -> Callable:
            tname = tool_name or fn.__name__

            @functools.wraps(fn)
            def wrapper(*args, **kwargs):
                payload = {"args": args, "kwargs": kwargs}
                with self.tool(tname, input_data=payload) as sp:
                    result = fn(*args, **kwargs)
                    sp.set_output(result)
                    return result

            return wrapper

        return decorator

    def __enter__(self) -> "TraceContext":
        self._push_span(self._root_span_id)
        return self

    def __exit__(self, exc_type, exc_val, exc_tb) -> None:
        end_ns = time.time_ns()
        if exc_val is not None:
            self.record.status = "ERROR"
            self.record.metadata["error"] = str(exc_val)
        elif any(s.status == "ERROR" for s in self.record.spans):
            self.record.status = "ERROR"

        root = SpanRecord(
            id=self._root_span_id,
            trace_id=self.record.id,
            parent_observation_id="",
            type="AGENT",
            name=self.record.name,
            start_ns=self._start_ns,
            end_ns=end_ns,
            input=self.record.input,
            output=self.record.output,
            status=self.record.status,
            status_message=str(exc_val) if exc_val else "",
            attributes={"session.id": self.record.session_id, "user.id": self.record.user_id, **self.record.metadata, **({"doraeval.error": error_info(exc_val)} if exc_val else {})},
        )
        self.record.spans.insert(0, root)
        self._pop_span()
        if self._auto_flush:
            self._client.upload_trace(self.record, transport=self._transport)
