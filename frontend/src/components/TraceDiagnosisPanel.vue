<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { TraceDiagnosis } from '../api/types'
import PixelGadgetIcon from './PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const props = defineProps<{
  traceId: string
  traceStatus: string
  errorSpanCount: number
  hasLoop?: boolean
}>()

const emit = defineEmits<{ select: [spanId: string] }>()
const router = useRouter()
const mascot = useMascotStore()

const records = ref<TraceDiagnosis[]>([])
const activeId = ref('')
const loadingList = ref(false)
const diagnosing = ref(false)
const savingNote = ref(false)
const extraContext = ref('')
const showContextInput = ref(false)
const noteDraft = ref('')
const statusMsg = ref('')
const errorMsg = ref('')
const expanded = ref(true)

const isAbnormal = computed(() => props.traceStatus === 'ERROR' || props.errorSpanCount > 0 || !!props.hasLoop)
const activeRecord = computed(() => records.value.find((r) => r.id === activeId.value) || records.value[0] || null)

watch(
  activeRecord,
  (rec) => {
    noteDraft.value = rec?.note || ''
  },
  { immediate: true },
)

async function loadDiagnoses() {
  loadingList.value = true
  errorMsg.value = ''
  try {
    const res = await api.listTraceDiagnoses(props.traceId)
    records.value = res.items || []
    if (records.value.length && (!activeId.value || !records.value.some((r) => r.id === activeId.value))) {
      activeId.value = records.value[0].id
    }
    expanded.value = isAbnormal.value || records.value.length > 0
  } catch {
    errorMsg.value = '加载历史诊断记录失败，请重试。'
  } finally {
    loadingList.value = false
  }
}

watch(
  () => props.traceId,
  () => {
    activeId.value = ''
    statusMsg.value = ''
    void loadDiagnoses()
  },
  { immediate: true },
)

async function runDiagnosis(mode: 'auto' | 'rule_only' = 'auto') {
  if (diagnosing.value) return
  diagnosing.value = true
  expanded.value = true
  errorMsg.value = ''
  statusMsg.value = ''
  mascot.playClick()
  mascot.setState(
    'JUDGING',
    mode === 'auto'
      ? '正在读取全链路脱敏调用日志，执行 AI 根因诊断分析...'
      : '正在使用确定性规则引擎快速诊断异常日志...',
  )
  try {
    const created = await api.diagnoseTrace(props.traceId, {
      mode,
      extra_context: extraContext.value.trim() || undefined,
    })
    records.value = [created, ...records.value.filter((r) => r.id !== created.id)]
    activeId.value = created.id
    extraContext.value = ''
    showContextInput.value = false
    statusMsg.value =
      created.analysis_source === 'LLM_ASSISTED'
        ? `已完成 AI 深度诊断（${created.model || 'LLM'}）并自动保存记录 ${created.id}。`
        : `已完成规则引擎诊断并保存记录 ${created.id}。`
    mascot.setState(
      created.severity === 'CRITICAL' ? 'ALERT' : 'SUCCESS',
      `诊断完成：${created.category_label}（已保存至诊断记录库）！`,
      4000,
    )
    setTimeout(() => (statusMsg.value = ''), 5000)
  } catch (err: any) {
    errorMsg.value = '诊断分析失败：' + (err?.response?.data?.error || err?.message || '请稍后重试')
    mascot.setState('ALERT', '诊断分析遇到错误，请检查网络或裁判模型配置。', 3500)
  } finally {
    diagnosing.value = false
  }
}

async function updateStatus(status: 'OPEN' | 'RESOLVED' | 'IGNORED') {
  if (!activeRecord.value) return
  savingNote.value = true
  try {
    const updated = await api.updateDiagnosis(activeRecord.value.id, {
      status,
      note: noteDraft.value,
    })
    records.value = records.value.map((r) => (r.id === updated.id ? updated : r))
    statusMsg.value = `已更新诊断状态为「${statusLabel(updated.status)}」并保存备注。`
    setTimeout(() => (statusMsg.value = ''), 3500)
  } finally {
    savingNote.value = false
  }
}

async function saveNoteOnly() {
  if (!activeRecord.value) return
  savingNote.value = true
  try {
    const updated = await api.updateDiagnosis(activeRecord.value.id, { note: noteDraft.value })
    records.value = records.value.map((r) => (r.id === updated.id ? updated : r))
    statusMsg.value = '复盘备注已保存！'
    setTimeout(() => (statusMsg.value = ''), 3000)
  } finally {
    savingNote.value = false
  }
}

