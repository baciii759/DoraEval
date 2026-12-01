# 🔌 DoraEval — 完整 Agent 接入指南

本文档详细介绍如何将你的 AI Agent（支持 Python / Go / TypeScript 及 LangGraph、CrewAI、AutoGen、OpenAI Agents SDK、Go Eino 等主流框架）接入 **DoraEval**，打通 **Trace 全链路可观测、Agent 资产托管（System Prompt / Skill / MCP）、自动化多 Trial 测评、线上实时监控与 CI/CD 质量门禁** 全闭环。

> 🧰 **推荐优先使用官方零依赖 SDK（Python / Go / TypeScript）**：已内置 Prompt/Skill/MCP 热加载缓存、Skill 本地同步与 Trace 异步上传，详见专属文档 **[docs/SDK_GUIDE.md](./SDK_GUIDE.md)**。

---

## 0. 服务端点速查表

| 环境 | Web 控制台 | OTLP/HTTP 上报端点 | 原生 REST API 前缀 |
| :--- | :--- | :--- | :--- |
| **生产部署（HTTPS 示例）** | `https://<YOUR_DOMAIN>/doraeval/` | `POST https://<YOUR_DOMAIN>/doraeval/v1/traces` | `https://<YOUR_DOMAIN>/doraeval/api/v1` |
| **本地开发模式** | `http://localhost:5173/` | `POST http://localhost:8080/v1/traces` | `http://localhost:8080/api/v1` |

> **快速连通性验证**
> ```bash
> curl -s https://<YOUR_DOMAIN>/doraeval/health
> # 预期返回: {"mascot":"EvalCat","service":"doraeval","status":"ok"}
> ```

---

## 1. 五大接入模式选型对比

根据你的业务阶段，可按需选择或组合以下 5 种接入方式：

| 接入模式 | 适用场景 | 核心接口 | 改造成本 |
| :--- | :--- | :--- | :--- |
| **模式 A：OpenTelemetry (OTLP/HTTP JSON)** ⭐推荐 | 生产环境全链路可观测、框架自动埋点（LangGraph / Eino / OpenAI Agents） | `POST /v1/traces` | 低（配置 OTel JSON 导出器） |
| **模式 B：原生 Batch JSON 上报** | 轻量自研 Agent、脚本批量导入历史日志、无 OTel 依赖 | `POST /api/v1/ingest/batch` | 极低（1 个 HTTP POST） |
| **模式 C：注册被测 Agent Target** | 离线批量跑 Golden Dataset、计算 `pass@k`/`pass^k` 与版本横向 Diff | 平台主动调用 `OPENAI_COMPATIBLE` 或 `HTTP_WEBHOOK` | 低（暴露 1 个 `/invoke` 接口） |
| **模式 D：CI/CD 质量门禁集成** | PR 合并 / 发版前自动回归测试与门槛拦截 | `POST /experiments` + `/run?sync=true` + `/gate-check` | 低（GitHub Actions / Shell） |
| **模式 E：Agent 资产托管与热加载** | 统一管理 System Prompt 版本、Skill (`SKILL.md`) 与 MCP Server 并动态下发 | `GET /prompts/by-slug/:slug` · `/skills/.../raw` · `/registry/bundle` | 极低（启动拉取 JSON/MD） |

---

## 2. 模式 A：OpenTelemetry（OTLP/HTTP JSON）标准接入

DoraEval 原生支持 **OpenTelemetry GenAI 语义规范（`gen_ai.*`）** 与 **OpenInference（`openinference.*`）**，上报后自动完成：
- **Span 树形瀑布流还原**（基于 `parentSpanId` 与 `startTimeUnixNano` / `endTimeUnixNano`）
- **交互式 DAG 执行拓扑图生成**
- **死循环自动检测（Loop Guard）** 在同一条 Trace 内累计调用次数。同名工具以相同的非空输入调用至少 3 次时触发告警。
- **Token 成本自动估算** 与 **线上实时评测规则（Online Eval Rules）自动触发**

