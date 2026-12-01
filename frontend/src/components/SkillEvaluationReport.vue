<script setup lang="ts">
import type { SkillReport } from '../api/types'
defineProps<{ report: SkillReport }>()
const pct = (v: number | null) => v == null ? '数据不足' : (100*v).toFixed(1)+'%'
const delta = (v: number | null, unit: string, scale = 1) => v == null ? '数据不足' : (v>0?'+':'')+(v*scale).toFixed(1)+unit
</script>

<template>
  <section aria-label="Skill 配对报告" class="border-y border-doraInk/20 py-3 space-y-3">
    <div class="flex gap-3 flex-wrap items-baseline"><h3 class="text-sm font-bold">Skill 配对报告</h3><span class="text-xs text-doraMuted">有效配对 {{ report.valid_pairs }} / {{ report.planned_pairs }} · 覆盖率 {{ pct(report.pair_coverage) }}</span></div>
    <div class="grid grid-cols-2 md:grid-cols-4 gap-3 text-sm">
      <div><span class="text-xs text-doraMuted">基线通过率</span><p class="font-bold">{{ pct(report.baseline_pass_rate) }}</p></div>
      <div><span class="text-xs text-doraMuted">候选通过率</span><p class="font-bold">{{ pct(report.candidate_pass_rate) }}</p></div>
      <div><span class="text-xs text-doraMuted">候选较基线</span><p class="font-bold">{{ delta(report.pass_rate_delta, ' 个百分点', 100) }}</p></div>
      <div><span class="text-xs text-doraMuted">改善 / 退化</span><p class="font-bold">{{ report.improvements }} / {{ report.regressions }}</p></div>
    </div>
    <details class="text-xs"><summary class="cursor-pointer font-semibold">触发质量与开销</summary>
      <p class="mt-2">触发证据已知 {{ report.trigger_known }}，未知 {{ report.trigger_unknown }}。命中 TP {{ report.tp }}，误触发 FP {{ report.fp }}，漏触发 FN {{ report.fn }}，正确未触发 TN {{ report.tn }}。</p>
      <p class="mt-1">准确率 {{ pct(report.accuracy) }} · 精确率 {{ pct(report.precision) }} · 召回率 {{ pct(report.recall) }} · F1 {{ pct(report.f1) }} · 误触发率 {{ pct(report.false_positive_rate) }}</p>
      <p class="mt-1">平均 Token 增量 {{ delta(report.mean_token_delta, '') }}（{{ report.token_pairs }} 对） · 平均耗时增量 {{ delta(report.mean_latency_delta_ms, ' ms') }}（{{ report.latency_pairs }} 对）</p>
    </details>
  </section>
</template>
