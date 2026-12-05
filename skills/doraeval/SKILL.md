---
name: doraeval
description: >-
  Official skill for operating the DoraEval AI Agent evaluation, trace observability,
  error diagnosis, and 4D Pocket asset registry platform. Use whenever the user asks to
  query traces, call logs, evaluation scores, error diagnoses, datasets, evaluators,
  experiments, or hosted prompts/skills/MCP servers; edit or curate datasets, cases,
  evaluator rubrics/thresholds, hosted prompts/skills/MCP assets, targets, online eval
  rules, or diagnosis status/notes; or execute on-demand trace evaluations, ERROR trace
  root-cause diagnosis, evaluator dry-runs, offline/replay/Skill paired experiments,
  CI quality gate checks, MCP health probes, or trace-to-dataset promotions.
---

# DoraEval Official Skill（查询 · 编辑 · 执行）

用于通过标准化 CLI 与 REST API 驱动 **DoraEval** 平台完成日常 **查询（Query）**、**编辑（Edit）** 与 **执行（Execute）** 工作。

- **辅助 CLI 脚本**：[`scripts/doraeval_cli.py`](./scripts/doraeval_cli.py)（纯 Python 3 标准库，零第三方依赖，支持 Windows / macOS / Linux）
- **完整接口与数据结构参考**：[`references/api_reference.md`](./references/api_reference.md)

---

## 1. 环境配置与连通性检查

所有操作前先确认目标实例地址环境变量（切勿将真实密钥或内网地址硬编码到仓库）：

```bash
export DORAEVAL_BASE_URL="https://<YOUR_DOMAIN>/doraeval"   # 或 http://localhost:8080
export DORAEVAL_PROJECT_ID="proj_default"                   # 可选，默认 proj_default
# 如实例使用自签名 HTTPS 证书，可加参数 --insecure 或设置 DORAEVAL_INSECURE_TLS=1
# 如实例前置了鉴权网关，可设置 DORAEVAL_API_TOKEN="<token>"
```

Windows PowerShell：

```powershell
$env:DORAEVAL_BASE_URL = "https://<YOUR_DOMAIN>/doraeval"
$env:DORAEVAL_PROJECT_ID = "proj_default"
```

先运行健康检查确认连通：

```bash
python skills/doraeval/scripts/doraeval_cli.py health
```

---

## 2. 安全操作护栏（Guardrails）

1. **先查后改（Read-before-Write）**：编辑 Evaluator、Skill、MCP Server、Target、Dataset Case 或 Online Rule 前，先查询当前对象；CLI 的 `update` 子命令默认自动先拉取原对象再合并修改字段，防止 `PUT` 覆盖丢失未传字段。
2. **删除需二次确认**：执行任何 `delete` 命令前，先向用户明确展示目标资源的 `id` 和 `name` 并获得确认。
3. **零凭据泄露**：严禁在对话、提交记录或文件中打印/保存明文 `api_key`、`token`、`Authorization` 或 `Cookie`；Trace 详情与调用日志查询接口已由后端自动脱敏。
4. **费用与耗时前置提醒**：执行大批量离线实验（`execute` / `skill_pair`）或对大量 Trace 批量运行 `LLM_JUDGE` 之前，先向用户说明样本数、试次数与预计模型调用规模。
5. **数据集金标复核意识**：从线上 Trace 沉淀到数据集且未提供 `expected_output` 的样本默认处于 `spec.review = "pending"`，参与正式实验前需经人工或明确的预期输出确认（`approved`）。

---

## 3. 核心能力速查

以下示例中的 `$CLI` 均指 `python skills/doraeval/scripts/doraeval_cli.py`。所有命令均支持全局参数 `--base-url`、`--project-id`、`--insecure`、`--timeout`。

### A. 查询工作（Query）

