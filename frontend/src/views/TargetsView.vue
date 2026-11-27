<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import type { AgentTarget, JudgeSettings } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const mascot = useMascotStore()

const targets = ref<AgentTarget[]>([])
const judge = ref<JudgeSettings>({
  provider: 'openai_compatible',
  base_url: 'https://api.openai.com/v1',
  model: 'gpt-4o-mini',
  api_key: '',
  has_api_key: false,
  use_cot: true,
  use_escape_hatch: true,
  position_swap: true,
})
const savedBanner = ref('')

const showNewTarget = ref(false)
const targetForm = ref({
  name: '',
  type: 'OPENAI_COMPATIBLE',
  endpoint_url: 'https://api.openai.com/v1',
  model: 'gpt-4o-mini',
  prompt_version: 'v1.0',
  system_prompt: '你是一个严谨且乐于助人的 AI Agent。',
  api_key: '',
})

async function loadAll() {
  const [tgts, st] = await Promise.all([api.listTargets(), api.getJudgeSettings()])
  targets.value = tgts
  judge.value = { ...st, api_key: '' }
}

async function saveJudge() {
  const updated = await api.updateJudgeSettings(judge.value)
  judge.value = { ...updated, api_key: '' }
  savedBanner.value = 'LLM-as-a-Judge 配置已保存！'
  mascot.setState('SUCCESS', '裁判模型配置已更新！已启用 CoT + Escape Hatch 消偏准则！', 3500)
  setTimeout(() => (savedBanner.value = ''), 3000)
}

async function createTarget() {
  if (!targetForm.value.name.trim()) return
  await api.createTarget({
    name: targetForm.value.name,
    type: targetForm.value.type,
    endpoint_url: targetForm.value.endpoint_url,
    model: targetForm.value.model,
    prompt_version: targetForm.value.prompt_version,
    system_prompt: targetForm.value.system_prompt,
    config: targetForm.value.api_key ? { api_key: targetForm.value.api_key } : {},
  })
  showNewTarget.value = false
  targetForm.value.name = ''
  await loadAll()
  mascot.setState('SUCCESS', '新的被测 Agent Target 已注册成功！', 3000)
}

async function deleteTarget(id: string) {
  await api.deleteTarget(id)
  await loadAll()
}

