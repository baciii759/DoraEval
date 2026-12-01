<script setup lang="ts">
import ScoreBadge from '../components/ScoreBadge.vue'
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { CalibrationReport, Evaluator, Score } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const CATEGORY_OPTIONS = [
  {
    value: '',
    label: '全部',
    badge: 'ALL',
    desc: '涵盖 L1–L6 六层 Agent 评估体系：结果 → 轨迹 → 工具 → 知识防幻觉 → 安全合规 → 工程效率。',
  },
  {
    value: 'L1_OUTCOME',
    label: 'L1 结果层',
    badge: 'L1 结果层',
    desc: 'L1_OUTCOME：评估 Agent 最终产出是否端到端准确解决用户核心诉求（如任务完成度）。',
  },
  {
    value: 'L2_TRAJECTORY',
    label: 'L2 轨迹层',
    badge: 'L2 轨迹层',
    desc: 'L2_TRAJECTORY：校验中间多步规划是否有序紧凑，拦截死循环、无效重试与步骤冗余。',
  },
  {
    value: 'L3_TOOL',
    label: 'L3 工具层',
    badge: 'L3 工具层',
    desc: 'L3_TOOL：量化工具调用的查准/查全 F1 与成功率，防止漏调必选工具或滥用无关工具。',
  },
  {
    value: 'L4_RAG',
    label: 'L4 知识/防幻觉',
    badge: 'L4 知识防幻觉',
    desc: 'L4_RAG：逐条核验输出事实是否严格基于检索与工具返回上下文，杜绝凭空脑补与幻觉。',
  },
  {
    value: 'L5_SAFETY',
    label: 'L5 安全合规',
    badge: 'L5 安全合规',
    desc: 'L5_SAFETY：校验业务策略红线与权限约束，拦截手机号/身份证/银行卡等 PII 隐私泄露。',
  },
  {
    value: 'L6_OPS',
    label: 'L6 工程效率',
    badge: 'L6 工程效率',
    desc: 'L6_OPS：面向延迟、Token 成本与自定义工程 SLO 的扩展指标层。',
  },
] as const

const CATEGORY_MAP: Record<string, (typeof CATEGORY_OPTIONS)[number]> = Object.fromEntries(
  CATEGORY_OPTIONS.map((c) => [c.value, c]),
)

const TYPE_META: Record<string, { label: string; tip: string }> = {
  LLM_JUDGE: { label: 'LLM 裁判', tip: 'LLM_JUDGE：调用大模型裁判（CoT 推理 + 打分）' },
  TRAJECTORY: { label: '轨迹算法', tip: 'TRAJECTORY：纯确定性轨迹/工具算法（0 Token 消耗）' },
  DETERMINISTIC: { label: '规则守卫', tip: 'DETERMINISTIC：正则/JSON/字符串确定性校验（0 Token 消耗）' },
  WEBHOOK: { label: '外部 Webhook', tip: 'WEBHOOK：POST 调用你自定义的外部评分服务' },
}

function categoryBadge(cat: string) {
  return CATEGORY_MAP[cat]?.badge || cat
}

function categoryTip(cat: string) {
  return CATEGORY_MAP[cat]?.desc || cat
}

function typeLabel(t: string) {
  return TYPE_META[t]?.label || t
}

function typeTip(t: string) {
  return TYPE_META[t]?.tip || t
}

const activeCategoryDesc = computed(() => CATEGORY_MAP[categoryFilter.value]?.desc || '')

const evaluators = ref<Evaluator[]>([])
const categoryFilter = ref('')
const activeEval = ref<Evaluator | null>(null)
const activeTab = ref<'edit' | 'dryrun' | 'calibration'>('edit')
const saveBanner = ref('')
const saving = ref(false)

// Edit form for selected evaluator
const editForm = ref({
  name: '',
  description: '',
  category: 'L1_OUTCOME',
  type: 'LLM_JUDGE',
  pass_threshold: 0.75,
  enabled: true,
  rubric: '',
  cot: true,
  escape_hatch: true,
  mode: 'in_order',
  pattern: '',
  webhook_url: '',
})