| 场景 | 命令示例 |
|---|---|
| 平台健康与看板概览 | `$CLI health` / `$CLI analytics overview` / `$CLI analytics failure-modes` / `$CLI analytics trends` / `$CLI analytics pareto` |
| 查询 Trace 列表 | `$CLI traces list --status ERROR --limit 20`（支持 `--has-loop true`、`--tool <name>`、`--session-id`、`--turn-id`、`--agent-version`、`--search`） |
| 查看单条 Trace / 拓扑 / 脱敏调用日志 | `$CLI traces get <trace_id>` / `$CLI traces graph <trace_id>` / `$CLI traces logs <trace_id>` |
| 按 Session 聚合查询多轮会话与时间轴 | `$CLI sessions list --min-turns 2 --limit 20` / `$CLI sessions get <session_id>` |
| 查询异常诊断记录 | `$CLI diagnoses list --status OPEN --severity CRITICAL` / `$CLI traces diagnoses <trace_id>` |
| 查询评测得分与 CoT 日志 | `$CLI scores list --passed false --metric faithfulness --limit 50`（支持 `--source LLM_JUDGE\|AUTO_RULE\|HUMAN`、`--search`） |
| 导出人工复核金标 JSONL | `$CLI scores export-human --output human_scores.jsonl` |
| 查询数据集与样本 | `$CLI datasets list` / `$CLI datasets get <dataset_id>` |
| 查询测评器与人机校准 Kappa | `$CLI evaluators list` / `$CLI evaluators calibration <evaluator_id>` |
| 查询实验、运行明细、快照与横向对比 | `$CLI experiments list` / `$CLI experiments get <exp_id>` / `$CLI experiments runs <exp_id>` / `$CLI experiments snapshot <exp_id>` / `$CLI experiments compare <base_id> <cand_id>` |
| 查询 4D Pocket 托管资产 | `$CLI prompts list` / `$CLI prompts get <id>` / `$CLI prompts by-slug <slug>` / `$CLI skills list` / `$CLI skills raw <slug>` / `$CLI mcp list` / `$CLI mcp export-config` / `$CLI registry bundle --prompt-slug <p> --skill-slugs <s1,s2>` |
| 查询目标、标注队列、线上规则与裁判配置 | `$CLI targets list` / `$CLI annotations queues` / `$CLI annotations tasks <queue_id>` / `$CLI online-rules list` / `$CLI judge get` |

### B. 编辑工作（Edit）

| 场景 | 命令示例 |
|---|---|
| 新建数据集 | `$CLI datasets create --name "核心问答回归集" --version v1.0 --description "高频与防幻觉样本"` |
| 新增 / 编辑 / 复核样本 | `$CLI datasets add-item <ds_id> --input "..." --expected "..." --trajectory "tool_a,tool_b" --spec-json '{"should_trigger":true,"review":"approved"}'`<br>`$CLI datasets update-item <ds_id> <item_id> --expected "..." --spec-json '{"review":"approved"}'` |
| JSONL 批量导入样本 | `$CLI datasets import <ds_id> --file cases.jsonl` |
| 新建 / 修改测评器 Rubric 与阈值 | `$CLI evaluators create --name "概念清晰度" --metric-key clarity --category L1_OUTCOME --type LLM_JUDGE --threshold 0.8 --rubric "..."`<br>`$CLI evaluators update <ev_id> --threshold 0.8 --rubric "..." --enabled true` |
| 托管 / 发布 / 切换 Prompt 版本 | `$CLI prompts create --name "文档助手" --slug doc-agent --content-file prompt.md`<br>`$CLI prompts add-version <prompt_id> --content-file prompt_v2.md --commit "优化拒答边界" --activate`<br>`$CLI prompts activate <prompt_id> --version 2` |
| 创建 / 更新托管 Skill | `$CLI skills create --name "文档整理" --slug organize --skill-md-file SKILL.md --description "..."`<br>`$CLI skills update <skill_id> --skill-md-file SKILL.md --version 1.1.0 --enabled true` |
| 创建 / 更新 MCP Server | `$CLI mcp create --name "知识库检索" --slug kb-mcp --transport streamable_http --endpoint-url "https://..."`<br>`$CLI mcp update <mcp_id> --enabled true` |
| 更新异常诊断状态与复盘备注 | `$CLI diagnoses update <diag_id> --status RESOLVED --note "已增加网关超时与备用模型降级"` |
| 写入人工复核打分 / 提交标注任务 | `$CLI scores create --trace-id <tr_id> --metric task_completion --score 0.9 --passed true --reasoning "核心要点准确"`<br>`$CLI annotations submit <task_id> --passed true --scores-json '{"task_completion":0.9}' --notes "复核通过"` |
| 创建 / 更新被测目标或线上规则 | `$CLI targets create --name "FolioAgent" --type HTTP_WEBHOOK --endpoint-url "https://..."`<br>`$CLI online-rules create --name "线上全量安全守卫" --sample-rate 1.0 --evaluator-ids "ev_pii_guard,ev_loop_detect"` |
| 配置 LLM-as-a-Judge（仅从环境变量读取 Key） | `$CLI judge set --base-url "https://api.deepseek.com/v1" --model "deepseek-chat" --api-key-env DEEPSEEK_API_KEY` |

### C. 执行工作（Execute）

