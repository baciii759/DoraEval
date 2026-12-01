import { defineStore } from 'pinia'
import { ref } from 'vue'

export const useMessage = defineStore('message', () => {
  const current = ref<{ text: string; tone: 'success' | 'error' } | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  function show(text: string, tone: 'success' | 'error' = 'success') {
    clearTimeout(timer)
    current.value = { text, tone }
    timer = setTimeout(() => { current.value = null }, tone === 'error' ? 5000 : 3200)
  }

  return { current, show }
})
