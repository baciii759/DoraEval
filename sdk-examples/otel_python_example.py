"""
AgentEval Hub — OpenTelemetry GenAI (gen_ai.*) & OpenInference 上报示例
直接向 AgentEval Hub 的 OTLP/HTTP 端点 POST /v1/traces 发送多步 Agent Trace。
"""
import json
import time
import urllib.request

OTLP_ENDPOINT = "http://localhost:8080/v1/traces"


def now_ns() -> str:
    return str(int(time.time() * 1e9))


def send_sample_otlp_trace():
    t0 = int(time.time() * 1e9)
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
                                "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
                                "spanId": "00f067aa0ba902b7",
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
                                "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
                                "spanId": "11f067aa0ba902b8",
                                "parentSpanId": "00f067aa0ba902b7",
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
                                "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
                                "spanId": "22f067aa0ba902b9",
                                "parentSpanId": "00f067aa0ba902b7",
                                "name": "execute_tool search_flights",
                                "startTimeUnixNano": str(t0 + 880_000_000),
                                "endTimeUnixNano": str(t0 + 1_350_000_000),
                                "status": {"code": 1},
                                "attributes": [
                                    {"key": "gen_ai.operation.name", "value": {"stringValue": "execute_tool"}},
                                    {"key": "gen_ai.tool.name", "value": {"stringValue": "search_flights"}},
                                    {"key": "input.value", "value": {"stringValue": "{\"from\":\"PEK\",\"to\":\"SHA\",\"period\":\"morning\"}"}},
                                    {"key": "output.value", "value": {"stringValue": "{\"flight\":\"CA1501\",\"depart\":\"07:30\",\"policy\":\"free_change_2h\"}"}},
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
    with urllib.request.urlopen(req) as resp:
        print("OTLP ingest response:", resp.status, resp.read().decode("utf-8"))


if __name__ == "__main__":
    send_sample_otlp_trace()
