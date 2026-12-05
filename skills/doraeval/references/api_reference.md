# DoraEval REST API Reference

Base URL 格式：`https://<YOUR_DOMAIN>/doraeval` 或 `http://localhost:8080`。  
除 `/health` 与 `/v1/traces` 外，所有业务接口均挂载在 `/api/v1` 前缀下，支持可选查询参数 `?project_id=proj_default`。

---

## 1. 查询接口（Query）

| 模块 | Method & Path | 关键查询参数 / 说明 |
|---|---|---|
| 健康检查 | `GET /health` | 返回 `{"status":"ok","service":"doraeval","mascot":"EvalCat"}` |
| 项目列表 | `GET /api/v1/projects` | 返回项目列表 |
| 看板分析 | `GET /api/v1/analytics/overview` | 总 Trace 数、ERROR/Loop 数、P50/P95 延迟、Token/Cost、雷达图与版本排行 |
| 看板分析 | `GET /api/v1/analytics/trends` | 质量/延迟/成本趋势 |
| 看板分析 | `GET /api/v1/analytics/pareto` | 质量-成本帕累托前沿 |
| 看板分析 | `GET /api/v1/analytics/failure-modes` | 失败模式分布 |
| Trace 列表 | `GET /api/v1/traces` | `search`, `status` (`OK\|ERROR`), `has_loop` (`true\|false`), `tool`, `agent_version`, `session_id`, `turn_id`, `limit`, `offset` |
| Trace 详情 | `GET /api/v1/traces/:id` | 返回脱敏后的 Trace + `observations` + `scores` |
| Trace DAG 拓扑 | `GET /api/v1/traces/:id/graph` | 返回交互式节点/边与 `has_loop`/`loop_detail` |
| 完整调用日志 | `GET /api/v1/traces/:id/logs` | 返回按时间排序的脱敏 `trace` + `entries`（含 `doraeval.error`、`doraeval.call.request/response`、`doraeval.events`、`otel.events`） |
| 多轮 Session 聚合列表 | `GET /api/v1/sessions` | `search`, `status` (`OK\|ERROR`), `has_loop` (`true\|false`), `agent_version`, `min_turns`, `limit`, `offset` |
| 单 Session 多轮详情 | `GET /api/v1/sessions/:sessionId` | 返回 `summary`、按时间正序的 `turns`（含各轮脱敏 `observations` 与 `scores`）、`tool_usage` 与 `diagnosis_count` |
| 异常诊断列表 | `GET /api/v1/diagnoses` | `trace_id`, `status` (`OPEN\|RESOLVED\|IGNORED`), `category`, `severity` (`CRITICAL\|HIGH\|MEDIUM\|LOW`), `search`, `limit` |
| 单 Trace 诊断历史 | `GET /api/v1/traces/:id/diagnoses` | 返回该 Trace 保存的全部历史诊断记录 |
| 评测记录总览 | `GET /api/v1/scores` | `metric`, `source` (`LLM_JUDGE\|AUTO_RULE\|TRAJECTORY\|HUMAN\|ONLINE`), `passed` (`true\|false`), `search`, `limit` |
| 导出人工金标 | `GET /api/v1/scores/human-export` | 返回 `application/x-ndjson`（每行一条人工复核样本） |
| 数据集 | `GET /api/v1/datasets` / `GET /api/v1/datasets/:id` / `GET /api/v1/datasets/:id/items` | 列表、详情及样本明细 |
| 测评器 | `GET /api/v1/evaluators` / `GET /api/v1/evaluators/:id/calibration` | 列表及人机校准报告（Cohen's Kappa、2×2 混淆矩阵、分歧样本） |
| 实验 | `GET /api/v1/experiments` / `GET /api/v1/experiments/:id` / `GET /api/v1/experiments/:id/runs` / `GET /api/v1/experiments/:id/snapshot` / `GET /api/v1/experiments/:id/stream` | 实验列表、详情（含 `summary` 与 `skill_report`）、逐样本运行记录、冻结快照、SSE 进度流 |
| 实验对比 | `GET /api/v1/experiments/compare?ids=<base_id>,<cand_id>` | 返回 `metric_deltas`、改善/退化计数与 `item_diffs` |
| 被测目标 / 标注 / 规则 / 裁判 | `GET /api/v1/targets` / `GET /api/v1/annotation-queues` / `GET /api/v1/annotation-queues/:id/tasks` / `GET /api/v1/online-rules` / `GET /api/v1/settings/judge` | 注意 `GET /settings/judge` 永不返回明文 `api_key` |
| 4D Pocket 资产 | `GET /api/v1/prompts` / `GET /api/v1/prompts/:id` / `GET /api/v1/prompts/by-slug/:slug?var_k=v`<br>`GET /api/v1/skills` / `GET /api/v1/skills/by-slug/:slug` / `GET /api/v1/skills/by-slug/:slug/raw`<br>`GET /api/v1/mcp-servers` / `GET /api/v1/mcp-servers/export-config?slugs=...`<br>`GET /api/v1/registry/bundle?prompt_slug=...&skill_slugs=...&mcp_slugs=...` | 支持按 slug 获取渲染后 Prompt、原始 `SKILL.md`、标准 `mcpServers` JSON 及统一运行时 Bundle |

