# 🔌 DoraEval — 完整 Agent 接入指南

本文档详细介绍如何将你的 AI Agent（支持 Python / Go / TypeScript 及 LangGraph、CrewAI、AutoGen、OpenAI Agents SDK、Go Eino 等主流框架）接入 **DoraEval**，打通 **Trace 全链路可观测、自动化多 Trial 测评、线上实时监控与 CI/CD 质量门禁** 全闭环。

---

## 0. 服务端点速查表

| 环境 | Web 控制台 | OTLP/HTTP 上报端点 | 原生 REST API 前缀 |
| :--- | :--- | :--- | :--- |
| **生产部署（HTTPS 示例）** | `https://<YOUR_DOMAIN>/doraeval/` | `POST https://<YOUR_DOMAIN>/doraeval/v1/traces` | `https://<YOUR_DOMAIN>/doraeval/api/v1` |
| **本地开发模式** | `http://localhost:5173/` | `POST http://localhost:8080/v1/traces` | `http://localhost:8080/api/v1` |

> **快速连通性验证**
> ```bash
> curl -s https://<YOUR_DOMAIN>/doraeval/health
> # 预期返回: {"mascot":"EvalCat","service":"agenteval-hub","status":"ok"}
> ```

---

## 1. 四大接入模式选型对比

根据你的业务阶段，可按需选择或组合以下 4 种接入方式：

| 接入模式 | 适用场景 | 核心接口 | 改造成本 |
| :--- | :--- | :--- | :--- |
| **模式 A：OpenTelemetry (OTLP/HTTP JSON)** ⭐推荐 | 生产环境全链路可观测、框架自动埋点（LangGraph/Eino/OpenAI Agents） | `POST /v1/traces` | 低（配置 OTel 导出器） |
| **模式 B：原生 Batch JSON 上报** | 轻量自研 Agent、脚本批量导入历史日志、无 OTel 依赖 | `POST /api/v1/ingest/batch` | 极低（1 个 HTTP POST） |
| **模式 C：注册被测 Agent Target** | 离线批量跑 Golden Dataset、计算 `pass@k`/`pass^k` 与版本横向 Diff | 平台主动调用你的 `OpenAI Compatible` 或 `HTTP Webhook` | 低（暴露 1 个 `/invoke` 接口） |
| **模式 D：CI/CD 质量门禁集成** | PR 合并 / 发版前自动回归测试与门槛拦截 | `POST /experiments` + `/run?sync=true` + `/gate-check` | 低（GitHub Actions / Shell） |

---

## 2. 模式 A：OpenTelemetry（OTLP/HTTP JSON）标准接入

DoraEval 原生支持 **OpenTelemetry GenAI 语义规范（`gen_ai.*`）** 与 **OpenInference（`openinference.*`）**，上报后将自动完成：
- **Span 树形瀑布流还原**（基于 `parentSpanId` 与 `startTimeUnixNano`/`endTimeUnixNano`）
- **交互式 DAG 执行拓扑图生成**
- **死循环自动检测（Loop Guard）**：连续 3 次调用同一工具或同参数调用 ≥ 3 次自动标红告警
- **Token 成本自动估算** 与 **线上实时评测规则（Online Eval Rules）自动触发**

### 2.1 Span 类型与核心属性映射表

为了让平台精确识别节点类型并渲染对应像素色卡，请按以下规范设置 Span Attributes：

| 平台 Span 类型 | `openinference.span.kind` | `gen_ai.operation.name` | 推荐补充属性 |
| :--- | :--- | :--- | :--- |
| **`AGENT`**（顶层入口） | `AGENT` | `invoke_agent` / `create_agent` | `input.value`, `output.value`, `session.id`, `user.id` |
| **`PLAN`**（规划/链） | `CHAIN` | —（或 Span 名含 `plan`） | `input.value`, `output.value` |
| **`LLM`**（模型推理） | `LLM` | `chat` / `text_completion` | `gen_ai.request.model`, `gen_ai.provider.name`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `input.value`, `output.value` |
| **`TOOL`**（工具调用） | `TOOL` | `execute_tool` | `gen_ai.tool.name`, `input.value`（工具入参 JSON）, `output.value`（工具返回 JSON） |
| **`RETRIEVER`**（知识检索） | `RETRIEVER` | —（或 Span 名含 `retriev`） | `input.value`（Query）, `output.value`（召回文档片段） |
| **`GUARDRAIL`**（安全守卫） | `GUARDRAIL` | —（或 Span 名含 `guard`） | `input.value`, `output.value` |

