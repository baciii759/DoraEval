"""
DoraEval — OpenTelemetry GenAI (gen_ai.*) & OpenInference 上报示例
直接向 DoraEval 的 OTLP/HTTP 端点 POST /v1/traces 发送多步 Agent Trace。
支持通过环境变量 OTLP_ENDPOINT 指定目标地址。
"""
import json
import os
import time
import urllib.request
import uuid

OTLP_ENDPOINT = os.getenv("OTLP_ENDPOINT", "http://localhost:8080/v1/traces")


def send_sample_otlp_trace():
    t0 = time.time_ns()
    trace_id = "tr_" + uuid.uuid4().hex[:12]
    root_span_id = "sp_" + uuid.uuid4().hex[:10]
    llm_span_id = "sp_" + uuid.uuid4().hex[:10]
    tool_span_id = "sp_" + uuid.uuid4().hex[:10]

    payload = {
        "resourceSpans": [
            {
                "resource": {
                    "attributes": [
                        {"key": "service.name", "value": {"stringValue": "python-travel-agent"}},
                        {"key": "service.version", "value": {"stringValue": "v2.1-otel"}},
                    ]
                },
                "scopeSpans": [
                    {
                        "scope": {"name": "opentelemetry.instrumentation.genai"},
                        "spans": [
                            {
                                "traceId": trace_id,
                                "spanId": root_span_id,
                                "name": "invoke_agent TravelPlanner",
                                "startTimeUnixNano": str(t0),
                                "endTimeUnixNano": str(t0 + 2_200_000_000),
                                "status": {"code": 1},
                                "attributes": [
                                    {"key": "gen_ai.operation.name", "value": {"stringValue": "invoke_agent"}},
                                    {"key": "openinference.span.kind", "value": {"stringValue": "AGENT"}},
                                    {"key": "input.value", "value": {"stringValue": "帮我查询明天北京飞上海的早班机并确认退改政策"}},
                                    {"key": "output.value", "value": {"stringValue": "已为您查到 CA1501 (07:30 起飞)，支持起飞前2小时免费改签一次。"}},
                                ],
                            },
                            {
                                "traceId": trace_id,
                                "spanId": llm_span_id,
                                "parentSpanId": root_span_id,
                                "name": "chat gpt-4o",
                                "startTimeUnixNano": str(t0 + 100_000_000),
                                "endTimeUnixNano": str(t0 + 850_000_000),
                                "status": {"code": 1},
                                "attributes": [
                                    {"key": "gen_ai.operation.name", "value": {"stringValue": "chat"}},
                                    {"key": "gen_ai.request.model", "value": {"stringValue": "gpt-4o"}},
                                    {"key": "gen_ai.provider.name", "value": {"stringValue": "openai"}},
                                    {"key": "gen_ai.usage.input_tokens", "value": {"intValue": "420"}},
                                    {"key": "gen_ai.usage.output_tokens", "value": {"intValue": "96"}},
                                    {"key": "input.value", "value": {"stringValue": "User asked for Beijing to Shanghai morning flights + refund policy."}},
                                    {"key": "output.value", "value": {"stringValue": "Call search_flights(from='PEK', to='SHA', period='morning')"}},
                                ],
                            },
                            {
                                "traceId": trace_id,
                                "spanId": tool_span_id,
                                "parentSpanId": root_span_id,
                                "name": "execute_tool search_flights",
                                "startTimeUnixNano": str(t0 + 880_000_000),
                                "endTimeUnixNano": str(t0 + 1_350_000_000),
                                "status": {"code": 1},
                                "attributes": [
                                    {"key": "gen_ai.operation.name", "value": {"stringValue": "execute_tool"}},
                                    {"key": "gen_ai.tool.name", "value": {"stringValue": "search_flights"}},
                                    {"key": "input.value", "value": {"stringValue": '{"from":"PEK","to":"SHA","period":"morning"}'}},
                                    {"key": "output.value", "value": {"stringValue": '{"flight":"CA1501","depart":"07:30","policy":"free_change_2h"}'}},
                                ],
                            },
                        ],
                    }
                ],
            }
        ]
    }
    req = urllib.request.Request(
        OTLP_ENDPOINT,
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        print("Trace ID:", trace_id)
        print("OTLP ingest response:", resp.status, resp.read().decode("utf-8"))


if __name__ == "__main__":
    send_sample_otlp_trace()