---

## 2. 编辑接口（Edit）

| 模块 | Method & Path | 请求体关键字段 |
|---|---|---|
| 数据集 | `POST /api/v1/datasets` / `DELETE /api/v1/datasets/:id` | `{ "name", "description", "version", "tags": [] }` |
| 样本增改删导 | `POST /api/v1/datasets/:id/items`<br>`PUT /api/v1/datasets/:id/items/:itemId`<br>`DELETE /api/v1/datasets/:id/items/:itemId`<br>`POST /api/v1/datasets/:id/import` | 样本：`{ "input", "expected_output", "expected_trajectory": [], "spec": CaseSpec, "metadata": {} }`<br>导入：`{ "jsonl": "每行一条样本JSON" }` |
| 测评器 | `POST /api/v1/evaluators` / `PUT /api/v1/evaluators/:id` / `DELETE /api/v1/evaluators/:id` | `{ "name", "metric_key", "category", "type", "description", "pass_threshold", "enabled", "config": {} }` |
| 诊断记录状态 | `PATCH /api/v1/diagnoses/:id` / `DELETE /api/v1/diagnoses/:id` | `{ "status": "OPEN\|RESOLVED\|IGNORED", "note": "复盘备注" }` |
| 人工打分 | `POST /api/v1/scores` | `{ "trace_id", "name", "value_numeric", "passed", "reasoning", "source": "HUMAN", "author" }` |
| 标注队列/提交 | `POST /api/v1/annotation-queues` / `POST /api/v1/annotation-tasks/:id/submit` | 提交：`{ "status": "COMPLETED\|SKIPPED", "rubric_scores": {}, "passed": true, "corrected_output", "notes", "promote_dataset_id" }` |
| 被测目标 | `POST /api/v1/targets` / `PUT /api/v1/targets/:id` / `DELETE /api/v1/targets/:id` | `{ "name", "type": "OPENAI_COMPATIBLE\|HTTP_WEBHOOK", "endpoint_url", "model", "prompt_version", "system_prompt", "config": {} }` |
| 线上评测规则 | `POST /api/v1/online-rules` / `PUT /api/v1/online-rules/:id` / `DELETE /api/v1/online-rules/:id` | `{ "name", "enabled", "sample_rate", "filter_agent_version", "filter_status", "evaluator_ids": [], "alert_threshold" }` |
| 裁判模型设置 | `PUT /api/v1/settings/judge` | `{ "provider", "base_url", "model", "api_key", "has_api_key", "use_cot", "use_escape_hatch", "position_swap" }` |
| 托管 Prompt | `POST /api/v1/prompts` / `DELETE /api/v1/prompts/:id`<br>`POST /api/v1/prompts/:id/versions`<br>`POST /api/v1/prompts/:id/activate` | 新版本：`{ "content", "model_hint", "commit_message", "activate": true }`<br>激活：`{ "version": 2 }` |
| 托管 Skill | `POST /api/v1/skills` / `PUT /api/v1/skills/:id` / `DELETE /api/v1/skills/:id` | `{ "name", "slug", "version", "description", "category", "tags": [], "skill_md", "resources": {}, "required_tools": [], "enabled": true }` |
| 托管 MCP | `POST /api/v1/mcp-servers` / `PUT /api/v1/mcp-servers/:id` / `DELETE /api/v1/mcp-servers/:id` | `{ "name", "slug", "version", "description", "transport": "streamable_http\|sse\|stdio", "endpoint_url", "command", "args": [], "headers": {}, "env": {}, "enabled": true }` |

