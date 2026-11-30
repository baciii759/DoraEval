<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from '../api/client'
import type { Observation, Trace } from '../api/types'

const props = defineProps<{ traceId: string; selectedId?: string }>()
const emit = defineEmits<{ select: [id: string] }>()
const entries = ref<Observation[]>([])
const trace = ref<Trace | null>(null)
const loading = ref(false), error = ref(''), opened = ref(false)
const selected = computed(() => entries.value.find(item => item.id === props.selectedId) || entries.value.find(item => item.status === 'ERROR') || entries.value[0])
const failures = computed(() => entries.value.filter(item => item.status === 'ERROR').length)
const pretty = (value: unknown) => typeof value === 'string' ? value : JSON.stringify(value, null, 2)
function attr(key: string) {
  const value = selected.value?.attributes?.[key]
  if (typeof value === 'string') { try { return JSON.parse(value) } catch { return value } }
  return value
}
async function load() {
  loading.value = true; error.value = ''
  try { const value = await api.getTraceLogs(props.traceId); trace.value = value.trace; entries.value = value.entries || [] }
  catch { error.value = '调用日志暂时无法读取，请重试。' }
  finally { loading.value = false }
}
watch(() => props.traceId, () => { opened.value = false; void load() }, { immediate: true })
function download() {
  const url = URL.createObjectURL(new Blob([JSON.stringify({ trace: trace.value, entries: entries.value }, null, 2)], { type: 'application/json' }))
  const anchor = document.createElement('a'); anchor.href = url; anchor.download = `${props.traceId}-calls.json`; anchor.click(); URL.revokeObjectURL(url)
}
</script>

<template>
  <section class="pixel-card p-4 trace-call-logs">
    <div class="flex items-center justify-between gap-3 flex-wrap">
      <button class="font-bold text-sm text-left" :aria-expanded="opened" @click="opened = !opened">{{ opened ? '▾' : '▸' }} 调用日志 <span class="text-doraMuted text-xs">{{ entries.length }} 个步骤 · {{ failures }} 个异常</span></button>
      <div class="flex gap-2"><button class="pixel-btn text-xs" :disabled="loading" @click="load">刷新</button><button class="pixel-btn text-xs" :disabled="!entries.length" @click="download">导出完整日志</button></div>
    </div>
    <p v-if="error" class="text-doraRed text-xs mt-3" role="alert">{{ error }}</p>
    <p v-else-if="loading && !entries.length" class="text-doraMuted text-xs mt-3">正在读取调用链…</p>
    <div v-if="opened && entries.length" class="call-log-layout mt-4">
      <nav class="call-log-steps" aria-label="调用步骤">
        <button v-for="(item, index) in entries" :key="item.id" :class="{ chosen: selected?.id === item.id, failed: item.status === 'ERROR' }" @click="emit('select', item.id)">
          <span>{{ index + 1 }}. {{ item.name }}</span><small>{{ item.type }} · {{ item.status }} · {{ item.latency_ms }} ms</small><small v-if="item.parent_observation_id">父步骤 {{ item.parent_observation_id }}</small>
        </button>
      </nav>
      <div v-if="selected" class="call-log-detail">
        <p class="font-bold text-sm">{{ selected.name }} <span class="text-doraMuted text-xs">{{ selected.id }}</span></p>
        <p v-if="selected.status_message" class="text-doraRed text-xs">{{ selected.status_message }}</p>
        <details v-if="attr('doraeval.error')" open><summary>异常详情与调用栈</summary><pre>{{ pretty(attr('doraeval.error')) }}</pre></details>
        <details v-if="attr('doraeval.call.request')" open><summary>完整调用参数 / LLM Context</summary><pre>{{ pretty(attr('doraeval.call.request')) }}</pre></details>
        <details v-if="attr('doraeval.call.response')"><summary>响应与上游错误</summary><pre>{{ pretty(attr('doraeval.call.response')) }}</pre></details>
        <details v-if="attr('doraeval.events')"><summary>事件、重试与进度</summary><pre>{{ pretty(attr('doraeval.events')) }}</pre></details>
        <details v-if="attr('otel.events')"><summary>OpenTelemetry 事件</summary><pre>{{ pretty(attr('otel.events')) }}</pre></details>
        <details><summary>输入原文</summary><pre>{{ selected.input || '(empty)' }}</pre></details>
        <details><summary>输出原文</summary><pre>{{ selected.output || '(empty)' }}</pre></details>
        <p v-if="!attr('doraeval.call.request') && !attr('doraeval.error')" class="text-doraMuted text-xs">此步骤未上报结构化调用详情。旧记录无法还原未采集的字段。</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.call-log-layout{display:grid;grid-template-columns:minmax(180px,1fr) minmax(0,3fr);gap:16px}.call-log-steps{display:flex;flex-direction:column;gap:6px;max-height:600px;overflow:auto}.call-log-steps button{padding:9px;border:1px solid #20304830;border-radius:5px;text-align:left;font-size:12px;overflow-wrap:anywhere}.call-log-steps button.chosen{background:#eaf6ff;border-color:#3889c5}.call-log-steps button.failed{border-left:3px solid #d64c4c}.call-log-steps small{display:block;color:#6c7683;font-size:10px;margin-top:4px}.call-log-detail{min-width:0;display:flex;flex-direction:column;gap:10px}.call-log-detail details{border:1px solid #20304830;border-radius:5px;padding:9px}.call-log-detail summary{font-size:12px;font-weight:600;cursor:pointer}.call-log-detail pre{margin-top:10px;max-height:420px;overflow:auto;white-space:pre-wrap;overflow-wrap:anywhere;background:#f8fafc;padding:10px;border-radius:4px;font-size:11px;line-height:1.6}@media(max-width:700px){.call-log-layout{grid-template-columns:1fr}.call-log-steps{max-height:180px}}
</style>