async function removeRecord(id: string) {
  await api.deleteDiagnosis(id)
  records.value = records.value.filter((r) => r.id !== id)
  activeId.value = records.value[0]?.id || ''
  statusMsg.value = '已删除该条诊断记录。'
  setTimeout(() => (statusMsg.value = ''), 3000)
}

function severityClass(sev: string) {
  switch (sev) {
    case 'CRITICAL':
      return 'bg-doraRed text-white'
    case 'HIGH':
      return 'bg-[#FEE2E2] text-doraRed'
    case 'MEDIUM':
      return 'bg-[#FEF3C7] text-[#B45309]'
    default:
      return 'bg-[#EAF6FF] text-doraBlue'
  }
}

function statusClass(st: string) {
  switch (st) {
    case 'RESOLVED':
      return 'bg-[#DCFCE7] text-doraGreen'
    case 'IGNORED':
      return 'bg-gray-200 text-doraMuted'
    default:
      return 'bg-[#FEE2E2] text-doraRed'
  }
}

function statusLabel(st: string) {
  switch (st) {
    case 'RESOLVED':
      return '已解决'
    case 'IGNORED':
      return '已忽略'
    default:
      return '待处理'
  }
}

function priorityClass(p: string) {
  if (p === 'P0') return 'bg-doraRed text-white'
  if (p === 'P1') return 'bg-[#FEF3C7] text-[#B45309]'
  return 'bg-[#EAF6FF] text-doraBlue'
}

