from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any


@dataclass
class HostedPrompt:
    id: str
    name: str
    slug: str
    active_version: int
    content: str
    variables: list[str] = field(default_factory=list)
    updated_at: str = ""


@dataclass
class HostedSkill:
    id: str
    name: str
    slug: str
    version: str
    description: str
    category: str
    skill_md: str
    resources: dict[str, str] = field(default_factory=dict)
    required_tools: list[str] = field(default_factory=list)
    enabled: bool = True


@dataclass
class RuntimeBundle:
    prompt: HostedPrompt | None
    skills: list[HostedSkill]
    mcp_servers: dict[str, Any]
    generated_at: str = ""


@dataclass
class SpanRecord:
    id: str
    trace_id: str
    parent_observation_id: str
    type: str  # AGENT | PLAN | LLM | TOOL | RETRIEVER | GUARDRAIL | EVENT
    name: str
    start_ns: int
    end_ns: int = 0
    input: str = ""
    output: str = ""
    model: str = ""
    provider: str = ""
    status: str = "OK"
    status_message: str = ""
    input_tokens: int = 0
    output_tokens: int = 0
    ttft_ms: int = 0
    cost_usd: float = 0.0
    attributes: dict[str, Any] = field(default_factory=dict)

    @property
    def latency_ms(self) -> int:
        if self.end_ns <= self.start_ns:
            return 0
        return int((self.end_ns - self.start_ns) / 1_000_000)


@dataclass
class TraceRecord:
    id: str
    name: str
    agent_version: str
    session_id: str = ""
    user_id: str = ""
    input: str = ""
    output: str = ""
    status: str = "OK"
    tags: list[str] = field(default_factory=list)
    metadata: dict[str, Any] = field(default_factory=dict)
    spans: list[SpanRecord] = field(default_factory=list)
