<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import type { Evaluator, OnlineEvalRule } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const mascot = useMascotStore()

const rules = ref<OnlineEvalRule[]>([])
const evaluators = ref<Evaluator[]>([])
const showNew = ref(false)
const form = ref({
  name: '',
  sample_rate: 0.5,
  filter_agent_version: '',
  filter_status: '',
  evaluator_ids: [] as string[],
  alert_threshold: 0.8,
  enabled: true,
})

async function loadAll() {
  const [rs, evs] = await Promise.all([api.listOnlineRules(), api.listEvaluators()])
  rules.value = rs
  evaluators.value = evs
  if (!form.value.evaluator_ids.length && evs.length) {
    form.value.evaluator_ids = [evs[0].id]
  }
}

async function toggleRule(rule: OnlineEvalRule) {
  await api.updateOnlineRule(rule.id, { ...rule, enabled: !rule.enabled })
  await loadAll()
  mascot.setState('IDLE', `线上规则「${rule.name}」已${!rule.enabled ? '启用' : '暂停'}！`)
}

async function createRule() {
  if (!form.value.name.trim()) return
  await api.createOnlineRule(form.value)
  showNew.value = false
  form.value.name = ''
  await loadAll()
  mascot.setState('SUCCESS', '线上实时评测守卫规则已上线！', 3000)
}

async function removeRule(id: string) {
  await api.deleteOnlineRule(id)
  await loadAll()
}

function evalName(id: string) {
  return evaluators.value.find((e) => e.id === id)?.name || id
}

onMounted(loadAll)
</script>

<template>
  <div class="space-y-4">
    <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5">
        <PixelGadgetIcon name="shield" :size="24" />
        <div>
          <h1 class="font-pixel text-base text-doraInk">Online Evals & Guardrails · 线上实时评测监控</h1>
          <p class="text-xs text-doraMuted">针对通过 OTLP / SDK 实时上报的生产流量按采样率异步打分，低于阈值自动触发铃铛告警</p>
        </div>
      </div>
      <button @click="showNew = true" class="pixel-btn pixel-btn-blue text-xs">+ 新建线上规则</button>
    </div>

    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <div v-for="rule in rules" :key="rule.id" class="pixel-card p-4 space-y-3">
        <div class="flex items-start justify-between gap-2">
          <div>
            <div class="flex items-center gap-2">
              <h2 class="font-pixel text-sm text-doraInk">{{ rule.name }}</h2>
              <span
                class="pixel-badge"
                :class="rule.enabled ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-gray-200 text-doraMuted'"
              >
                {{ rule.enabled ? 'ACTIVE' : 'PAUSED' }}
              </span>
            </div>
            <div class="text-xs font-mono text-doraMuted mt-1">
              采样率: <b>{{ Math.round(rule.sample_rate * 100) }}%</b> · 告警门槛:
              <b>&lt; {{ (rule.alert_threshold * 100).toFixed(0) }}%</b>
            </div>
          </div>

          <div class="flex gap-1.5">
            <button @click="toggleRule(rule)" class="pixel-btn text-[10px] py-1 px-2">
              {{ rule.enabled ? '暂停' : '启用' }}
            </button>
            <button @click="removeRule(rule.id)" class="pixel-btn pixel-btn-red text-[10px] py-1 px-2">删除</button>
          </div>
        </div>

        <div class="flex flex-wrap gap-1.5">
          <span v-for="eid in rule.evaluator_ids" :key="eid" class="pixel-badge bg-[#E0F4FF] text-doraBlue">
            {{ evalName(eid) }}
          </span>
        </div>

        <div class="grid grid-cols-3 gap-2 text-center pt-2 border-t-2 border-doraInk/15">
          <div class="p-2 bg-[#F8FAFC] border border-doraInk/25 rounded">
            <div class="text-[10px] font-pixel text-doraMuted">命中流量</div>
            <div class="font-pixel text-lg text-doraInk">{{ rule.hit_count }}</div>
          </div>
          <div class="p-2 bg-[#FEE2E2] border border-doraInk/25 rounded">
            <div class="text-[10px] font-pixel text-doraRed">触发告警</div>
            <div class="font-pixel text-lg text-doraRed">{{ rule.alert_count }}</div>
          </div>
          <div class="p-2 bg-[#FEF3C7] border border-doraInk/25 rounded">
            <div class="text-[10px] font-pixel text-[#B45309]">过滤范围</div>
            <div class="text-[11px] font-bold truncate mt-1">{{ rule.filter_agent_version || '全部 Agent' }}</div>
          </div>
        </div>
      </div>
    </div>

    <!-- Modal -->
    <div v-if="showNew" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNew = false">
      <div class="pixel-card max-w-lg w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">新建线上实时评测规则</h3>
        <input v-model="form.name" placeholder="规则名称（如 生产全量幻觉与合规抽检）" class="pixel-input w-full" />
        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-bold mb-1">采样率 ({{ Math.round(form.sample_rate * 100) }}%)</label>
            <input v-model.number="form.sample_rate" type="range" min="0.05" max="1" step="0.05" class="w-full" />
          </div>
          <div>
            <label class="block text-xs font-bold mb-1">低分告警阈值 ({{ Math.round(form.alert_threshold * 100) }}%)</label>
            <input v-model.number="form.alert_threshold" type="range" min="0.3" max="1" step="0.05" class="w-full" />
          </div>
        </div>
        <input v-model="form.filter_agent_version" placeholder="限定 Agent 版本（留空表示全部生产流量）" class="pixel-input w-full" />
        <div>
          <label class="block text-xs font-bold mb-1">绑定测评器</label>
          <div class="grid grid-cols-2 gap-1.5 max-h-36 overflow-auto p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <label v-for="ev in evaluators" :key="ev.id" class="flex items-center gap-1.5 text-xs">
              <input type="checkbox" :value="ev.id" v-model="form.evaluator_ids" class="accent-[#009EE3]" />
              <span class="truncate">{{ ev.name }}</span>
            </label>
          </div>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showNew = false" class="pixel-btn text-xs">取消</button>
          <button @click="createRule" class="pixel-btn pixel-btn-blue text-xs">保存并启用</button>
        </div>
      </div>
    </div>
  </div>
</template>