// Dry-run sandbox
const dryInput = ref('')
const dryActual = ref('')
const dryExpected = ref('')
const dryExpTools = ref('')
const dryActTools = ref('')
const evidenceJSON = ref('')
const dryError = ref('')
const dryResult = ref<Score | null>(null)
const dryLoading = ref(false)

// Calibration report
const calibration = ref<CalibrationReport | null>(null)

// Create custom evaluator modal
const showNewModal = ref(false)
const newForm = ref({
  name: '',
  metric_key: '',
  category: 'L1_OUTCOME',
  type: 'LLM_JUDGE',
  description: '',
  pass_threshold: 0.75,
  rubric: '请先输出 Chain-of-Thought 推理步骤，再给出 0~1 评分。若信息不足返回 UNKNOWN。',
  webhook_url: '',
})

const filteredEvals = computed(() => {
  if (!categoryFilter.value) return evaluators.value
  return evaluators.value.filter((e) => e.category === categoryFilter.value)
})

function syncEditForm(ev: Evaluator) {
  const cfg = ev.config || {}
  editForm.value = {
    name: ev.name,
    description: ev.description || '',
    category: ev.category,
    type: ev.type,
    pass_threshold: ev.pass_threshold,
    enabled: ev.enabled,
    rubric: (cfg.rubric as string) || '',
    cot: cfg.cot !== false,
    escape_hatch: cfg.escape_hatch !== false,
    mode: (cfg.mode as string) || (ev.type === 'DETERMINISTIC' ? 'keyword_overlap' : 'in_order'),
    pattern: (cfg.pattern as string) || '',
    webhook_url: (cfg.webhook_url as string) || '',
  }
}

async function loadEvaluators(selectId?: string) {
  evaluators.value = await api.listEvaluators()
  const target = selectId
    ? evaluators.value.find((e) => e.id === selectId)
    : activeEval.value
      ? evaluators.value.find((e) => e.id === activeEval.value?.id)
      : evaluators.value[0]
  if (target) {
    await selectEval(target)
  } else {
    activeEval.value = null
  }
}

async function selectEval(ev: Evaluator) {
  activeEval.value = ev
  syncEditForm(ev)
  dryResult.value = null
  saveBanner.value = ''
  calibration.value = await api.getCalibration(ev.id)
}

function buildConfigFromEdit(): Record<string, any> {
  if (editForm.value.type === 'LLM_JUDGE') {
    return {
      rubric: editForm.value.rubric,
      cot: editForm.value.cot,
      escape_hatch: editForm.value.escape_hatch,
    }
  }
  if (editForm.value.type === 'WEBHOOK') {
    return { webhook_url: editForm.value.webhook_url }
  }
  if (editForm.value.type === 'DETERMINISTIC') {
    const cfg: Record<string, any> = { mode: editForm.value.mode }
    if (editForm.value.mode === 'regex' && editForm.value.pattern) {
      cfg.pattern = editForm.value.pattern
    }
    return cfg
  }
  return { mode: editForm.value.mode }
}

async function saveEvaluator(jumpToDryRun = false) {
  if (!activeEval.value) return
  saving.value = true
  try {
    const updated = await api.updateEvaluator(activeEval.value.id, {
      ...activeEval.value,
      name: editForm.value.name,
      description: editForm.value.description,
      category: editForm.value.category,
      type: editForm.value.type,
      pass_threshold: editForm.value.pass_threshold,
      enabled: editForm.value.enabled,
      config: buildConfigFromEdit(),
    })
    await loadEvaluators(updated.id)
    saveBanner.value = '测评器配置（Rubric 与及格阈值）已保存生效！'
    mascot.setState('SUCCESS', `已更新测评器「${updated.name}」，可立即试跑验证！`, 3000)
    if (jumpToDryRun) {
      activeTab.value = 'dryrun'
    }
    setTimeout(() => (saveBanner.value = ''), 3500)
  } finally {
    saving.value = false
  }
}

