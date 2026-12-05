# 🔔 DoraEval — 哆啦A梦像素风 Agent 测评与可观测平台

基于 **Go (Gin + SQLite/PG+ClickHouse双模架构)** + **Vue 3 (TypeScript + Tailwind CSS + ECharts + Vue Flow)** 打造的企业级 AI Agent 测评与 Trace 可观测平台，融入 **16-bit 哆啦A梦未来道具像素美学** 与专属动画吉祥物 **「评评猫（EvalCat）」**。

## 核心能力
- **全链路 Trace 管理与可视化**：原生兼容 OpenTelemetry `OTLP/HTTP (/v1/traces)`（支持 `gen_ai.*` 与 `openinference.*` 语义规范），提供 **瀑布流时间轴（Waterfall）**、**交互式 DAG 执行拓扑图（含死循环自动标红检测）** 与 **Span Inspector**。
- **六层 25+ 指标体系**：覆盖 Outcome（含 `pass@k` / `pass^k`）、Trajectory（`strict`/`in_order`/`subset`/环路检测/步数效率）、Tool（F1/参数校验）、RAG（忠实度/幻觉）、Safety（策略/PII）与 Ops（P95 延迟/CPST 单次成功任务成本）。
- **测评器与 LLM-as-a-Judge 校准**：支持确定性规则、轨迹匹配、OpenAI-Compatible LLM 裁判（CoT + Escape Hatch + 离线仿真降级）以及 **人机校准（Cohen's Kappa & 混淆矩阵）**。
- **Braintrust 风格多实验横向 Diff 矩阵 & CI/CD 质量门禁**：并发多 Trial 调度、SSE 实时进度流、逐样本 Regression/Improvement 高亮对比、CI Gate 自动化卡点接口。
- **数据飞轮闭环**：生产异常 Trace → 任意门一键推送标注队列 / 沉淀 Golden Dataset → 线上采样评测规则告警。

## 快速启动（本地零依赖模式）

### 1. 启动 Go 后端（默认端口 `:8080`，内嵌 SQLite 零外部依赖）
```bash
cd backend
go run ./cmd/server
```

### 2. 启动 Vue 3 前端（默认端口 `:5173`）
```bash
cd frontend
pnpm install
pnpm dev
```

访问 `http://localhost:5173` 即可进入 **DoraEval** 像素控制台！

### 3. 企业生产基础设施栈（可选）
```bash
cd deploy
docker compose up -d
```

### 4. SDK 工具包、官方 Skill 与完整 Agent 接入指南
- 🤖 **DoraEval 官方 Agent Skill（查询 · 编辑 · 执行）**：[skills/doraeval/SKILL.md](./skills/doraeval/SKILL.md)（内含零依赖 CLI [`scripts/doraeval_cli.py`](./skills/doraeval/scripts/doraeval_cli.py) 与完整 API 参考 [`references/api_reference.md`](./skills/doraeval/references/api_reference.md)）
- 🧰 **官方 SDK 专属接入指南（Python / Go / TypeScript：资源托管 + Trace 上传）**：[docs/SDK_GUIDE.md](./docs/SDK_GUIDE.md)（源码见 `sdk/python`、`sdk/go`、`sdk/typescript`）
- 📖 **完整 Agent 平台接入指南（OTLP / Batch API / Webhook / CI 门禁 / 资产托管协议）**：[docs/AGENT_INTEGRATION_GUIDE.md](./docs/AGENT_INTEGRATION_GUIDE.md)
- 快速测试脚本：`sdk-examples/otel_python_example.py` 与 `sdk-examples/ingest_curl_example.sh`。