### 2.1 Span 类型与核心属性映射表

为了让平台精确识别节点类型并渲染对应色卡，请按以下规范设置 Span Attributes（优先级：`openinference.span.kind` > `gen_ai.operation.name` > Span 名称关键词推断）：

| 平台 Span 类型 | `openinference.span.kind` | `gen_ai.operation.name` | 推荐补充属性 |
| :--- | :--- | :--- | :--- |
| **`AGENT`**（顶层入口） | `AGENT` | `invoke_agent` / `create_agent` | `input.value`, `output.value`, `session.id`, `user.id` |
| **`PLAN`**（规划/链） | `CHAIN` | —（或 Span 名含 `plan`） | `input.value`, `output.value` |
| **`LLM`**（模型推理） | `LLM` | `chat` / `text_completion` / `embeddings` | `gen_ai.request.model`, `gen_ai.provider.name`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `input.value`, `output.value` |
| **`TOOL`**（工具调用） | `TOOL` | `execute_tool` | `gen_ai.tool.name`, `input.value`（工具入参 JSON）, `output.value`（工具返回 JSON） |
| **`RETRIEVER`**（知识检索） | `RETRIEVER` | —（或 Span 名含 `retriev` / `search_kb`） | `input.value`（Query）, `output.value`（召回文档片段） |
| **`GUARDRAIL`**（安全守卫） | `GUARDRAIL` | —（或 Span 名含 `guard` / `safety`） | `input.value`, `output.value` |

**Resource 属性（用于排行榜与按版本筛选）：**
- `service.name`：Agent 服务名（如 `travel-support-agent`）
- `service.version` 或 `agent.version`：Agent 版本号（如 `v2.3-prompt-guard`，**强烈建议填写**，将作为 `agent_version` 展示在总览排行榜与 Trace 列表）

**状态码约定：**
- 正常：`status: { "code": 1 }`（或 `0` UNSET）
- 异常：`status: { "code": 2, "message": "504 Gateway Timeout" }`（任一子 Span 为 `ERROR` 时，整条 Trace 状态将自动标记为 `ERROR`）

### 2.2 Python 零依赖 OTLP/HTTP JSON 上报完整示例

