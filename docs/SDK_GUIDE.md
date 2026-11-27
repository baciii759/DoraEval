# 🧰 DoraEval SDK 专属接入指南（Python / Go / TypeScript）

**DoraEval SDK** 是一套**零第三方依赖**的多语言官方工具包，专为 AI Agent 项目封装两大高频能力：
1. **资源托管接入（4D Pocket）**：带 TTL 缓存的 System Prompt 动态拉取与 `{{variable}}` 变量渲染、Skill (`SKILL.md` + 附属脚本) 同步落地、MCP Server 标准 `mcp.json` 导出、以及一次性 **Runtime Bundle** 热加载。
2. **Trace 全链路采集与上传**：嵌套 Span（`AGENT` / `PLAN` / `LLM` / `TOOL` / `RETRIEVER` / `GUARDRAIL`）自动计时、工具函数装饰器自动埋点、支持 **OTLP/HTTP JSON (`/v1/traces`)** 与 **Batch (`/api/v1/ingest/batch`)** 双上报通道，以及**后台非阻塞异步刷盘**。

> 所有 SDK 源码均位于仓库 `sdk/` 目录：
> - Python：`sdk/python`（纯标准库，Python 3.10+）
> - Go：`sdk/go`（纯标准库，Go 1.23+）
> - TypeScript / Node.js：`sdk/typescript`（纯原生 `fetch`，Node 18+ / Bun / Deno）

---

## 1. Python SDK（`doraeval-sdk`）

### 1.1 安装方式

```bash
# 方式 1：直接从 GitHub 安装（推荐）
pip install "git+https://github.com/baciii759/DoraEval.git#subdirectory=sdk/python"

# 方式 2：本地源码可编辑安装
pip install -e ./sdk/python
```

### 1.2 初始化客户端

```python
from doraeval import DoraEvalClient

client = DoraEvalClient(
    base_url="https://<YOUR_DOMAIN>/doraeval",  # 也可通过环境变量 DORAEVAL_BASE_URL 指定
    service_name="order-support-agent",
    agent_version="v2.1",
    transport="otlp",        # "otlp" (默认, POST /v1/traces) 或 "batch" (POST /api/v1/ingest/batch)
    cache_ttl=60.0,          # 托管 Prompt/Skill/Bundle 内存缓存秒数，设为 0 关闭缓存
    async_upload=True,       # 开启后台异步线程队列上传，零阻塞主流程（进程退出自动 flush）
)
```

### 1.3 资源托管接入（System Prompt / Skill / MCP / Runtime Bundle）

```python
# 1) 拉取当前线上生效的 System Prompt（自动缓存 + 动态替换 {{var}}）
prompt = client.get_prompt(
    "support-agent-sys",
    variables={"company": "未来道具科技", "tier": "VIP"},
)
print(f"Prompt v{prompt.active_version}:", prompt.content)

# 2) 拉取 Skill 或一键同步到本地 Agent 技能目录（含 SKILL.md 与附属 scripts/）
written_files = client.sync_skills_to_dir(
    slugs=["code-review", "refund-sop"],
    target_dir=".agent/skills",
)
print("已同步到本地的 Skill 文件:", written_files)

# 3) 导出标准 MCP 客户端配置（可直接写入 mcp.json）
mcp_cfg = client.export_mcp_config(
    slugs=["github", "order-mcp"],
    save_path="./mcp.json",
)

# 4) 推荐：启动时一条请求加载完整 Runtime Bundle（Prompt + 多 Skills + 多 MCP）
bundle = client.load_bundle(
    prompt_slug="support-agent-sys",
    skill_slugs=["refund-sop"],
    mcp_slugs=["order-mcp"],
)
system_prompt = bundle.prompt.content if bundle.prompt else ""
mcp_servers = bundle.mcp_servers
```

### 1.4 Trace 全链路采集与上传（上下文管理器 + 工具装饰器）

