import { defineStore } from 'pinia'
import { ref } from 'vue'

export type MascotState = 'IDLE' | 'FLYING' | 'INSPECTING' | 'SUCCESS' | 'ALERT' | 'JUDGING'

const DEFAULT_MESSAGES: Record<MascotState, string> = {
  IDLE: '评评猫待命中！今天要评测哪个 Agent 呢？',
  FLYING: '竹蜻蜓全速运转！正在并发执行多 Trial 实验...',
  INSPECTING: '掏出透视放大镜！正在扫描 Trace 与工具轨迹！',
  SUCCESS: '太棒了！指标达标，奖励一个黄金铜锣烧！',
  ALERT: '哔哔！检测到死循环或退化警报，快排查！',
  JUDGING: '戴上裁判眼镜！按 Rubric 维度校准打分中...',
}

let audioCtx: AudioContext | null = null

function playChiptune(kind: 'click' | 'success' | 'alert' | 'bell') {
  try {
    const AudioCtor = window.AudioContext || (window as any).webkitAudioContext
    if (!AudioCtor) return
    if (!audioCtx) audioCtx = new AudioCtor()
    const now = audioCtx.currentTime
    const playTone = (freq: number, startOffset: number, dur: number, type: OscillatorType = 'square', gainVal = 0.04) => {
      if (!audioCtx) return
      const osc = audioCtx.createOscillator()
      const gain = audioCtx.createGain()
      osc.type = type
      osc.frequency.setValueAtTime(freq, now + startOffset)
      gain.gain.setValueAtTime(gainVal, now + startOffset)
      gain.gain.exponentialRampToValueAtTime(0.001, now + startOffset + dur)
      osc.connect(gain)
      gain.connect(audioCtx.destination)
      osc.start(now + startOffset)
      osc.stop(now + startOffset + dur)
    }
    if (kind === 'click') {
      playTone(660, 0, 0.04, 'square', 0.03)
    } else if (kind === 'bell') {
      playTone(1046.5, 0, 0.08, 'triangle', 0.05)
      playTone(1318.5, 0.07, 0.14, 'triangle', 0.05)
    } else if (kind === 'success') {
      playTone(523.25, 0, 0.08, 'square', 0.04)
      playTone(659.25, 0.08, 0.08, 'square', 0.04)
      playTone(783.99, 0.16, 0.16, 'square', 0.04)
    } else if (kind === 'alert') {
      playTone(280, 0, 0.1, 'sawtooth', 0.04)
      playTone(220, 0.12, 0.14, 'sawtooth', 0.04)
    }
  } catch {
    // Ignore autoplay errors
  }
}

export const useMascotStore = defineStore('mascot', () => {
  const state = ref<MascotState>('IDLE')
  const message = ref<string>(DEFAULT_MESSAGES.IDLE)
  const soundEnabled = ref<boolean>(false)
  const dorayakiCount = ref<number>(12)
  let resetTimer: ReturnType<typeof setTimeout> | null = null

  function setState(next: MascotState, customMsg?: string, autoResetMs = 0) {
    state.value = next
    message.value = customMsg || DEFAULT_MESSAGES[next]
    if (resetTimer) {
      clearTimeout(resetTimer)
      resetTimer = null
    }
    if (soundEnabled.value) {
      if (next === 'SUCCESS') playChiptune('success')
      else if (next === 'ALERT') playChiptune('alert')
      else if (next === 'FLYING' || next === 'JUDGING') playChiptune('bell')
    }
    if (autoResetMs > 0) {
      resetTimer = setTimeout(() => {
        state.value = 'IDLE'
        message.value = DEFAULT_MESSAGES.IDLE
      }, autoResetMs)
    }
  }

  function feedDorayaki() {
    dorayakiCount.value++
    setState('SUCCESS', `谢谢投喂第 ${dorayakiCount.value} 个黄金铜锣烧！干劲满满喵~`, 3500)
  }

  function toggleSound() {
    soundEnabled.value = !soundEnabled.value
    if (soundEnabled.value) {
      playChiptune('bell')
    }
  }

  function playClick() {
    if (soundEnabled.value) playChiptune('click')
  }

  return {
    state,
    message,
    soundEnabled,
    dorayakiCount,
    setState,
    feedDorayaki,
    toggleSound,
    playClick,
  }
})