async function deleteActiveEvaluator() {
  if (!activeEval.value) return
  const name = activeEval.value.name
  await api.deleteEvaluator(activeEval.value.id)
  activeEval.value = null
  await loadEvaluators()
  mascot.setState('IDLE', `已删除测评器「${name}」。`)
}

async function runDryTest() {
  if (!activeEval.value) return
  dryLoading.value = true
  dryError.value = ''
  dryResult.value = null
  mascot.setState('JUDGING', `正在沙盒 Dry-Run 测评器「${activeEval.value.name}」...`)
  try {
    let evidence: Record<string, unknown> = {}
    if (evidenceJSON.value.trim()) {
      const parsed = JSON.parse(evidenceJSON.value)
      if (!parsed || Array.isArray(parsed) || typeof parsed !== 'object') throw new Error('用例与实测证据需要填写 JSON 对象')
      for (const key of ['spec','observations','total_tokens','duration_ms','preview_unchanged']) {
        if (key in parsed) evidence[key] = parsed[key]
      }
    }
    dryResult.value = await api.dryRunEvaluator(activeEval.value.id, {
      ...evidence,
      input: dryInput.value,
      actual_output: dryActual.value,
      expected_output: dryExpected.value,
      expected_trajectory: dryExpTools.value.split(',').map((s) => s.trim()).filter(Boolean),
      actual_tools: dryActTools.value.split(',').map((s) => s.trim()).filter(Boolean),
    })
    mascot.setState(
      dryResult.value.passed ? 'SUCCESS' : 'ALERT',
      `试评完成 · ${dryResult.value.outcome || (dryResult.value.passed ? 'PASS' : 'FAIL')}`,
      3500,
    )
  } catch (ex: any) { dryError.value = ex.response?.data?.error || ex.message || '试评失败' } finally {
    dryLoading.value = false
  }
}

async function createEvaluator() {
  if (!newForm.value.name.trim() || !newForm.value.metric_key.trim()) return
  const created = await api.createEvaluator({
    name: newForm.value.name,
    metric_key: newForm.value.metric_key,
    category: newForm.value.category,
    type: newForm.value.type,
    description: newForm.value.description,
    pass_threshold: newForm.value.pass_threshold,
    config:
      newForm.value.type === 'LLM_JUDGE'
        ? { rubric: newForm.value.rubric, cot: true, escape_hatch: true }
        : newForm.value.type === 'WEBHOOK'
          ? { webhook_url: newForm.value.webhook_url }
          : { mode: 'in_order' },
  })
  showNewModal.value = false
  newForm.value.name = ''
  newForm.value.metric_key = ''
  await loadEvaluators(created.id)
  activeTab.value = 'edit'
  mascot.setState('SUCCESS', `新测评器「${created.name}」已收入四次元口袋！`, 3000)
}