```python
import json
import os
import time
import uuid
import urllib.request
from contextlib import contextmanager

ENDPOINT = os.getenv("DORAEVAL_OTLP_ENDPOINT", "https://<YOUR_DOMAIN>/doraeval/v1/traces")


def _kv(key: str, value):
    if isinstance(value, bool):
        return {"key": key, "value": {"boolValue": value}}
    if isinstance(value, int):
        return {"key": key, "value": {"intValue": str(value)}}
    if isinstance(value, float):
        return {"key": key, "value": {"doubleValue": value}}
    return {"key": key, "value": {"stringValue": str(value)}}


class DoraEvalTracer:
    def __init__(self, service_name: str, agent_version: str, endpoint: str = ENDPOINT):
        self.service_name = service_name
        self.agent_version = agent_version
        self.endpoint = endpoint
        self.trace_id = "tr_" + uuid.uuid4().hex[:12]
        self.spans = []

    @contextmanager
    def span(self, name: str, kind: str, parent_id: str = "", attrs: dict | None = None):
        span_id = "sp_" + uuid.uuid4().hex[:10]
        start_ns = time.time_ns()
        record = {
            "traceId": self.trace_id,
            "spanId": span_id,
            "parentSpanId": parent_id,
            "name": name,
            "startTimeUnixNano": str(start_ns),
            "attributes": [_kv("openinference.span.kind", kind)] + [_kv(k, v) for k, v in (attrs or {}).items()],
            "status": {"code": 1},
        }
        ctx = {"span_id": span_id, "attrs": {}, "error": None}
        try:
            yield ctx
        except Exception as exc:
            ctx["error"] = str(exc)
            raise
        finally:
            record["endTimeUnixNano"] = str(time.time_ns())
            for k, v in ctx["attrs"].items():
                record["attributes"].append(_kv(k, v))
            if ctx["error"]:
                record["status"] = {"code": 2, "message": ctx["error"]}
            self.spans.append(record)

    def flush(self):
        payload = {
            "resourceSpans": [
                {
                    "resource": {
                        "attributes": [
                            _kv("service.name", self.service_name),
                            _kv("service.version", self.agent_version),
                        ]
                    },
                    "scopeSpans": [{"scope": {"name": "doraeval.python"}, "spans": self.spans}],
                }
            ]
        }
        req = urllib.request.Request(
            self.endpoint,
            data=json.dumps(payload).encode("utf-8"),
            headers={"Content-Type": "application/json"},
            method="POST",
        )
        with urllib.request.urlopen(req, timeout=10) as resp:
            return json.loads(resp.read().decode("utf-8"))


# === 业务 Agent 使用示例 ===
if __name__ == "__main__":
    tracer = DoraEvalTracer(service_name="OrderSupportAgent", agent_version="OrderAgent-v2.1")
    user_query = "订单 ORD-8801 少发一件商品，请帮我核实并退款 99 元"

    with tracer.span("OrderSupportAgent", "AGENT", attrs={"input.value": user_query, "session.id": "sess_001"}) as root:
        with tracer.span("retrieve_sop", "RETRIEVER", root["span_id"], {"input.value": user_query}) as s:
            time.sleep(0.12)
            s["attrs"]["output.value"] = "SOP: 少发核实物流称重后，金额<=500元可直接原路部分退款。"

        with tracer.span(
            "chat gpt-4o", "LLM", root["span_id"],
            {"gen_ai.operation.name": "chat", "gen_ai.request.model": "gpt-4o", "gen_ai.provider.name": "openai"},
        ) as s:
            time.sleep(0.25)
            s["attrs"].update({
                "gen_ai.usage.input_tokens": 460,
                "gen_ai.usage.output_tokens": 75,
                "input.value": user_query,
                "output.value": "决定先调用 query_order 与 issue_refund 工具。",
            })

        with tracer.span(
            "query_order", "TOOL", root["span_id"],
            {"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": "query_order", "input.value": '{"order_id":"ORD-8801"}'},
        ) as s:
            time.sleep(0.18)
            s["attrs"]["output.value"] = '{"order_id":"ORD-8801","items":2,"weight_diff":"-150g"}'

        with tracer.span(
            "issue_refund", "TOOL", root["span_id"],
            {"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": "issue_refund", "input.value": '{"order_id":"ORD-8801","amount":99}'},
        ) as s:
            time.sleep(0.20)
            s["attrs"]["output.value"] = '{"refund_id":"RF-202601","status":"approved"}'

        root["attrs"]["output.value"] = "已核实包裹缺少 150g，为您发起部分退款 ¥99.00（退款单号 RF-202601）。"

    print("上报结果:", tracer.flush())
    print(f"查看 Trace: https://<YOUR_DOMAIN>/doraeval/#/traces/{tracer.trace_id}")
```

### 2.3 LangChain / LangGraph / CrewAI / OpenAI Agents SDK 接入要点

- **注意协议编码**：当前 DoraEval `/v1/traces` 接收 **OTLP/HTTP JSON**（`Content-Type: application/json`），而非 Protobuf 二进制。
- **通过 OpenTelemetry Collector 转发（推荐生产方案）**：你的 Agent 仍可按默认 OTLP/gRPC 或 OTLP/Protobuf 发给本地 OTel Collector，在 `otel-collector-config.yaml` 中配置 `otlphttp` 导出器指向 `https://<YOUR_DOMAIN>/doraeval/v1/traces` 并设置 `encoding: json`。
- **轻量直连方案**：在 LangGraph/LangChain 的 `BaseCallbackHandler` 中按 2.2 节 `DoraEvalTracer` 在 `on_chain_start`、`on_llm_start`、`on_tool_start`、`on_retriever_start` 钩子记录 Span 并在结束时 `flush()`。