**Resource 属性（标识被测 Agent 与版本，用于排行榜与分组对比）：**
- `service.name`：Agent 服务名（如 `travel-support-agent`）
- `service.version` 或 `agent.version`：Agent 版本号（如 `v2.3-prompt-guard`，**强烈建议填写**，将直接展示在 Dashboard 排行榜与 Trace 列表的 `Agent Version` 列）

**错误状态上报：**
- 正常：`status: { "code": 1 }`
- 异常：`status: { "code": 2, "message": "504 Gateway Timeout" }`

### 2.2 Python 零依赖 OTLP/HTTP JSON 上报完整示例

```python
import json
import time
import uuid
import urllib.request
from contextlib import contextmanager

ENDPOINT = "https://<YOUR_DOMAIN>/doraeval/v1/traces"


def _kv(key: str, value):
    if isinstance(value, bool):
        return {"key": key, "value": {"boolValue": value}}
    if isinstance(value, int):
        return {"key": key, "value": {"intValue": str(value)}}
    if isinstance(value, float):
        return {"key": key, "value": {"doubleValue": value}}
    return {"key": key, "value": {"stringValue": str(value)}}


class AgentEvalTracer:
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
                    "scopeSpans": [{"scope": {"name": "agenteval.python"}, "spans": self.spans}],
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
    tracer = AgentEvalTracer(service_name="OrderSupportAgent", agent_version="OrderAgent-v2.1")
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
                "output.value": "决定先调用 query_order 与 check_weight 工具核实。",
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

若你的项目已使用 **OpenInference** 或 **OpenLIT** 自动埋点，请确认使用 **OTLP/HTTP JSON 导出器**（注意：当前平台接收 `Content-Type: application/json` 格式的 OTLP/HTTP Payload）：

- 若使用 OpenTelemetry Collector 作为中转（推荐生产架构），在 `otel-collector-config.yaml` 中配置 `otlphttp` 导出器指向 `https://<YOUR_DOMAIN>/doraeval/v1/traces` 并指定 `encoding: json`。
- 或在 LangGraph/LangChain 的 `BaseCallbackHandler` 中按 2.2 节 `AgentEvalTracer` 在 `on_chain_start`、`on_llm_start`、`on_tool_start`、`on_retriever_start` 钩子中记录 Span 并在 `on_chain_end` 时 `flush()`。

---

## 3. 模式 B：原生 Batch JSON SDK 上报（最简接入）

如果你不想构造嵌套的 OTLP 结构，可直接调用 `POST /api/v1/ingest/batch` 一次性提交一条或多条 Trace 及其 `observations`。平台会自动补全缺失的时间戳、汇总 Token/延迟/成本、执行死循环检测并触发线上评测规则。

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
	Type         string  `json:"type"` // AGENT | PLAN | LLM | TOOL | RETRIEVER | GUARDRAIL
	Name         string  `json:"name"`
	Model        string  `json:"model,omitempty"`
	Provider     string  `json:"provider,omitempty"`
	Input        string  `json:"input"`
	Output       string  `json:"output"`
	Status       string  `json:"status,omitempty"` // OK | ERROR
	LatencyMs    int64   `json:"latency_ms"`
	InputTokens  int     `json:"input_tokens,omitempty"`
	OutputTokens int     `json:"output_tokens,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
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
					{Type: "PLAN", Name: "plan_billing", Input: "拆解账单查询任务", Output: "1. query_bill 2. export_pdf", LatencyMs: 140},
					{Type: "TOOL", Name: "query_bill", Input: `{"month":"2026-11"}`, Output: `{"total":1280}`, LatencyMs: 280},
					{Type: "TOOL", Name: "export_pdf", Input: `{"bill_id":"B-11"}`, Output: `{"url":"https://.../b11.pdf"}`, LatencyMs: 360},
					{Type: "LLM", Name: "final_answer", Model: "deepseek-chat", Provider: "deepseek", InputTokens: 610, OutputTokens: 92, CostUSD: 0.0005, LatencyMs: 520},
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
  if (!res.ok) throw new Error(`AgentEval ingest failed: ${res.status}`)
  return res.json() // { ingested_count: 1, trace_ids: ["tr_..."] }
}
```