function fmtTime(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

defineExpose({ runDiagnosis, openPanel: () => (expanded.value = true) })
</script>

<template>
  <section
    id="trace-diagnosis-panel"
    class="pixel-card p-4"
    :class="isAbnormal ? 'border-doraRed bg-[#FFFDFB]' : ''"
  >
    <!-- Header Bar -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <button
        class="flex items-center gap-2 text-left min-w-0"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        <span class="font-bold text-sm text-doraInk">{{ expanded ? '▾' : '▸' }}</span>
        <PixelGadgetIcon :name="isAbnormal ? 'alert' : 'magnifier'" :size="18" />
        <span class="font-pixel text-sm text-doraInk">异常日志诊断分析</span>
        <span
          v-if="isAbnormal"
          class="pixel-badge bg-[#FEE2E2] text-doraRed"
        >
          {{ errorSpanCount }} 个异常步骤
        </span>
        <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">
          已保存 {{ records.length }} 条记录
        </span>
      </button>

      <div class="flex items-center gap-2 flex-wrap">
        <button
          @click="showContextInput = !showContextInput"
          class="pixel-btn text-xs py-1 px-2.5"
          title="在诊断前附加人工排查背景（如刚发布的变更）"
        >
          {{ showContextInput ? '收起补充背景' : '+ 补充背景' }}
        </button>
        <button
          @click="runDiagnosis('rule_only')"
          :disabled="diagnosing"
          class="pixel-btn text-xs py-1 px-2.5"
          title="仅使用确定性规则引擎分析调用日志（0 Token、毫秒级）"
        >
          ⚙ 规则速诊
        </button>
        <button
          @click="runDiagnosis('auto')"
          :disabled="diagnosing"
          class="pixel-btn text-xs py-1 px-3"
          :class="isAbnormal ? 'pixel-btn-red' : 'pixel-btn-blue'"
        >
          <span v-if="diagnosing" class="pixel-spinner" aria-hidden="true"></span>
          <span>{{ diagnosing ? '正在结合日志诊断...' : '🩺 结合日志诊断并保存' }}</span>
        </button>
        <button
          v-if="records.length"
          @click="router.push('/diagnoses')"
          class="text-xs font-bold text-doraBlue hover:underline ml-1"
        >
          全部诊断记录 →
        </button>
      </div>
    </div>

    <!-- Optional Engineer Background Hint -->
    <div v-if="showContextInput" class="mt-3 flex flex-wrap gap-2 items-center bg-[#F8FAFC] p-2.5 rounded border-2 border-doraInk/20">
      <input
        v-model="extraContext"
        placeholder="可选：补充本次异常的上下文背景（如“刚切换上游网关 / 刚修改 System Prompt”）..."
        class="pixel-input flex-1 text-xs min-w-[240px]"
        @keyup.enter="runDiagnosis('auto')"
      />
      <button @click="runDiagnosis('auto')" :disabled="diagnosing" class="pixel-btn pixel-btn-gold text-xs py-1">
        带背景立即诊断
      </button>
    </div>

    <!-- Loading Progress Bar -->
    <div v-if="diagnosing" class="pixel-loading-bar mt-3" role="progressbar" aria-label="正在结合调用日志执行根因诊断"></div>

    <div v-if="statusMsg" class="mt-3 p-2.5 bg-[#DCFCE7] border-2 border-doraGreen rounded text-xs font-bold text-doraGreen">
      ✓ {{ statusMsg }}
    </div>
    <div v-if="errorMsg" class="mt-3 p-2.5 bg-[#FEE2E2] border-2 border-doraRed rounded text-xs font-bold text-doraRed">
      ⚠ {{ errorMsg }}
    </div>

    <!-- Body -->
    <div v-if="expanded" class="mt-4 space-y-4">
      <div
        v-if="!records.length && !diagnosing && !loadingList"
        class="p-4 rounded border-2 border-dashed border-doraInk/25 bg-[#F8FAFC] flex flex-wrap items-center justify-between gap-3 text-xs text-doraMuted"
      >
        <div>
          <span class="font-bold text-doraInk">尚无诊断记录。</span>
          点击右上角「🩺 结合日志诊断并保存」，系统会自动提取本条 Trace 的全链路脱敏调用日志（含
          <code class="font-mono">doraeval.error</code>、HTTP 状态码、请求/响应上下文与异常传播链），生成根因分析与修复建议并永久保存。
        </div>
      </div>

      <template v-else-if="activeRecord">
        <!-- History Switcher (if multiple saved diagnoses exist) -->
        <div v-if="records.length > 1" class="flex items-center gap-1.5 flex-wrap text-xs">
          <span class="font-bold text-doraMuted mr-1">历史记录：</span>
          <button
            v-for="(rec, idx) in records"
            :key="rec.id"
            @click="activeId = rec.id"
            class="pixel-badge cursor-pointer transition"
            :class="rec.id === activeRecord.id ? 'bg-doraBlue text-white' : 'bg-white text-doraInk hover:bg-[#EAF6FF]'"
          >
            #{{ records.length - idx }} · {{ rec.category_label }} · {{ fmtTime(rec.created_at).slice(5, 16) }}
          </button>
        </div>

        <!-- Active Diagnosis Card -->
        <div class="p-4 rounded border-2 border-doraInk bg-white space-y-4">
          <!-- Meta & Status Header -->
          <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-doraInk/15 pb-3">
            <div class="flex items-center gap-1.5 flex-wrap">
              <span class="pixel-badge" :class="severityClass(activeRecord.severity)">
                {{ activeRecord.severity }}
              </span>
              <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">
                {{ activeRecord.category_label }} ({{ activeRecord.category }})
              </span>
              <span class="pixel-badge bg-[#EDE9FE] text-doraPurple">
                {{
                  activeRecord.analysis_source === 'LLM_ASSISTED'
                    ? `🤖 AI 诊断 (${activeRecord.model || 'LLM'})`
                    : '⚙ 规则引擎诊断'
                }}
              </span>
              <span class="pixel-badge" :class="statusClass(activeRecord.status)">
                {{ statusLabel(activeRecord.status) }}
              </span>
              <span class="text-[11px] font-mono text-doraMuted">
                {{ activeRecord.id }} · {{ fmtTime(activeRecord.created_at) }}
              </span>
            </div>

            <div class="flex items-center gap-1.5">
              <button
                @click="updateStatus('OPEN')"
                :disabled="savingNote || activeRecord.status === 'OPEN'"
                class="pixel-btn text-[11px] py-0.5 px-2"
                :class="activeRecord.status === 'OPEN' ? 'opacity-50' : ''"
              >
                待处理
              </button>
              <button
                @click="updateStatus('RESOLVED')"
                :disabled="savingNote || activeRecord.status === 'RESOLVED'"
                class="pixel-btn pixel-btn-green text-[11px] py-0.5 px-2"
                :class="activeRecord.status === 'RESOLVED' ? 'opacity-50' : ''"
              >
                ✓ 标记已解决
              </button>
              <button
                @click="updateStatus('IGNORED')"
                :disabled="savingNote || activeRecord.status === 'IGNORED'"
                class="pixel-btn text-[11px] py-0.5 px-2"
                :class="activeRecord.status === 'IGNORED' ? 'opacity-50' : ''"
              >
                忽略
              </button>
              <button
                @click="removeRecord(activeRecord.id)"
                class="text-xs font-bold text-doraRed hover:underline ml-1"
                title="删除此诊断记录"
              >
                删除
              </button>
            </div>
          </div>

          <!-- Executive Summary -->
          <div class="p-3 rounded bg-[#FFFBEB] border-2 border-[#F59E0B]/60">
            <div class="text-[11px] font-bold text-[#B45309] mb-1">📌 诊断结论</div>
            <p class="text-sm font-bold text-doraInk leading-relaxed">{{ activeRecord.summary }}</p>
          </div>

          <!-- Error Propagation Chain -->
          <div v-if="activeRecord.error_chain?.length">
            <div class="text-xs font-bold text-doraInk mb-1.5">🔗 异常传播链路（根因起点 → 顶层 Agent）</div>
            <div class="flex items-center gap-1.5 flex-wrap">
              <template v-for="(hop, idx) in activeRecord.error_chain" :key="idx">
                <span class="px-2 py-1 rounded border border-doraRed/50 bg-[#FEF2F2] text-[11px] font-mono text-doraInk">
                  {{ hop }}
                </span>
                <span v-if="idx < activeRecord.error_chain.length - 1" class="font-bold text-doraRed text-xs">→</span>
              </template>
            </div>
          </div>

          <!-- Root Cause & Suggestions 2-col layout -->
          <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
            <div class="lg:col-span-6 space-y-3">
              <div>
                <div class="text-xs font-bold text-doraInk mb-1">🔍 根因深度分析</div>
                <div class="p-3 rounded bg-[#F8FAFC] border border-doraInk/20 text-xs text-doraInk leading-relaxed whitespace-pre-wrap">
                  {{ activeRecord.root_cause }}
                </div>
              </div>

              <!-- Clickable Span Evidence -->
              <div v-if="activeRecord.evidence?.length">
                <div class="text-xs font-bold text-doraInk mb-1">🧾 关键日志证据（点击可定位对应 Span）</div>
                <div class="space-y-1.5 max-h-56 overflow-auto pr-1">
                  <button
                    v-for="(ev, idx) in activeRecord.evidence"
                    :key="idx"
                    @click="ev.span_id && emit('select', ev.span_id)"
                    class="w-full text-left p-2.5 rounded border border-doraInk/25 bg-white hover:bg-[#EAF6FF] hover:border-doraBlue transition"
                  >
                    <div class="flex items-center justify-between gap-2">
                      <span class="font-bold text-xs text-doraInk">
                        <span class="pixel-badge bg-[#FEE2E2] text-doraRed mr-1">{{ ev.span_type || 'SPAN' }}</span>
                        {{ ev.span_name }}
                      </span>
                      <span class="font-mono text-[10px] text-doraBlue">{{ ev.span_id }}</span>
                    </div>
                    <p class="text-[11px] text-doraMuted mt-1 break-all leading-relaxed">{{ ev.finding }}</p>
                  </button>
                </div>
              </div>
            </div>

            <div class="lg:col-span-6 space-y-3">
              <!-- Actionable Suggestions -->
              <div v-if="activeRecord.suggestions?.length">
                <div class="text-xs font-bold text-doraInk mb-1">🛠️ 建议修复措施</div>
                <div class="space-y-2">
                  <div
                    v-for="(sug, idx) in activeRecord.suggestions"
                    :key="idx"
                    class="p-2.5 rounded border border-doraInk/25 bg-[#F8FAFC] flex items-start gap-2"
                  >
                    <span class="pixel-badge shrink-0 mt-0.5" :class="priorityClass(sug.priority)">
                      {{ sug.priority }}
                    </span>
                    <div class="min-w-0 flex-1 text-xs">
                      <span v-if="sug.owner" class="font-bold text-doraBlue mr-1">[{{ sug.owner }}]</span>
                      <span class="text-doraInk leading-relaxed">{{ sug.action }}</span>
                    </div>
                  </div>
                </div>
              </div>

              <!-- Engineer Resolution Note -->
              <div class="p-3 rounded bg-[#F8FAFC] border border-doraInk/20 space-y-2">
                <div class="text-xs font-bold text-doraInk">📝 工程师复盘 / 处理备注</div>
                <textarea
                  v-model="noteDraft"
                  rows="2"
                  placeholder="记录实际根因确认、已提交的修复 PR 或临时规避方案..."
                  class="pixel-textarea w-full text-xs"
                ></textarea>
                <div class="flex justify-end">
                  <button @click="saveNoteOnly" :disabled="savingNote" class="pixel-btn pixel-btn-blue text-xs py-1">
                    {{ savingNote ? '保存中...' : '保存备注' }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <!-- Redacted Log Digest -->
          <details class="border border-doraInk/20 rounded p-2.5 bg-[#F8FAFC]">
            <summary class="text-xs font-bold text-doraMuted cursor-pointer">
              查看本次诊断使用的脱敏调用日志摘要（自动脱敏密钥）
            </summary>
            <pre class="mt-2 p-2.5 bg-white border border-doraInk/15 rounded font-mono text-[11px] whitespace-pre-wrap break-all max-h-64 overflow-auto">{{ activeRecord.log_digest }}</pre>
          </details>
        </div>
      </template>
    </div>
  </section>
</template>