---

## 3. 执行接口（Execute）

| 操作 | Method & Path | 请求体与行为 |
|---|---|---|
| 上报 Trace | `POST /v1/traces`（OTLP/HTTP JSON）<br>`POST /api/v1/ingest/batch` | 批量写入 Trace + Observations，自动脱敏并触发匹配的线上评测规则 |
| 即时评测 Trace | `POST /api/v1/traces/:id/evaluate` | `{ "evaluator_ids": [], "expected_output": "", "expected_trajectory": [], "spec": CaseSpec }`（留空 `evaluator_ids` 表示运行所有已启用测评器） |
| 批量评测整个 Session | `POST /api/v1/sessions/:sessionId/evaluate` | `{ "evaluator_ids": [] }`，对会话中全部轮次 Trace 逐一运行自动评测并落库 |
| 异常 Trace 诊断 | `POST /api/v1/traces/:id/diagnose` | `{ "mode": "auto\|rule_only", "extra_context": "" }`，分析脱敏日志并自动持久化到 `trace_diagnoses` |
| 沉淀 Trace | `POST /api/v1/traces/:id/promote` | `{ "target": "dataset\|annotation_queue", "dataset_id", "queue_id", "expected_output" }` |
| 测评器沙盒调试 | `POST /api/v1/evaluators/:id/dry-run` | `{ "input", "actual_output", "expected_output", "expected_trajectory": [], "actual_tools": [], "spec": CaseSpec }` |
| 创建并执行实验 | `POST /api/v1/experiments` | `{ "name", "mode": "execute\|replay\|skill_pair", "dataset_id", "target_id", "skill_id", "evaluator_ids": [], "trials_per_item": 1, "policy": EvalPolicy, "auto_run": true }` |
| 触发实验执行 | `POST /api/v1/experiments/:id/run[?sync=true]` | 不带 `sync=true` 异步执行（202）；带 `sync=true` 同步等待完成（200） |
| CI 质量门禁 | `POST /api/v1/experiments/:id/gate-check` | `{ "rules": [{"metric":"pass_at_1","operator":">=","value":0.8}] }`（空数组时采用默认门禁规则） |
| MCP 实时探活 | `POST /api/v1/mcp-servers/:id/ping` | 连接目标 MCP 执行 `tools/list` 并刷新 `health_status` 与 `tools` |
| Prompt 变量渲染 | `POST /api/v1/prompts/:id/render` | `{ "variables": {"k": "v"}, "version": 0 }` |

---

## 4. 关键结构 Schema

### `CaseSpec`（样本断言与 Skill 触发金标）
```json
{
  "turns": ["第二轮追问（可选）"],
  "calls": [
    {"name": "read_section", "turn": 1, "arguments": {"id": "s1"}, "result": {"found": true}, "status": "OK"}
  ],
  "ordered": true,
  "budget": {"tokens": 4000, "duration_ms": 15000},
  "should_trigger": true,
  "expected_changes": [
    {"action": "existing", "target_id": "q1", "topic": "认证"}
  ],
  "review": "approved"
}
```

### `EvalPolicy`（实验评分与放行策略）
```json
{
  "required": ["task_completion", "pii_guard"],
  "weights": {"task_completion": 2.0, "faithfulness": 1.0},
  "threshold": 0.75,
  "min_coverage": 0.9
}
```

### 异常诊断分类枚举（`TraceDiagnosis.category`）
`NETWORK_GATEWAY` | `UPSTREAM_LLM_ERROR` | `RATE_LIMIT` | `TIMEOUT` | `TOOL_FAILURE` | `CONTEXT_OVERFLOW` | `LOOP_STUCK` | `AUTH_CONFIG` | `AGENT_LOGIC` | `UNKNOWN`