---

## 4. 模式 C：注册被测 Agent Target（平台主动批量跑测评集）

若你希望在 **DoraEval 控制台** 中直接选中一个 Golden Dataset（如 50 条回归用例）并设置 `Trials k=3` 自动并发跑批、生成 `pass@k` / `pass^k` 与版本 Diff 矩阵，可将你的 Agent 注册为 Target：

1. 进入控制台左侧菜单 **「Targets & LLM · 被测目标」** → 点击 **「+ 注册被测 Agent」**。
2. 支持 3 种 Target 类型：

### 4.1 `OPENAI_COMPATIBLE`（直接评测模型 + System Prompt 版本）
- **Endpoint URL**：任意兼容 OpenAI `/chat/completions` 的网关地址（如 `https://api.openai.com/v1`、`https://api.deepseek.com/v1`、本地 Ollama `http://127.0.0.1:11434/v1` 或企业模型网关）
- **Model**：模型名（如 `gpt-4o`、`deepseek-chat`、`qwen-max`）
- **Prompt Version & System Prompt**：填写本次待测的系统提示词与版本号，用于多版本 A/B 对比。

### 4.2 `HTTP_WEBHOOK`（接入你的真实多步 Agent 服务）⭐推荐
让 DoraEval 在执行实验时，通过 HTTP POST 主动调用你的 Agent 服务接口，并收回最终答案与工具调用轨迹：

**平台发送的请求（`POST <你的 EndpointURL>`）：**
```json
{
  "input": "帮我把明天北京飞上海的 CA1501 改签到后天早班",
  "metadata": {
    "domain": "airline",
    "difficulty": "medium"
  }
}
```

**你的 Agent 需返回的响应 JSON：**
```json
{
  "output": "已核验 CA1501 支持起飞前 2 小时免费改签，已改签至后天 07:30 航班。",
  "tools": ["query_booking", "check_fare_policy", "reschedule_flight"]
}
```