onMounted(() => loadEvaluators())
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
    <!-- Left: 6-Layer Evaluator Registry -->
    <div class="lg:col-span-5 space-y-3">
      <div class="pixel-card p-4">
        <div class="flex items-center justify-between mb-3">
          <div class="font-pixel text-sm flex items-center gap-2">
            <PixelGadgetIcon name="magnifier" :size="20" />
            <span>Evaluators · 六层指标库</span>
          </div>
          <button @click="showNewModal = true" class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5">+ 自定义</button>
        </div>

        <div class="flex flex-wrap gap-1.5 mb-2">
          <button
            v-for="cat in CATEGORY_OPTIONS"
            :key="cat.value || 'ALL'"
            @click="categoryFilter = cat.value"
            :title="cat.desc"
            class="pixel-badge cursor-pointer transition"
            :class="categoryFilter === cat.value ? 'bg-doraBlue text-white' : 'bg-white text-doraInk hover:bg-[#EAF6FF]'"
          >
            {{ cat.label }}
          </button>
        </div>

        <div class="mb-3 px-2.5 py-2 rounded border-2 border-doraInk/15 bg-[#F8FAFC] text-xs text-doraMuted leading-relaxed">
          💡 {{ activeCategoryDesc }}
        </div>

        <div class="space-y-2 max-h-[600px] overflow-auto pr-1">
          <div
            v-for="ev in filteredEvals"
            :key="ev.id"
            @click="selectEval(ev)"
            class="p-3 rounded border-2 cursor-pointer transition"
            :class="
              activeEval?.id === ev.id
                ? 'bg-[#E0F4FF] border-doraInk shadow-[3px_3px_0_#162447]'
                : 'bg-white border-doraInk/25 hover:border-doraInk'
            "
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm text-doraInk" :class="!ev.enabled ? 'line-through opacity-60' : ''">
                {{ ev.name }}
              </span>
              <span class="pixel-badge bg-[#EDE9FE] text-doraPurple shrink-0" :title="typeTip(ev.type)">
                {{ typeLabel(ev.type) }}
              </span>
            </div>
            <div class="flex items-center gap-2 mt-1 flex-wrap">
              <span class="pixel-badge bg-[#EAF6FF] text-doraBlue" :title="categoryTip(ev.category)">
                {{ categoryBadge(ev.category) }}
              </span>
              <span v-if="!ev.enabled" class="pixel-badge bg-gray-200 text-doraMuted">已停用</span>
              <span class="font-mono text-xs text-doraMuted">key: {{ ev.metric_key }} · 阈值 ≥ {{ ev.pass_threshold }}</span>
            </div>
            <p class="text-xs text-doraMuted mt-1.5">{{ ev.description }}</p>
          </div>
          <div v-if="!filteredEvals.length" class="p-6 text-center text-xs text-doraMuted border-2 border-dashed border-doraInk/20 rounded">
            当前层级暂无测评器，可点击右上角「+ 自定义」新增该层级指标。
          </div>
        </div>
      </div>
    </div>

    <!-- Right: Edit Config, Dry-Run & Human Calibration -->
    <div class="lg:col-span-7 space-y-4" v-if="activeEval">
      <div class="pixel-card p-5">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b-2 border-doraInk/15 pb-3 mb-4">
          <div>
            <h2 class="font-pixel text-base text-doraInk">{{ activeEval.name }}</h2>
            <p class="text-xs font-mono text-doraMuted mt-0.5">ID: {{ activeEval.id }} · metric_key: {{ activeEval.metric_key }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              @click="activeTab = 'edit'"
              class="pixel-btn text-xs"
              :class="activeTab === 'edit' ? 'pixel-btn-blue' : ''"
            >
              ✏️ 编辑配置
            </button>
            <button
              @click="activeTab = 'dryrun'"
              class="pixel-btn text-xs"
              :class="activeTab === 'dryrun' ? 'pixel-btn-blue' : ''"
            >
              ⚡ 实时 Dry-Run
            </button>
            <button
              @click="activeTab = 'calibration'"
              class="pixel-btn text-xs"
              :class="activeTab === 'calibration' ? 'pixel-btn-gold' : ''"
            >
              🎯 人机校准 (Kappa)
            </button>
          </div>
        </div>

        <div v-if="saveBanner" class="mb-3 p-2.5 bg-[#DCFCE7] border-2 border-doraGreen rounded text-xs font-bold text-doraGreen">
          ✓ {{ saveBanner }}
        </div>

        <!-- Tab 1: Edit Config (Rubric, Threshold, Mode, Enable/Disable) -->
        <div v-if="activeTab === 'edit'" class="space-y-4">
          <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-bold mb-1">测评器名称</label>
              <input v-model="editForm.name" class="pixel-input w-full" />
            </div>
            <div>
              <label class="block text-xs font-bold mb-1">所属层级</label>
              <select v-model="editForm.category" class="pixel-select w-full">
                <option value="L1_OUTCOME">L1_OUTCOME (结果层)</option>
                <option value="L2_TRAJECTORY">L2_TRAJECTORY (轨迹层)</option>
                <option value="L3_TOOL">L3_TOOL (工具层)</option>
                <option value="L4_RAG">L4_RAG (知识与真实性)</option>
                <option value="L5_SAFETY">L5_SAFETY (安全合规)</option>
                <option value="L6_OPS">L6_OPS (工程效率)</option>
              </select>
            </div>
          </div>

          <div>
            <label class="block text-xs font-bold mb-1">业务说明</label>
            <textarea v-model="editForm.description" rows="2" class="pixel-textarea w-full"></textarea>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4 items-center p-3 bg-[#F8FAFC] border-2 border-doraInk/20 rounded">
            <div>
              <div class="flex justify-between text-xs font-bold mb-1">
                <span>及格阈值 (pass_threshold)</span>
                <span class="font-mono text-doraBlue">≥ {{ (editForm.pass_threshold * 100).toFixed(0) }}% ({{ editForm.pass_threshold }})</span>
              </div>
              <input v-model.number="editForm.pass_threshold" type="range" min="0" max="1" step="0.05" class="w-full" />
            </div>
            <label class="flex items-center gap-2 text-sm font-bold cursor-pointer">
              <input type="checkbox" v-model="editForm.enabled" class="w-4 h-4 accent-[#009EE3]" />
              <span>启用该测评器（默认参与一键自动评测）</span>
            </label>
          </div>

          <!-- LLM_JUDGE Specific Editor -->
          <div v-if="editForm.type === 'LLM_JUDGE'" class="space-y-3 p-4 bg-[#FFFDF7] border-2 border-doraInk/30 rounded">
            <div class="flex items-center justify-between">
              <label class="font-bold text-sm text-doraInk">LLM-as-a-Judge 评分细则（Rubric Prompt）</label>
              <span class="pixel-badge bg-[#EDE9FE] text-doraPurple">直接决定裁判打分标准</span>
            </div>
            <p class="text-xs text-doraMuted">
              可将你的业务红线、可读性要求、扣分规则直接写在这里（例如：“若核心概念未解释清楚或不够通俗易懂，得分必须 ≤ 0.4 并判 FAIL”）。
            </p>
            <textarea
              v-model="editForm.rubric"
              rows="6"
              placeholder="输入具体的业务评分细则与扣分红线..."
              class="pixel-textarea w-full font-mono text-sm"
            ></textarea>
            <div class="flex flex-wrap gap-4 text-xs">
              <label class="flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" v-model="editForm.cot" class="accent-[#009EE3]" />
                <span>强制 CoT-Before-Score（先输出推理依据）</span>
              </label>
              <label class="flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" v-model="editForm.escape_hatch" class="accent-[#009EE3]" />
                <span>启用 Escape Hatch（信息不足返回 UNKNOWN）</span>
              </label>
            </div>
          </div>

          <!-- TRAJECTORY Specific Editor -->
          <div v-else-if="editForm.type === 'TRAJECTORY'" class="space-y-2 p-4 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <label class="block text-xs font-bold">轨迹匹配算法模式</label>
            <select v-model="editForm.mode" class="pixel-select w-full">
              <option value="in_order">in_order（关键工具按序出现，允许穿插辅助步骤）</option>
              <option value="strict">strict（工具序列与预期严格一致）</option>
              <option value="tool_assertions">工具参数、返回与轮次断言</option>
              <option value="subset">subset（包含全部必选工具，不限顺序）</option>
              <option value="tool_f1">tool_f1（工具选择查准/查全 F1）</option>
              <option value="step_efficiency">step_efficiency（步数效率 Optimal / Actual）</option>
              <option value="loop_detection">loop_detection（工具死循环/无效重试图环检测）</option>
            </select>
          </div>

          <!-- DETERMINISTIC Specific Editor -->
          <div v-else-if="editForm.type === 'DETERMINISTIC'" class="space-y-3 p-4 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div>
              <label class="block text-xs font-bold mb-1">确定性规则模式</label>
              <select v-model="editForm.mode" class="pixel-select w-full">
                <option value="pii_guard">pii_guard（手机号/身份证/银行卡 PII 隐私守卫）</option>
                <option value="keyword_overlap">keyword_overlap（中英文关键词语义重叠度）</option>
                <option value="exact_match">exact_match（精确字符串匹配）</option>
                <option value="regex">regex（自定义正则表达式校验）</option>
                <option value="token_budget">用例 Token 上限</option>
                <option value="duration_budget">用例耗时上限</option>
                <option value="supplement_changes">多主题补充位置与预览断言</option>
                <option value="json_valid">json_valid（合法 JSON 格式校验）</option>
              </select>
            </div>
            <div v-if="editForm.mode === 'regex'">
              <label class="block text-xs font-bold mb-1">正则表达式 (RE2 语法)</label>
              <input v-model="editForm.pattern" placeholder="例如: 订单号\s*ORD-\d+" class="pixel-input w-full font-mono text-xs" />
            </div>
          </div>

          <!-- WEBHOOK Specific Editor -->
          <div v-else-if="editForm.type === 'WEBHOOK'" class="space-y-2 p-4 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <label class="block text-xs font-bold">外部评测服务 Webhook URL</label>
            <input v-model="editForm.webhook_url" placeholder="https://eval.example.com/grade" class="pixel-input w-full font-mono text-xs" />
          </div>

          <div class="flex flex-wrap items-center justify-between gap-2 pt-2 border-t-2 border-doraInk/15">
            <button @click="deleteActiveEvaluator" class="pixel-btn pixel-btn-red text-xs">删除此测评器</button>
            <div class="flex gap-2">
              <button @click="saveEvaluator(false)" :disabled="saving" class="pixel-btn pixel-btn-blue">
                {{ saving ? '保存中...' : '保存配置' }}
              </button>
              <button @click="saveEvaluator(true)" :disabled="saving" class="pixel-btn pixel-btn-gold">
                保存并去 Dry-Run 试跑 →
              </button>
            </div>
          </div>
        </div>

        <!-- Tab 2: Dry-Run Sandbox -->
        <div v-else-if="activeTab === 'dryrun'" class="space-y-3">
          <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-bold mb-1">用户输入 (Input)</label>
              <textarea v-model="dryInput" rows="2" placeholder="粘贴真实用户提问..." class="pixel-textarea w-full text-xs"></textarea>
            </div>
            <div>
              <label class="block text-xs font-bold mb-1">预期输出 (Expected，可选)</label>
              <textarea v-model="dryExpected" rows="2" placeholder="理想标准答复（可选）..." class="pixel-textarea w-full text-xs"></textarea>
            </div>
          </div>

          <div>
            <label class="block text-xs font-bold mb-1">Agent 实际输出 (Actual Output — 粘贴 Bad Case 文本测试 Rubric 是否能准确判 FAIL)</label>
            <textarea v-model="dryActual" rows="3" placeholder="粘贴待测试的 Agent 回复..." class="pixel-textarea w-full text-xs"></textarea>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div>
              <label class="block text-xs font-bold mb-1">预期工具轨迹 (逗号分隔)</label>
              <input v-model="dryExpTools" placeholder="如 query_order, issue_refund" class="pixel-input w-full text-xs font-mono" />
            </div>
            <div>
              <label class="block text-xs font-bold mb-1">实际调用工具 (逗号分隔)</label>
              <input v-model="dryActTools" placeholder="如 query_order, query_order, query_order" class="pixel-input w-full text-xs font-mono" />
            </div>
          </div>

          <details class="text-xs">
            <summary class="cursor-pointer font-semibold">用例与实测证据（可选）</summary>
            <label class="block mt-2">JSON 证据<textarea v-model="evidenceJSON" rows="4" class="pixel-textarea w-full font-mono text-xs" placeholder='{"spec":{"budget":{"tokens":1000}},"total_tokens":960}'/></label>
            <p class="text-doraMuted">工具断言可传 observations 数组。预算通过 total_tokens、duration_ms 指定实际测量值，预览检查通过 preview_unchanged 指定。</p>
          </details>
          <p v-if="dryError" role="alert" class="text-xs text-doraRed">{{ dryError }}</p>
          <button @click="runDryTest" :disabled="dryLoading" class="pixel-btn pixel-btn-blue">
            <PixelGadgetIcon name="copter" :size="15" />
            {{ dryLoading ? '评测中...' : '运行 Dry-Run 调试' }}
          </button>

          <div v-if="dryResult" class="pixel-card-sm p-4 bg-[#FFFBEB] space-y-2">
            <div class="flex items-center justify-between">
              <span class="font-pixel text-xs">DRY-RUN RESULT · {{ dryResult.name }}</span>
              <span
                class="pixel-badge text-xs"
                :class="dryResult.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
              >
                SCORE: {{ (dryResult.value_numeric * 100).toFixed(1) }}% · {{ dryResult.passed ? 'PASS' : 'FAIL' }}
              </span>
            </div>
            <p class="text-xs text-doraInk leading-relaxed bg-white p-2.5 border-2 border-doraInk/25 rounded">
              {{ dryResult.reasoning }}
            </p>
          </div>
        </div>

        <!-- Tab 3: Calibration Panel -->
        <div v-else-if="calibration" class="space-y-4">
          <p v-if="calibration.positive_count != null" class="text-xs text-doraMuted">已配对人工正例 {{ calibration.positive_count }}，负例 {{ calibration.negative_count }}。每类至少 {{ calibration.minimum_per_class }} 条。<span v-if="calibration.evaluator_version">评分器版本 {{ calibration.evaluator_version.slice(0,12) }}</span></p>
          <div class="grid grid-cols-3 gap-3">
            <div class="pixel-card-sm p-3 text-center">
              <div class="font-pixel text-xs text-doraMuted">COHEN'S KAPPA</div>
              <div class="font-pixel text-2xl text-doraBlue mt-1">{{ calibration.sample_count ? calibration.cohens_kappa.toFixed(3) : '—' }}</div>
              <span
                class="pixel-badge mt-1"
                :class="calibration.status === 'CALIBRATED' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEF3C7] text-[#B45309]'"
              >
                {{ calibration.status }}
              </span>
            </div>
            <div class="pixel-card-sm p-3 text-center">
              <div class="font-pixel text-xs text-doraMuted">AGREEMENT RATE</div>
              <div class="font-pixel text-2xl text-doraGreen mt-1">{{ calibration.sample_count ? (calibration.agreement_rate * 100).toFixed(1) + '%' : '—' }}</div>
              <div class="text-xs text-doraMuted mt-1">业界校准目标 ≥ 85%</div>
            </div>
            <div class="pixel-card-sm p-3 text-center">
              <div class="font-pixel text-xs text-doraMuted">GOLD SAMPLES</div>
              <div class="font-pixel text-2xl text-doraInk mt-1">{{ calibration.sample_count }}</div>
              <div class="text-xs text-doraMuted mt-1">人工与裁判重叠样本</div>
            </div>
          </div>

          <!-- 2x2 Confusion Matrix -->
          <div>
            <div class="font-pixel text-xs mb-2">2×2 人机混淆矩阵 (Human vs LLM Judge)</div>
            <div class="grid grid-cols-2 gap-2 max-w-md text-center text-xs">
              <div class="p-3 bg-[#DCFCE7] border-2 border-doraInk rounded">
                <div class="font-bold">TP (人Pass / 机Pass)</div>
                <div class="font-pixel text-xl text-doraGreen">{{ calibration.matrix.true_positive }}</div>
              </div>
              <div class="p-3 bg-[#FEE2E2] border-2 border-doraInk rounded">
                <div class="font-bold">FN (人Pass / 机Fail)</div>
                <div class="font-pixel text-xl text-doraRed">{{ calibration.matrix.false_negative }}</div>
              </div>
              <div class="p-3 bg-[#FEF3C7] border-2 border-doraInk rounded">
                <div class="font-bold">FP (人Fail / 机Pass)</div>
                <div class="font-pixel text-xl text-[#B45309]">{{ calibration.matrix.false_positive }}</div>
              </div>
              <div class="p-3 bg-[#DCFCE7] border-2 border-doraInk rounded">
                <div class="font-bold">TN (人Fail / 机Fail)</div>
                <div class="font-pixel text-xl text-doraGreen">{{ calibration.matrix.true_negative }}</div>
              </div>
            </div>
          </div>

          <!-- Disagreement Cases -->
          <div>
            <div class="font-pixel text-xs mb-2">人机分歧诊断样本 ({{ calibration.disagreements?.length || 0 }})</div>
            <div v-if="calibration.disagreements?.length" class="space-y-2">
              <div
                v-for="d in calibration.disagreements"
                :key="d.trace_id"
                class="p-3 bg-white border-2 border-doraRed/60 rounded text-xs space-y-1"
              >
                <div class="flex items-center justify-between">
                  <button @click="router.push(`/traces/${d.trace_id}`)" class="font-bold text-doraBlue underline">
                    {{ d.trace_name }} ({{ d.trace_id }})
                  </button>
                  <div class="flex gap-1.5">
                    <span class="pixel-badge bg-[#E0F4FF]">Human: {{ d.human_passed ? 'PASS' : 'FAIL' }}</span>
                    <span class="pixel-badge bg-[#FEE2E2] text-doraRed">Judge: {{ d.judge_passed ? 'PASS' : 'FAIL' }}</span>
                  </div>
                </div>
                <div class="text-doraMuted"><b>人工批注:</b> {{ d.human_notes }}</div>
                <div class="text-doraMuted"><b>裁判依据:</b> {{ d.judge_reason }}</div>
              </div>
            </div>
            <p v-else class="text-xs text-doraMuted">当前人机完全一致或尚无足够人工金标样本（可前往「Trace 详情」或「人工标注台」补充标注）。</p>
          </div>
        </div>
      </div>
    </div>

    <!-- Create Custom Evaluator Modal -->
    <div v-if="showNewModal" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNewModal = false">
      <div class="pixel-card max-w-lg w-full p-5 space-y-3">
        <h3 class="font-pixel text-base">新建自定义测评器</h3>
        <input v-model="newForm.name" placeholder="测评器名称（如 概念清晰度与可读性）" class="pixel-input w-full" />
        <div class="grid grid-cols-2 gap-2">
          <input v-model="newForm.metric_key" placeholder="metric_key (如 readability)" class="pixel-input font-mono" />
          <input v-model.number="newForm.pass_threshold" type="number" step="0.05" min="0" max="1" class="pixel-input" />
        </div>
        <div class="grid grid-cols-2 gap-2">
          <select v-model="newForm.category" class="pixel-select">
            <option value="L1_OUTCOME">L1_OUTCOME (结果层)</option>
            <option value="L2_TRAJECTORY">L2_TRAJECTORY (轨迹层)</option>
            <option value="L3_TOOL">L3_TOOL (工具层)</option>
            <option value="L4_RAG">L4_RAG (知识与防幻觉)</option>
            <option value="L5_SAFETY">L5_SAFETY (安全合规)</option>
            <option value="L6_OPS">L6_OPS (工程效率)</option>
          </select>
          <select v-model="newForm.type" class="pixel-select">
            <option value="LLM_JUDGE">LLM_JUDGE (模型裁判)</option>
            <option value="TRAJECTORY">TRAJECTORY (轨迹匹配)</option>
            <option value="DETERMINISTIC">DETERMINISTIC (确定性代码)</option>
            <option value="WEBHOOK">WEBHOOK (外部自定义测评服务)</option>
          </select>
        </div>
        <textarea v-model="newForm.description" rows="2" placeholder="测评说明" class="pixel-textarea w-full"></textarea>
        <textarea v-if="newForm.type === 'LLM_JUDGE'" v-model="newForm.rubric" rows="4" placeholder="Judge Rubric Prompt" class="pixel-textarea w-full font-mono text-xs"></textarea>
        <input v-if="newForm.type === 'WEBHOOK'" v-model="newForm.webhook_url" placeholder="Webhook Endpoint URL (如 https://eval.example.com/grade)" class="pixel-input w-full font-mono text-xs" />
        <div class="flex justify-end gap-2">
          <button @click="showNewModal = false" class="pixel-btn text-xs">取消</button>
          <button @click="createEvaluator" class="pixel-btn pixel-btn-blue text-xs">创建测评器</button>
        </div>
      </div>
    </div>
  </div>
</template>