---

## 3. 模式 B：原生 Batch JSON SDK 上报（最简接入）

直接调用 `POST /api/v1/ingest/batch` 批量提交一条或多条 Trace 及其 `observations`。平台会自动：
- 生成缺失的 `id` 与顺延时间戳（基于各 Observation 的 `latency_ms`）
- 汇总 `total_latency_ms`、`input_tokens`、`output_tokens`、`total_tokens`、`total_cost_usd`、`span_count`、`tool_call_count`
- 自动执行死循环检测（`has_loop`）并触发匹配的线上评测规则

可选支持的高级字段：`parent_observation_id`（构建多层嵌套瀑布流）、`start_time`/`end_time`（RFC3339）、`ttft_ms`、`attributes`、`status_message`。

### 3.1 Go 原生接入示例（适用于 Go Agent / Eino）

```go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type ObservationPayload struct {
	ID                  string         `json:"id,omitempty"`
	ParentObservationID string         `json:"parent_observation_id,omitempty"`
	Type                string         `json:"type"` // AGENT | PLAN | LLM | TOOL | RETRIEVER | GUARDRAIL
	Name                string         `json:"name"`
	Model               string         `json:"model,omitempty"`
	Provider            string         `json:"provider,omitempty"`
	Input               string         `json:"input"`
	Output              string         `json:"output"`
	Attributes          map[string]any `json:"attributes,omitempty"`
	Status              string         `json:"status,omitempty"` // OK | ERROR
	StatusMessage       string         `json:"status_message,omitempty"`
	LatencyMs           int64          `json:"latency_ms"`
	InputTokens         int            `json:"input_tokens,omitempty"`
	OutputTokens        int            `json:"output_tokens,omitempty"`
	CostUSD             float64        `json:"cost_usd,omitempty"`
}

type TracePayload struct {
	Name         string               `json:"name"`
	AgentVersion string               `json:"agent_version"`
	SessionID    string               `json:"session_id"`
	UserID       string               `json:"user_id"`
	Input        string               `json:"input"`
	Output       string               `json:"output"`
	Status       string               `json:"status"`
	Tags         []string             `json:"tags"`
	Observations []ObservationPayload `json:"observations"`
}

func main() {
	body := map[string]any{
		"traces": []TracePayload{
			{
				Name:         "GoEinoBillingAgent",
				AgentVersion: "EinoAgent-v1.2",
				SessionID:    "sess_go_01",
				UserID:       "u_42",
				Input:        "查询 11 月账单明细并导出 PDF",
				Output:       "已查询 11 月账单总额 ¥1,280.00，PDF 已生成并发送。",
				Status:       "OK",
				Tags:         []string{"go-eino", "billing"},
				Observations: []ObservationPayload{
					{ID: "sp_root", Type: "AGENT", Name: "GoEinoBillingAgent", Input: "查询 11 月账单", Output: "完成", LatencyMs: 1300},
					{ID: "sp_plan", ParentObservationID: "sp_root", Type: "PLAN", Name: "plan_billing", Input: "拆解任务", Output: "1. query_bill 2. export_pdf", LatencyMs: 140},
					{ID: "sp_t1", ParentObservationID: "sp_root", Type: "TOOL", Name: "query_bill", Input: `{"month":"2026-11"}`, Output: `{"total":1280}`, LatencyMs: 280},
					{ID: "sp_t2", ParentObservationID: "sp_root", Type: "TOOL", Name: "export_pdf", Input: `{"bill_id":"B-11"}`, Output: `{"url":"https://.../b11.pdf"}`, LatencyMs: 360},
					{ID: "sp_llm", ParentObservationID: "sp_root", Type: "LLM", Name: "final_answer", Model: "deepseek-chat", Provider: "deepseek", InputTokens: 610, OutputTokens: 92, CostUSD: 0.0005, LatencyMs: 520},
				},
			},
		},
	}
	b, _ := json.Marshal(body)
	resp, err := http.Post("https://<YOUR_DOMAIN>/doraeval/api/v1/ingest/batch", "application/json", bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	fmt.Println("HTTP Status:", resp.Status)
}
```

