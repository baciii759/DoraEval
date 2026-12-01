# DoraEval Skill 评测方案

同一批任务回答两个问题：Agent 是否在合适的时候选择了 Skill，以及使用它是否改善了实际结果。

1. **用例和金标**。每条用例标明应触发或不应触发，纳入自然表达、容易混淆的近邻反例和多轮改口。另给出可检查的结果、必需工具步骤和预算。来自线上 Trace 的原回答先待复核。
2. **配对运行**。同一目标、模型、输入与评分器，在独立会话中分别运行禁用 Skill 的基线和可自主选择候选 Skill 的版本。冻结 Skill 内容与资源摘要，按同一用例和试次配对。通过已接入的 HTTP 目标获取实际选择、轨迹、输出和用量。缺少运行证据时记为未知。
3. **指标**。触发环节汇总 TP、FP、FN、TN，计算准确率、精确率、召回率、F1 和误触发率。执行环节检查必需步骤、结构化产出和最终任务质量。对照报告给出任务通过率差、改善与退化数、有效配对覆盖率，以及有测量的 Token、耗时差。分母为零时显示数据不足。
4. **评分与发布**。能确定的字段、目标位置和工具参数先用规则评分。开放内容用 rubric 裁判，并以人工标注校准。必过项、最低覆盖率与回归阈值分别设门禁。一次调用成功不能代替任务完成，缺少数据不能放行。
5. **验收**。固定多主题文档整理样例，预期补充两个不同问题、新建一个问题且预览不写原文。旧版把所有内容写进同一个问题时必须失败。用应触发、近邻反例、漏触发、误触发及证据缺失的样本验证报告计算。

方法依据：[OpenAI 技能评测实践](https://developers.openai.com/blog/eval-skills) 与 [Anthropic 技能构建指南，第 3 章](https://resources.anthropic.com/hubfs/The-Complete-Guide-to-Building-Skill-for-Claude.pdf#page=15)。两者均建议把触发测试与功能测试分开，对同一任务比较启用和禁用 Skill 后的结果。本文的指标组合和发布策略是 DoraEval 的实现方案。

## HTTP 目标接入

Skill 配对实验要求目标支持 `HTTP_WEBHOOK`。DoraEval 为每组运行生成独立的 `session_id`。基线请求的 `skill_eval.arm` 为 `baseline`，`available_skills` 为空数组。接入方应在该组禁用 `skill_id` 指定的 Skill，即使运行环境已预装它。实验分组和 ID 供运行时控制，模型只看该组可用的 Skill。候选组在 `available_skills` 中收到冻结的 Skill，由目标 Agent 自主选择。

以下是候选组第一轮收到的 POST 请求示例。

```json
{
  "session_id": "eval_example",
  "turn": 1,
  "input": "请归纳这段会话",
  "messages": [{"role": "user", "content": "请归纳这段会话"}],
  "skill_eval": {
    "arm": "candidate", "skill_id": "sk_example",
    "available_skills": [{
      "id": "sk_example", "slug": "organize", "version": "1.0",
      "name": "会话整理", "description": "按问题归纳多轮对话",
      "skill_md": "按主题生成变更列表。", "resources": {}, "required_tools": []
    }]
  }
}
```

用例的 `input` 是第一轮，`spec.turns` 依次追加后续用户消息。`messages` 包含截至本轮的实际对话记录。仅 `metadata.target_input` 会作为 Webhook 的 `metadata` 传给目标。期望答案、触发标签和评分规则只供评测器使用。

成功时目标返回 HTTP 2xx 和 JSON 对象。每轮都用 `selected_skills` 列出实际使用的 Skill ID 或 slug。明确未使用时返回 `[]`，无法观测时省略该字段。工具状态和参数应来自实际调用。

```json
{
  "output": "整理完成",
  "selected_skills": ["organize"],
  "tools": [{"name": "read_section", "arguments": {"id": "s1"}, "result": {"found": true}, "status": "OK"}],
  "input_tokens": 38,
  "output_tokens": 7,
  "cost_usd": 0,
  "preview_unchanged": true
}
```

`output` 必须是字符串。工具仅上报名称时，平台仍能核对工具名称，参数和结果断言需要结构化调用记录。输入与输出 Token 均为当前一轮的非负整数，费用以美元为单位。返回 0 表示实际测得零，未采集时省略。`preview_unchanged` 表示目标已核对当前原文与用例初始内容是否一致。最终预览需要本轮证据，任一轮明确报告原文已变更即判为已变更。

## 报告分母

| 指标 | 计算范围 |
| --- | --- |
| 触发准确率 / 精确率 / 召回率 / F1 / 误触发率 | 仅使用候选组执行完成、存在触发金标且选择可判的试次。分母分别为已知试次数、TP + FP、TP + FN、2TP + FP + FN、FP + TN。任一轮使用即记为触发，所有轮都明确未使用才记为未触发。 |
| 有效配对覆盖率 | 有效配对数 ÷ 计划配对数。按用例 ID 和试次编号匹配，两组都需有任务结论及选择证据，基线须确认未使用待测 Skill。 |
| 任务通过率差 | 在同一批有效配对上，候选通过率减去基线通过率。改善和退化分别统计从失败变为通过、从通过变为失败的配对数。 |
| Token 和耗时差 | 在有效配对中进一步选择两组均有相应用量的配对。先计算每对候选减基线的差，再求均值。Token 需各轮输入与输出用量完整。耗时依次累加本次各轮目标请求时间，单位为毫秒。 |

没有有效分母的指标返回 `null`。裁判不可用会降低效果对比的覆盖率，候选组已记录的实际触发仍可用于触发评测。