> **Python FastAPI 适配层示例（15 行代码即可接入任意自研 Agent）：**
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
>     # 调用你的真实 Agent，收集最终回复与执行过的工具名列表
>     answer, called_tools = await my_real_agent.run(req.input)
>     return {"output": answer, "tools": called_tools}
> ```

---

## 5. LLM-as-a-Judge 与自定义外部测评器接入

### 5.1 配置真实 LLM-as-a-Judge 裁判模型
进入 **「Targets & LLM」→ 右侧「LLM-as-a-Judge 裁判引擎配置」**：
- **Base URL**：填写 OpenAI / DeepSeek / 通义千问 / SiliconFlow / Ollama 等兼容端点。
- **Model**：**强烈建议选择与被测 Agent 不同的模型家族**（例如被测 Agent 用 DeepSeek/Qwen，裁判用 GPT-4o 或 Claude），以消除 Self-Preference Bias（自评偏好）。
- **建议保持全部 3 项权威消偏选项开启**：`CoT-Before-Score`、`Escape Hatch (UNKNOWN)`、`Pairwise Position Swap`。
- **注意**：执行 `LLM_JUDGE` 类测评器前需配置有效 API Key，未配置时将返回 `UNCONFIGURED` 提示；`DETERMINISTIC` 与 `TRAJECTORY` 类测评器无需 API Key 即可直接运行。

### 5.2 自定义 Webhook 测评器协议（接入 DeepEval / Ragas / 业务校验脚本）
在 **「Evaluators · 测评器中心」** 创建 `type = "WEBHOOK"` 的测评器并在 `config.webhook_url` 填入你的评估服务地址：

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

将 Agent 测评接入 CI/CD，每次修改 Prompt、工具定义或升级底层模型时自动跑批回归并校验门禁，防止退化代码上线：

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
          EVAL_BASE: https://<YOUR_DOMAIN>/doraeval/api/v1
        run: |
          set -euo pipefail

          # 1. 创建实验 (k=3 重复 Trial 用于校验 pass^3 稳定性)
          EXP_ID=$(curl -sS -X POST "$EVAL_BASE/experiments" \
            -H "Content-Type: application/json" \
            -d '{
              "name": "CI Gate PR #'"${{ github.event.number }}"'",
              "dataset_id": "ds_tau_support",
              "target_id": "tgt_support_v2",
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

## 7. 推荐的 Agent 测评落地闭环（EDD 最佳实践）

1. **先观测，再评测**：先通过模式 A（OTLP）或模式 B（Batch）接入开发/灰度环境，观察 Trace 瀑布流与 DAG 图，快速揪出工具报错与死循环。
2. **从真实失败构建 Golden Dataset**：在 Trace 详情页点击粉色 **「任意门：沉淀至测评集」**，收集 20~50 条真实 Bad Case 并补充修正后的预期答案与黄金工具轨迹。
3. **校准你的 LLM-as-a-Judge**：在 **「人工标注台」** 对 30~50 条样本进行人工复核，随后在 **「测评器中心 → 人机校准 (Kappa)」** 查看混淆矩阵与分歧样本，调优 Judge Prompt 直至 **Cohen's Kappa ≥ 0.75 / 一致率 ≥ 85%**。
4. **重视 `pass^k` 与 CPST**：无人值守业务务必设置 `Trials k ≥ 3` 关注 `pass^k` 稳定性，并在 Dashboard 的 **Cost-Quality 帕累托前沿** 中优选低 CPST（单次成功任务成本）版本。
5. **配置线上安全守卫**：在 **「线上评测」** 开启 100% 流量的 `loop_detection` + `pii_guard` 零成本确定性规则，并开启 10%~30% 的 `faithfulness` / `policy_compliance` 异步抽检。

---

## 8. 托管资产动态拉取（System Prompt / Skill / MCP / Runtime Bundle）

在控制台 **「4D Pocket · 资产托管中心」** 托管 System Prompt、Skill (`SKILL.md`) 与 MCP Server 后，你的 Agent 可在启动或运行时通过以下无状态 HTTP 接口实现热加载：

- **拉取活跃 System Prompt（支持 `?var_xxx=...` 动态变量渲染）**：
  ```bash
  curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/prompts/by-slug/support-sys?var_role=Agent"
  ```
- **拉取标准 `SKILL.md` 纯文本（含 YAML Frontmatter）**：
  ```bash
  curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/skills/by-slug/code-review/raw" > .agent/skills/code-review/SKILL.md
  ```
- **导出标准 MCP 客户端配置（`mcpServers` JSON）**：
  ```bash
  curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/mcp-servers/export-config" > mcp.json
  ```
- **一次性拉取完整 Agent Runtime Bundle（Prompt + 多 Skills + 多 MCP）**：
  ```bash
  curl -s "https://<YOUR_DOMAIN>/doraeval/api/v1/registry/bundle?prompt_slug=support-sys&skill_slugs=code-review&mcp_slugs=order-mcp"
  ```

---

## 9. 常见问题排查（FAQ）

- **Q1：上报的 Trace 为什么在 DAG 图里没有展示工具节点？**
  - 请确认工具 Span 的 `type` 为 `TOOL`（Batch 模式），或 OTLP 属性包含 `gen_ai.operation.name=execute_tool` / `openinference.span.kind=TOOL` / `gen_ai.tool.name`。
- **Q2：为什么触发了 `LOOP ALERT` 红警？**
  - 平台内置 `DetectLoop` 算法检测到单条 Trace 中**同一工具以完全相同参数被调用 ≥ 3 次**，或**连续 3 次重复调用同一工具**。可在 Trace 详情页切换到 **DAG 视图** 查看红色虚线回边。
- **Q3：如何一键验证线上 OTLP 接入是否成功？**
  - 可直接运行仓库内的 `sdk-examples/otel_python_example.py`（将 `OTLP_ENDPOINT` 改为 `https://<YOUR_DOMAIN>/doraeval/v1/traces`）或使用 2.2 节的 Python 上报示例脚本。