```python
def run_customer_agent(user_query: str, user_id: str) -> str:
    # 1) 动态拉取最新托管提示词
    sys_prompt = client.get_prompt("support-agent-sys").content

    # 2) 开启 Trace 上下文（退出 with 块时自动计算总耗时并上报）
    with client.trace(
        name="OrderSupportAgent",
        input_data=user_query,
        session_id="sess_9901",
        user_id=user_id,
        tags=["production", "order"],
    ) as tr:
        # 装饰任意 Python 工具函数，自动记录入参、出参、异常与耗时为 TOOL Span
        @tr.wrap_tool("query_order")
        def query_order(order_id: str) -> dict:
            return {"order_id": order_id, "amount": 199, "status": "delivered"}

        # 规划 Span (PLAN)
        with tr.plan("plan_steps", input_data=user_query) as sp:
            sp.set_output("1. 检索 SOP  2. 查询订单  3. 合成答复")

        # 知识检索 Span (RETRIEVER)
        with tr.retriever("retrieve_sop", input_data=user_query) as sp:
            sop = "少发核实后 500 元以内可直接原路退款。"
            sp.set_output(sop)

        # 模型推理 Span (LLM) —— 记录 Token 用量与成本
        with tr.llm(model="gpt-4o", provider="openai", input_data=sys_prompt) as sp:
            sp.set_output("调用 query_order('ORD-8801')").set_usage(
                input_tokens=480,
                output_tokens=64,
                cost_usd=0.0018,
                ttft_ms=210,
            )

        # 调用被 @tr.wrap_tool 装饰的工具
        order_info = query_order("ORD-8801")

        # 安全守卫 Span (GUARDRAIL)
        with tr.guardrail("pii_check", input_data=order_info) as sp:
            sp.set_output({"pii_detected": False, "action": "ALLOW"})

        final_reply = f"已核实订单 {order_info['order_id']}，可为您办理退款 ¥{order_info['amount']}。"
        tr.set_output(final_reply)

    # 若需附加业务自定义评分：
    # client.submit_score(tr.trace_id, name="biz_assert", value=1.0, passed=True, reasoning="数据库状态一致")
    return final_reply

# 服务优雅关闭前确保后台队列全部落库
# client.flush()
# client.close()
```

### 1.5 Python SDK 核心方法速查表

| 方法 | 说明 | 返回值 |
| :--- | :--- | :--- |
| `get_prompt(slug, variables=None, force_refresh=False)` | 获取线上生效 System Prompt（含 TTL 缓存与变量替换） | `HostedPrompt` |
| `get_skill(slug, force_refresh=False)` / `get_skill_raw(slug)` | 获取结构化 Skill 或带 YAML Frontmatter 的 `SKILL.md` 原文 | `HostedSkill` / `str` |
| `sync_skills_to_dir(slugs, target_dir=".agent/skills")` | 批量将托管 Skill 及附属脚本同步至本地目录 | `list[Path]` |
| `export_mcp_config(slugs=None, save_path=None)` | 导出标准 `{"mcpServers": {...}}` 客户端配置 | `dict` |
| `load_bundle(prompt_slug, skill_slugs, mcp_slugs)` | 一次性拉取完整 Runtime Bundle | `RuntimeBundle` |
| `trace(name, input_data, ...)` | 开启 Trace 上下文，支持 `plan` / `llm` / `tool` / `retriever` / `guardrail` / `wrap_tool` | `TraceContext` |
| `submit_score(trace_id, name, value, passed, reasoning)` | 为指定 Trace 写入自定义评估分 | `dict` |
| `flush()` / `close()` | 等待异步上传队列清空并关闭后台线程 | `None` |

---

## 2. Go SDK（`github.com/baciii759/DoraEval/sdk/go/doraeval`）

### 2.1 安装方式

```bash
go get github.com/baciii759/DoraEval/sdk/go@latest
```

### 2.2 完整接入示例（资源托管 + OTLP/Batch Trace 上传）

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/baciii759/DoraEval/sdk/go/doraeval"
)