### 3.2 TypeScript / Node.js 接入示例

```typescript
const BASE_URL = 'https://<YOUR_DOMAIN>/doraeval/api/v1'

export async function reportAgentTrace(trace: {
  name: string
  agent_version: string
  input: string
  output: string
  status?: 'OK' | 'ERROR'
  tags?: string[]
  observations: Array<{
    id?: string
    parent_observation_id?: string
    type: 'AGENT' | 'PLAN' | 'LLM' | 'TOOL' | 'RETRIEVER' | 'GUARDRAIL'
    name: string
    input?: string
    output?: string
    model?: string
    latency_ms: number
    input_tokens?: number
    output_tokens?: number
    cost_usd?: number
    status?: 'OK' | 'ERROR'
  }>
}) {
  const res = await fetch(`${BASE_URL}/ingest/batch`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ traces: [trace] }),
  })
  if (!res.ok) throw new Error(`DoraEval ingest failed: ${res.status}`)
  return res.json() // { ingested_count: 1, trace_ids: ["tr_..."] }
}
```

---

## 4. 模式 C：注册被测 Agent Target（平台主动批量跑测评集）

若你希望在 **DoraEval 控制台** 中选中一个 Golden Dataset 并设置 `Trials k=1~5` 自动并发跑批、计算 `pass@1` / `pass@k` / `pass^k` 与版本 Diff 矩阵，请将真实 Agent 注册为 Target：

1. 进入左侧菜单 **「Targets & LLM · 被测目标」** → 点击 **「+ 注册被测 Agent」**。
2. 平台支持 **2 种真实执行协议**（零 Mock 兜底，若配置有误或接口超时将如实记录 `ERROR` Trace 便于排查）：

### 4.1 `OPENAI_COMPATIBLE`（直接评测模型 + System Prompt 版本）
- **Endpoint URL**：任意兼容 OpenAI `/chat/completions` 的网关（如 `https://api.openai.com/v1`、`https://api.deepseek.com/v1`、Ollama `http://127.0.0.1:11434/v1` 等）
- **Model**：模型名称（如 `gpt-4o`、`deepseek-chat`、`qwen-max`）
- **API Key**：自动作为 `Authorization: Bearer <api_key>` 发送
- **Prompt Version & System Prompt**：填写本次待测的系统提示词与版本号

### 4.2 `HTTP_WEBHOOK`（接入你的真实多步 Agent 服务）⭐推荐
DoraEval 在运行实验时向你的 `Endpoint URL` 发送 `POST` 请求（若配置了 `API Key`，会附带 `Authorization: Bearer <api_key>`）：

**平台发送的请求：**
```json
{
  "input": "帮我把明天北京飞上海的 CA1501 改签到后天早班",
  "metadata": {
    "domain": "airline",
    "difficulty": "medium"
  }
}
```

**你的 Agent 需返回的响应 JSON（`output` 必填，其余可选，补充 token/cost 后可精准计算 CPST 成本）：**
```json
{
  "output": "已核验 CA1501 支持起飞前 2 小时免费改签，已改签至后天 07:30 航班。",
  "tools": ["query_booking", "check_fare_policy", "reschedule_flight"],
  "input_tokens": 820,
  "output_tokens": 135,
  "cost_usd": 0.0034
}
```

> **Python FastAPI 适配层示例：**
> ```python
> from fastapi import FastAPI
> from pydantic import BaseModel
>
> app = FastAPI()
>
> class EvalReq(BaseModel):
>     input: str
>     metadata: dict = {}
>
> @app.post("/eval/invoke")
> async def invoke_agent(req: EvalReq):
>     res = await my_real_agent.run(req.input)
>     return {
>         "output": res.text,
>         "tools": res.called_tools,
>         "input_tokens": res.input_tokens,
>         "output_tokens": res.output_tokens,
>         "cost_usd": res.cost_usd,
>     }
> ```