| 场景 | 命令示例 |
|---|---|
| 对单条 Trace 运行自动评测 | `$CLI exec evaluate-trace <trace_id> [--evaluator-ids ev_task_comp,ev_faithful]` |
| 批量评测整个 Session 的全部轮次 | `$CLI exec evaluate-session <session_id> [--evaluator-ids ev_task_comp,ev_faithful]` |
| 对 ERROR Trace 结合日志做根因诊断并保存 | `$CLI exec diagnose-trace <trace_id> [--mode auto\|rule_only] [--extra-context "刚切换上游网关"]` |
| 将 Trace 沉淀到数据集或标注队列 | `$CLI exec promote-trace <trace_id> --target dataset --dataset-id <ds_id> --expected "理想回答要点"`<br>`$CLI exec promote-trace <trace_id> --target annotation_queue` |
| 测评器沙盒 Dry-Run 试跑 | `$CLI exec dry-run <ev_id> --input "..." --actual "..." --expected "..." --actual-tools "t1,t2"` |
| 创建并执行离线实验 / 轨迹重评 / Skill 配对实验 | `$CLI exec run-experiment --name "Skill A/B 验收" --mode skill_pair --dataset-id <ds_id> --target-id <tgt_id> --skill-id <sk_id> --evaluator-ids "ev_task_comp,ev_faithful" --trials 2 --wait` |
| 触发已有实验运行 | `$CLI exec trigger-experiment <exp_id> [--sync \| --wait]` |
| 执行 CI/CD 质量门禁检查 | `$CLI exec gate-check <exp_id> [--rules-json '[{"metric":"pass_at_1","operator":">=","value":0.8}]'] [--fail-on-gate]` |
| MCP Server 实时探活 | `$CLI exec ping-mcp <mcp_id>` |
| 渲染 Prompt 变量模板 | `$CLI exec render-prompt <prompt_id> --var role=架构师 --var lang=中文` |
| 任意端点兜底调用 | `$CLI raw GET /api/v1/projects` / `$CLI raw POST /api/v1/ingest/batch --file traces.json` |

---

## 4. 高频端到端工作流（Playbooks）

### 工作流 1：线上 ERROR Trace 故障排查与沉淀闭环
1. 筛选最近异常链路：`$CLI traces list --status ERROR --limit 10`
2. 查看脱敏完整调用日志与执行拓扑：`$CLI traces logs <trace_id>`
3. 触发日志根因诊断并自动落库：`$CLI exec diagnose-trace <trace_id> --mode auto`
4. 向用户汇报根因结论、异常传播链与 P0/P1 修复建议；如需要回归防线，将 Trace 沉淀到数据集：
   `$CLI exec promote-trace <trace_id> --target dataset --dataset-id <ds_id> --expected "<理想要点>"`
5. 修复完成后更新诊断记录状态：`$CLI diagnoses update <diag_id> --status RESOLVED --note "<修复PR与验证结果>"`

### 工作流 2：测评器 Rubric 调优与人机校准闭环
1. 查看人机一致性与分歧样本：`$CLI evaluators calibration <ev_id>`
2. 结合分歧样本中 `human_notes` 与 `judge_reason`，精炼 `rubric` 与 `pass_threshold`：
   `$CLI evaluators update <ev_id> --rubric "<新细则>" --threshold 0.8`
3. 使用 Bad Case 立即沙盒验证：`$CLI exec dry-run <ev_id> --input "..." --actual "..."`
4. 确认生效后，对目标 Trace 重新打分：`$CLI exec evaluate-trace <trace_id> --evaluator-ids <ev_id>`

### 工作流 3：Skill 上线前配对 A/B 验收（触发率 + 效果增量）
1. 上传或更新候选 Skill：`$CLI skills update <sk_id> --skill-md-file SKILL.md`（或 `skills create`）
2. 核查数据集是否包含正例（`should_trigger: true`）与易混淆反例（`should_trigger: false`），并确保样本均为 `approved`：`datasets get <ds_id>`
3. 确认被测目标为 `HTTP_WEBHOOK` 类型（见 `docs/SKILL_EVALUATION.md`）：`$CLI targets list`
4. 发起配对实验并等待完成：
   `$CLI exec run-experiment --name "Skill配对验收" --mode skill_pair --dataset-id <ds_id> --target-id <tgt_id> --skill-id <sk_id> --evaluator-ids "ev_task_comp,ev_faithful" --policy-json '{"required":["task_completion"],"threshold":0.75,"min_coverage":0.9}' --trials 2 --wait`
5. 检查返回的 `summary.skill_report`（有效配对覆盖率、基线 vs 候选通过率差、改善/退化数、TP/FP/FN/TN、F1、Token 与耗时增量）并执行门禁：`exec gate-check <exp_id> --fail-on-gate`

### 工作流 4：版本发布回归对比与 CI 质量门禁
1. 运行基线与候选两个实验（或使用 `replay` 模式重评录制轨迹）
2. 横向对比指标与逐样本 Diff：`$CLI experiments compare <baseline_exp_id> <candidate_exp_id>`
3. 重点检查 `regressed_count` 与退化样本详情；通过后再执行门禁放行：`$CLI exec gate-check <candidate_exp_id> --fail-on-gate`