onMounted(loadAll)
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
    <!-- Left: Agent Target Registry -->
    <div class="lg:col-span-7 space-y-4">
      <div class="pixel-card p-4 flex items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <PixelGadgetIcon name="bot" :size="22" />
          <div>
            <h1 class="font-pixel text-base text-doraInk">Agent Targets & Prompt Registry</h1>
            <p class="text-xs text-doraMuted">管理被测 Agent 端点、Prompt 版本或使用内置高仿真多步 Agent</p>
          </div>
        </div>
        <button @click="showNewTarget = true" class="pixel-btn pixel-btn-blue text-xs">+ 注册被测 Agent</button>
      </div>

      <div class="space-y-3">
        <div v-for="t in targets" :key="t.id" class="pixel-card p-4 space-y-2">
          <div class="flex items-start justify-between gap-2">
            <div>
              <div class="flex items-center gap-2 flex-wrap">
                <h2 class="font-pixel text-sm text-doraInk">{{ t.name }}</h2>
                <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">{{ t.type }}</span>
                <span class="pixel-badge bg-[#FEF3C7] text-[#B45309]">{{ t.prompt_version }}</span>
              </div>
              <div class="text-xs font-mono text-doraMuted mt-1">
                Model: <b>{{ t.model }}</b>
                <span v-if="t.endpoint_url"> · Endpoint: {{ t.endpoint_url }}</span>
              </div>
            </div>
            <button
              v-if="t.type !== 'BUILTIN_MOCK'"
              @click="deleteTarget(t.id)"
              class="text-xs text-doraRed font-bold hover:underline"
            >
              删除
            </button>
          </div>

          <div class="p-2.5 bg-[#F8FAFC] border-2 border-doraInk/20 rounded text-xs font-mono text-doraInk">
            <div class="text-[10px] text-doraMuted mb-0.5">SYSTEM PROMPT</div>
            {{ t.system_prompt }}
          </div>
        </div>
      </div>
    </div>

    <!-- Right: LLM-as-a-Judge Configuration -->
    <div class="lg:col-span-5 pixel-card p-5 space-y-3.5">
      <div class="flex items-center gap-2 border-b-2 border-doraInk/15 pb-2.5">
        <PixelGadgetIcon name="bell" :size="20" />
        <div>
          <h2 class="font-pixel text-sm text-doraInk">LLM-as-a-Judge 裁判引擎配置</h2>
          <p class="text-xs text-doraMuted">支持任意 OpenAI-Compatible API；未填 Key 时自动启用离线仿真裁判</p>
        </div>
      </div>

      <div v-if="savedBanner" class="p-2 bg-[#DCFCE7] border-2 border-doraGreen rounded text-xs font-bold text-doraGreen">
        ✓ {{ savedBanner }}
      </div>

      <div>
        <label class="block text-xs font-bold mb-1">OpenAI-Compatible Base URL</label>
        <input v-model="judge.base_url" placeholder="https://api.openai.com/v1" class="pixel-input w-full font-mono text-xs" />
      </div>

      <div>
        <label class="block text-xs font-bold mb-1">Judge Model（建议跨模型家族以消除 Self-Bias）</label>
        <input v-model="judge.model" placeholder="gpt-4o / deepseek-chat / qwen-max" class="pixel-input w-full font-mono text-xs" />
      </div>

      <div>
        <label class="block text-xs font-bold mb-1">
          API Key
          <span class="pixel-badge ml-1" :class="judge.has_api_key ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEF3C7] text-[#B45309]'">
            {{ judge.has_api_key ? '已配置真实 Key' : '离线仿真模式' }}
          </span>
        </label>
        <input
          v-model="judge.api_key"
          type="password"
          placeholder="sk-... (留空保持现有状态或使用内置仿真裁判)"
          class="pixel-input w-full font-mono text-xs"
        />
      </div>

      <div class="space-y-2 pt-2 border-t-2 border-doraInk/15 text-xs">
        <div class="font-pixel text-[11px] text-doraInk">Anthropic / OpenAI 权威裁判消偏准则</div>
        <label class="flex items-center gap-2 cursor-pointer">
          <input type="checkbox" v-model="judge.use_cot" class="accent-[#009EE3]" />
          <span><b>CoT-Before-Score</b>：强制先输出推理过程再给分</span>
        </label>
        <label class="flex items-center gap-2 cursor-pointer">
          <input type="checkbox" v-model="judge.use_escape_hatch" class="accent-[#009EE3]" />
          <span><b>Escape Hatch</b>：上下文缺失时允许返回 UNKNOWN</span>
        </label>
        <label class="flex items-center gap-2 cursor-pointer">
          <input type="checkbox" v-model="judge.position_swap" class="accent-[#009EE3]" />
          <span><b>Pairwise Position Swap</b>：A/B 对比互换位置消除位置偏置</span>
        </label>
      </div>

      <button @click="saveJudge" class="pixel-btn pixel-btn-blue w-full">保存裁判配置</button>
    </div>

    <!-- Modal: Register Target -->
    <div v-if="showNewTarget" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNewTarget = false">
      <div class="pixel-card max-w-lg w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">注册新的被测 Agent Target</h3>
        <input v-model="targetForm.name" placeholder="Agent 名称（如 BillingAgent v3.0）" class="pixel-input w-full" />
        <div class="grid grid-cols-2 gap-2">
          <select v-model="targetForm.type" class="pixel-select">
            <option value="OPENAI_COMPATIBLE">OpenAI Compatible API</option>
            <option value="HTTP_WEBHOOK">Custom Agent Webhook</option>
            <option value="BUILTIN_MOCK">Built-in Simulator</option>
          </select>
          <input v-model="targetForm.prompt_version" placeholder="Prompt 版本 (如 v3.0)" class="pixel-input" />
        </div>
        <input v-model="targetForm.endpoint_url" placeholder="Endpoint URL" class="pixel-input w-full font-mono text-xs" />
        <div class="grid grid-cols-2 gap-2">
          <input v-model="targetForm.model" placeholder="Model (如 gpt-4o)" class="pixel-input font-mono text-xs" />
          <input v-model="targetForm.api_key" type="password" placeholder="API Key (可选)" class="pixel-input font-mono text-xs" />
        </div>
        <textarea v-model="targetForm.system_prompt" rows="3" placeholder="System Prompt" class="pixel-textarea w-full text-xs"></textarea>
        <div class="flex justify-end gap-2">
          <button @click="showNewTarget = false" class="pixel-btn text-xs">取消</button>
          <button @click="createTarget" class="pixel-btn pixel-btn-blue text-xs">保存注册</button>
        </div>
      </div>
    </div>
  </div>
</template>