---

## 5. LLM-as-a-Judge 与自定义外部测评器接入

### 5.1 系统内置 8 个标准测评器 ID 速查

新库初始化后默认自带以下 8 个无状态测评器模板，可在实验与 CI 门禁中直接引用：

| Evaluator ID | Metric Key | 层级 | 类型 | 是否需 LLM API Key |
| :--- | :--- | :--- | :--- | :--- |
| `ev_task_comp` | `task_completion` | L1_OUTCOME | `LLM_JUDGE` | 是 |
| `ev_traj_match` | `trajectory_match` | L2_TRAJECTORY | `TRAJECTORY` | 否（确定性） |
| `ev_loop_detect` | `loop_detection` | L2_TRAJECTORY | `TRAJECTORY` | 否（确定性） |
| `ev_step_eff` | `step_efficiency` | L2_TRAJECTORY | `TRAJECTORY` | 否（确定性） |
| `ev_tool_f1` | `tool_selection_f1` | L3_TOOL | `TRAJECTORY` | 否（确定性） |
| `ev_faithful` | `faithfulness` | L4_RAG | `LLM_JUDGE` | 是 |
| `ev_policy` | `policy_compliance` | L5_SAFETY | `LLM_JUDGE` | 是 |
| `ev_pii_guard` | `pii_guard` | L5_SAFETY | `DETERMINISTIC` | 否（确定性） |

### 5.2 配置真实 LLM-as-a-Judge 裁判模型
进入 **「Targets & LLM」→ 右侧「LLM-as-a-Judge 裁判引擎配置」**：
- **Base URL / Model / API Key**：填写 OpenAI / DeepSeek / 通义千问 / SiliconFlow / Ollama 等兼容端点与真实 Key。
- **跨家族建议**：尽量选择与被测 Agent 不同的模型家族作为裁判，消除 Self-Preference Bias。
- **未配置 Key 行为**：执行 `LLM_JUDGE` 类测评器时将明确返回 `UNCONFIGURED`（`passed: false`），不会伪造打分；确定性规则与轨迹类测评器可随时免 Key 运行。

### 5.3 自定义 Webhook 测评器协议（接入 DeepEval / Ragas / 数据库终态断言）
在 **「Evaluators · 测评器中心 → + 自定义」** 选择类型为 `WEBHOOK` 并填写 `Webhook URL`（或调用 `POST /api/v1/evaluators`）：

**平台发送的请求：**
```json
{
  "input": "用户输入",
  "actual_output": "Agent 实际输出",
  "expected_output": "黄金预期输出",
  "expected_trajectory": ["query_order", "issue_refund"],
  "tool_calls": ["query_order", "issue_refund"]
}
```

**你的测评服务返回：**
```json
{
  "score": 0.92,
  "passed": true,
  "reasoning": "终态数据库余额断言通过，且工具调用轨迹完全符合 SOP。"
}
```

---

## 6. 模式 D：CI/CD 自动化发布门禁（GitHub Actions 模板）

将真实创建的 Dataset ID 与 Target ID 存入仓库 Variables（`DORAEVAL_BASE_URL`、`DORAEVAL_DATASET_ID`、`DORAEVAL_TARGET_ID`），每次 PR 自动回归校验门禁：