func main() {
	ctx := context.Background()

	client := doraeval.NewClient(doraeval.Options{
		BaseURL:      "https://<YOUR_DOMAIN>/doraeval", // 或环境变量 DORAEVAL_BASE_URL
		ServiceName:  "go-billing-agent",
		AgentVersion: "v1.4",
		Transport:    doraeval.TransportOTLP, // 可切换 doraeval.TransportBatch
		CacheTTL:     60 * time.Second,
	})

	// 1. 拉取托管资产（Prompt + Skills + MCPServers）
	bundle, err := client.LoadBundle(ctx, doraeval.BundleRequest{
		PromptSlug: "billing-agent-sys",
		SkillSlugs: []string{"invoice-check"},
		MCPSlugs:   []string{"billing-mcp"},
	})
	if err != nil {
		log.Printf("load bundle warning: %v", err)
	} else if bundle.Prompt != nil {
		fmt.Println("Loaded Prompt:", bundle.Prompt.Content)
	}

	// 可选：将托管 Skill 同步到本地目录
	_, _ = client.SyncSkillsToDir(ctx, []string{"invoice-check"}, ".agent/skills")

	// 2. 开启多步 Agent Trace
	tr := client.StartTrace("BillingAgent", "查询 11 月账单并核对异常扣费")
	tr.SessionID = "sess_go_001"
	tr.UserID = "user_42"

	// 记录 LLM Span
	llmSpan := tr.StartSpan(doraeval.SpanLLM, "chat deepseek-chat", "分析账单查询意图")
	llmSpan.Model = "deepseek-chat"
	llmSpan.Provider = "deepseek"
	llmSpan.InputTokens = 520
	llmSpan.OutputTokens = 88
	llmSpan.CostUSD = 0.0004
	llmSpan.End("调用 query_bill(month='2026-11')", nil)

	// 记录 TOOL Span
	toolSpan := tr.StartSpan(doraeval.SpanTool, "query_bill", `{"month":"2026-11"}`)
	toolSpan.End(`{"total":1280.0,"anomalies":0}`, nil)

	// 结束并上传 Trace（支持 OTLP / Batch）
	if err := tr.Flush(ctx, "11 月账单总额 ¥1,280.00，未发现异常扣费。", nil); err != nil {
		log.Fatalf("flush trace failed: %v", err)
	}
	fmt.Println("Uploaded Trace ID:", tr.ID)
}
```

---

## 3. TypeScript / Node.js SDK（`@doraeval/sdk`）

### 3.1 引入方式

直接拷贝 `sdk/typescript/src/index.ts` 到你的项目，或通过 workspace / 本地路径依赖：

```bash
npm install ./sdk/typescript
```

### 3.2 完整接入示例

```typescript
import { DoraEvalClient } from '@doraeval/sdk'

const client = new DoraEvalClient({
  baseUrl: 'https://<YOUR_DOMAIN>/doraeval',
  serviceName: 'ts-assistant-agent',
  agentVersion: 'v1.0',
  cacheTtlMs: 60_000,
})

async function handleUserRequest(input: string) {
  // 1. 拉取托管 Prompt + Skills + MCP 配置
  const bundle = await client.loadBundle({
    promptSlug: 'assistant-sys',
    skillSlugs: ['web-research'],
    mcpSlugs: ['github'],
  })

  // 2. 启动 Trace 并自动包裹异步工具调用
  const tr = client.startTrace('TSAssistantAgent', input, {
    sessionId: 'sess_ts_01',
    tags: ['nodejs'],
  })

  const repoInfo = await tr.recordTool('github_get_repo', { repo: 'DoraEval' }, async () => {
    return { stars: 100, status: 'active' }
  })

  tr.addSpan({
    type: 'LLM',
    name: 'chat gpt-4o',
    model: 'gpt-4o',
    provider: 'openai',
    input: bundle.prompt?.active_content || '',
    output: `仓库状态正常: ${JSON.stringify(repoInfo)}`,
    latency_ms: 420,
    input_tokens: 380,
    output_tokens: 60,
    cost_usd: 0.0015,
  })

  const finalAnswer = `已查询仓库状态：${repoInfo.status}`
  await tr.flush(finalAnswer, 'OK')
  return finalAnswer
}
```

---

## 4. 生产最佳实践与注意事项

1. **生产环境强烈建议开启异步非阻塞上传**：
   - Python SDK 初始化时传入 `async_upload=True`，避免网络抖动影响 Agent 对话延迟；服务退出前调用 `client.flush()` / `client.close()`（SDK 已自动注册 `atexit` 兜底）。
   - Go 服务中可在 goroutine 中调用 `tr.Flush(ctx, ...)` 并设置带超时的独立 `context.WithTimeout(context.Background(), 5*time.Second)`。
2. **合理利用 TTL 缓存降低托管拉取延迟**：
   - `get_prompt` / `load_bundle` 默认缓存 `60s`，既保证零延迟热路径，又能在控制台切换 Prompt 版本后 1 分钟内全集群自动生效；若需要即时拉取可传 `force_refresh=True`（Python）或调用 `clear_cache()`。
3. **OTLP vs Batch 通道如何选择**：
   - **OTLP (`transport="otlp"`)**：完全遵循 OpenTelemetry `gen_ai.*` & `OpenInference` 规范，方便未来无缝切换或双写至任意 OTel Collector，推荐作为默认方案。
   - **Batch (`transport="batch"`)**：结构更直观，支持显式传入自定义 `tags`、`metadata`、`ttft_ms` 与精确的 `cost_usd`，适合需要自定义业务标签的场景。
4. **验证 SDK 单元测试**：
   ```bash
   # Python SDK 测试
   PYTHONPATH=sdk/python python -m unittest discover -s sdk/python/tests -v

   # Go SDK 测试
   cd sdk/go && go test -v ./...
   ```
