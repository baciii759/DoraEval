<script setup lang="ts">
import { ref } from 'vue'
import type { CaseSpec, DatasetItem } from '../api/types'
import { api } from '../api/client'
import { useMessage } from '../stores/message'

const props = defineProps<{ datasetId: string; item: DatasetItem | null }>()
const emit = defineEmits<{close: []; saved: []}>()
const message = useMessage()
const spec = props.item?.spec
const input = ref(props.item?.input ?? '')
const expected = ref(props.item?.expected_output ?? '')
const names = ref(props.item?.expected_trajectory?.join(', ') || '')
const turns = ref([...(spec?.turns ?? [])])
const calls = ref(spec?.calls?.length ? JSON.stringify(spec.calls, null, 2) : '')
const changes = ref<NonNullable<CaseSpec['expected_changes']>>((spec?.expected_changes || []).map(it => ({...it})))
const ordered = ref(spec?.ordered ?? true)
const trigger = ref(spec?.should_trigger === undefined ? '' : String(spec.should_trigger))
const tokens = ref<number | ''>(spec?.budget?.tokens ?? '')
const latency = ref<number | ''>(spec?.budget?.duration_ms ?? '')
const review = ref(spec?.review || 'approved')
const busy = ref(false)
const error = ref('')
const callExample = '[{"name":"lookup","turn":2,"arguments":{"document":"B"},"result":{"found":true},"status":"OK"}]'

async function save() {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try {
    let assertions: CaseSpec['calls'] = []
    if (calls.value.trim()) {
      try { assertions = JSON.parse(calls.value) }
      catch { throw new Error('工具断言需要填写合法的 JSON 数组。') }
      if (!Array.isArray(assertions) || assertions.some(a => !a || typeof a.name !== 'string' || !a.name.trim())) {
        throw new Error('每条工具断言都需要填写工具名称 name。')
      }
    }
    const payload = {
      input: input.value, expected_output: expected.value, expected_trajectory: names.value.split(/[,，]/).map(v=>v.trim()).filter(Boolean),
      spec: { turns: turns.value, calls: assertions, ordered: ordered.value, review: review.value,
        should_trigger: trigger.value === '' ? undefined : trigger.value === 'true',
        budget: {tokens: tokens.value === '' ? undefined : tokens.value, duration_ms: latency.value === '' ? undefined : latency.value},
        expected_changes: changes.value },
    }
    if (props.item) await api.updateDatasetItem(props.datasetId, props.item.id, payload)
    else await api.createDatasetItem(props.datasetId, payload)
    message.show('样本已保存')
    emit('saved')
  } catch (ex: any) { error.value = ex.response?.data?.error || ex.message || '无法保存样本' }
  finally { busy.value = false }
}
</script>

<template>
  <div class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="!busy && emit('close')">
    <form class="pixel-card max-w-2xl w-full p-5 space-y-4 max-h-[90vh] overflow-auto" role="dialog" aria-labelledby="case-editor-title" @submit.prevent="save">
      <h3 id="case-editor-title" class="font-pixel text-sm">{{ item ? '复核与编辑样本' : '添加评测样本' }}</h3>
      <label class="block text-sm">首轮用户输入<textarea v-model="input" required rows="2" class="pixel-textarea w-full mt-1" /></label>
      <div v-for="(_,index) in turns" :key="index" class="flex items-center gap-2">
        <label class="flex-1 text-sm">第 {{ index+2 }} 轮用户输入<textarea v-model="turns[index]" required rows="2" class="pixel-textarea w-full mt-1" /></label>
        <button type="button" class="text-xs underline" @click="turns.splice(index,1)">移除该轮</button>
      </div>
      <button type="button" class="pixel-btn text-xs" @click="turns.push('')">添加后续轮次</button>
      <label class="block text-sm">期望输出<textarea v-model="expected" rows="2" class="pixel-textarea w-full mt-1" /></label>
      <div class="grid sm:grid-cols-2 gap-3">
        <label class="text-sm">期望 Skill 触发<select v-model="trigger" class="pixel-select w-full mt-1"><option value="">未标注</option><option value="true">应触发</option><option value="false">不应触发</option></select></label>
        <label class="text-sm">复核状态<select v-model="review" class="pixel-select w-full mt-1"><option value="pending">待复核</option><option value="approved">已确认金标</option></select></label>
      </div>
      <details :open="Boolean(spec?.calls?.length || names || spec?.budget?.tokens != null || spec?.budget?.duration_ms != null || changes.length)" class="border-y border-doraInk/20 py-3">
        <summary class="cursor-pointer font-semibold text-sm">工具、主题归类和预算断言</summary>
        <div class="space-y-3 mt-3 text-sm">
          <label class="block">预期工具名称<input v-model="names" placeholder="lookup, query" class="pixel-input w-full mt-1" /></label>
          <label class="block">工具参数与结果断言（JSON 数组）<textarea v-model="calls" :placeholder="callExample" rows="3" class="pixel-textarea font-mono text-xs w-full mt-1" /></label>
          <label class="flex items-center gap-2"><input type="checkbox" v-model="ordered" />校验调用顺序</label>
          <div v-for="(change,index) in changes" :key="index" class="flex flex-wrap gap-2">
            <select aria-label="期望整理动作" v-model="change.action" class="pixel-select"><option value="existing">补充已有问题</option><option value="new">新增问题</option></select>
            <input aria-label="目标章节 ID" v-model="change.target_id" required placeholder="目标章节 ID" class="pixel-input w-32" />
            <input aria-label="主题关键词" v-model="change.topic" required placeholder="主题关键词" class="pixel-input flex-1 min-w-28" />
            <button type="button" class="underline text-xs" @click="changes.splice(index,1)">移除断言</button>
          </div>
          <button type="button" class="pixel-btn text-xs" @click="changes.push({action:'existing',target_id:'',topic:''})">添加主题归类断言</button>
          <div class="grid sm:grid-cols-2 gap-3">
            <label>Token 上限<input v-model.number="tokens" type="number" min="0" step="1" placeholder="不限" class="pixel-input w-full" /></label>
            <label>耗时上限（毫秒）<input v-model.number="latency" type="number" min="0" step="1" placeholder="不限" class="pixel-input w-full" /></label>
          </div>
        </div>
      </details>
      <p v-if="error" role="alert" class="text-sm text-doraRed">{{ error }}</p>
      <div class="flex justify-end gap-2"><button type="button" :disabled="busy" class="pixel-btn text-xs" @click="emit('close')">取消</button><button :disabled="busy" class="pixel-btn pixel-btn-blue text-xs">{{ busy ? '保存中…' : '保存样本' }}</button></div>
    </form>
  </div>
</template>