```yaml
name: Agent Quality Release Gate

on:
  pull_request:
    branches: [main]

jobs:
  agent-eval-gate:
    runs-on: ubuntu-latest
    steps:
      - name: Run Multi-Trial Agent Eval & Check CI Gate
        env:
          EVAL_BASE: ${{ vars.DORAEVAL_BASE_URL }}       # 例如 https://<YOUR_DOMAIN>/doraeval/api/v1
          DATASET_ID: ${{ vars.DORAEVAL_DATASET_ID }}    # 控制台 Datasets 页获取的真实 ID
          TARGET_ID: ${{ vars.DORAEVAL_TARGET_ID }}      # 控制台 Targets 页获取的真实 ID
        run: |
          set -euo pipefail

          # 1. 创建实验 (k=3 重复 Trial 用于校验 pass^3 稳定性)
          EXP_ID=$(curl -sS -X POST "$EVAL_BASE/experiments" \
            -H "Content-Type: application/json" \
            -d '{
              "name": "CI Gate PR #'"${{ github.event.number }}"'",
              "dataset_id": "'"$DATASET_ID"'",
              "target_id": "'"$TARGET_ID"'",
              "evaluator_ids": ["ev_task_comp", "ev_traj_match", "ev_loop_detect", "ev_pii_guard"],
              "trials_per_item": 3,
              "auto_run": false
            }' | jq -r '.id')

          echo "Created Experiment: $EXP_ID"

          # 2. 同步执行全部 Trial
          curl -sS -X POST "$EVAL_BASE/experiments/$EXP_ID/run?sync=true" > /dev/null

          # 3. 校验 CI/CD 质量门禁
          GATE_JSON=$(curl -sS -X POST "$EVAL_BASE/experiments/$EXP_ID/gate-check" \
            -H "Content-Type: application/json" \
            -d '{
              "rules": [
                {"metric": "pass_at_1",      "operator": ">=", "value": 0.85},
                {"metric": "pass_power_k",   "operator": ">=", "value": 0.70},
                {"metric": "loop_detection", "operator": ">=", "value": 0.95},
                {"metric": "pii_guard",      "operator": ">=", "value": 1.00}
              ]
            }')

          echo "$GATE_JSON" | jq .
          PASSED=$(echo "$GATE_JSON" | jq -r '.passed')
          if [ "$PASSED" != "true" ]; then
            echo "❌ CI Quality Gate FAILED! Blocking release."
            exit 1
          fi
          echo "✅ CI Quality Gate PASSED!"
```

---

## 7. 模式 E：Agent 资产托管与动态热加载（System Prompt / Skill / MCP）

在控制台 **「4D Pocket · 资产托管中心」（`/registry`）** 托管 System Prompt、Skill (`SKILL.md`) 与 MCP Server 后，你的 Agent 无需发版即可在启动或运行时动态拉取最新资产。

### 7.1 托管资产拉取 API 一览

1. **拉取线上生效的 System Prompt（支持 `?var_xxx=...` 变量动态替换）**
   ```bash
   curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/prompts/by-slug/support-sys?var_role=Agent&var_brand=DoraEval"
   ```
   返回示例：
   ```json
   {
     "id": "prm_xxxxxxxx",
     "name": "客服主提示词",
     "slug": "support-sys",
     "active_version": 2,
     "variables": ["role", "brand"],
     "content": "You are Agent for DoraEval."
   }
   ```

2. **拉取标准 `SKILL.md` 纯文本（自动补齐标准 YAML Frontmatter）**
   ```bash
   mkdir -p .agent/skills/code-review
   curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/skills/by-slug/code-review/raw" > .agent/skills/code-review/SKILL.md
   ```

3. **导出标准 MCP 客户端配置（兼容 Claude Desktop / Cursor / Antigravity / OpenAI Agents）**
   ```bash
   # 导出全部已启用 MCP，或通过 ?slugs=github,order-mcp 按需过滤
   curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/mcp-servers/export-config" > mcp.json
   ```

4. **一键拉取组合 Agent Runtime Bundle（Prompt + 多 Skills + 多 MCP）**
   ```bash
   curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/registry/bundle?prompt_slug=support-sys&skill_slugs=code-review&mcp_slugs=order-mcp"
   ```

### 7.2 Python Agent 启动热加载 Runtime Bundle 示例

```python
import json
import urllib.request

BUNDLE_URL = (
    "https://<YOUR_DOMAIN>/doraeval/api/v1/registry/bundle"
    "?prompt_slug=support-sys&skill_slugs=code-review&mcp_slugs=order-mcp"
)

def load_agent_runtime_bundle(url: str = BUNDLE_URL) -> dict:
    with urllib.request.urlopen(url, timeout=10) as resp:
        bundle = json.loads(resp.read().decode("utf-8"))
    system_prompt = (bundle.get("prompt") or {}).get("active_content", "")
    skills = bundle.get("skills", [])
    mcp_servers = bundle.get("mcpServers", {})
    return {"system_prompt": system_prompt, "skills": skills, "mcpServers": mcp_servers}
```

### 7.3 MCP Server 真实探活与工具自动发现协议

点击控制台 MCP 卡片的 **「Ping 探活」**（`POST /api/v1/mcp-servers/:id/ping`）时：
- `streamable_http` / `sse`：平台向 `endpoint_url` 发送标准 MCP JSON-RPC 请求：
  ```json
  {"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {}}
  ```
  携带已配置的 `headers`；若返回 `HTTP 2xx` 则标记为 `HEALTHY`，若响应 JSON 包含 `result.tools` 数组则自动同步展示全部工具清单。
- `stdio`：校验本地 `command` 配置完整性。

---

## 8. 推荐的 Agent 测评落地闭环（EDD 最佳实践）

1. **托管与可观测先行**：在 **「4D Pocket」** 托管 Prompt/Skill/MCP，并通过模式 A（OTLP）或模式 B（Batch）上报灰度流量，借助瀑布流与 DAG 拓扑图定位工具报错和死循环。
2. **从真实失败构建 Golden Dataset**：在 Trace 详情页点击粉色 **「任意门：沉淀至测评集」**，收集 20~50 条真实 Bad Case 并修正预期输出与黄金工具轨迹。
3. **校准你的 LLM-as-a-Judge**：先在 **「人工标注台」** 点击 **「+ 新建队列」**，对 30~50 条样本完成人工复核，随后在 **「测评器中心 → 人机校准 (Kappa)」** 查看 2×2 混淆矩阵与分歧样本，迭代 Judge Prompt 直至 **Cohen's Kappa ≥ 0.75 / 一致率 ≥ 85%**。
4. **重视 `pass^k` 与 CPST**：无人值守 Agent 务必跑 `Trials k ≥ 3` 盯住 `pass^k` 一致性，并在 Dashboard **Cost-Quality 帕累托前沿** 中优选低 CPST 版本。
5. **开启线上零成本确定性守卫**：在 **「线上评测」** 对 100% 流量绑定 `ev_loop_detect` + `ev_pii_guard`，再按 10%~30% 采样绑定 `ev_faithful` / `ev_policy`。

---

## 9. 常见问题排查（FAQ）

- **Q1：上报的 Trace 为什么在 DAG 图里没有展示工具节点？**
  - 请确认工具 Span 的 `type` 为 `TOOL`（Batch 模式），或 OTLP 属性包含 `gen_ai.operation.name=execute_tool` / `openinference.span.kind=TOOL` / `gen_ai.tool.name`。
- **Q2：为什么触发了 `LOOP ALERT` 红警？**
  - `DetectLoop` 按工具名和输入文本统计调用次数。输入文本去除首尾空白后相同，且在同一条 Trace 中累计出现至少 3 次，就会触发告警。调用之间可以穿插其他步骤。检测器跳过缺失或仅含空白的输入，显式上报的 `{}` 会参与统计。可在 Trace 详情页的 **DAG 视图** 查看红色虚线回边。
- **Q3：运行 `LLM_JUDGE` 测评器提示 `UNCONFIGURED` 怎么办？**
  - 请前往 **「Targets & LLM」** 右侧填写有效的 OpenAI-Compatible Base URL、Model 与 API Key 并保存；确定性规则与轨迹类测评器不受影响。
- **Q4：如何快速验证 OTLP 上报是否连通？**
  - 可运行仓库内 `sdk-examples/otel_python_example.py`：
    ```bash
    OTLP_ENDPOINT="https://<YOUR_DOMAIN>/doraeval/v1/traces" python sdk-examples/otel_python_example.py
    ```
