<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { MascotState } from '../stores/mascot'

const props = withDefaults(
  defineProps<{
    state?: MascotState
    size?: number
  }>(),
  {
    state: 'IDLE',
    size: 96,
  },
)

const frame = ref(0)
let timer: ReturnType<typeof setInterval> | null = null

onMounted(() => {
  timer = setInterval(() => {
    frame.value = (frame.value + 1) % 4
  }, 320)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
})

const animClass = computed(() => {
  if (props.state === 'FLYING') return 'animate-pixel-float'
  if (props.state === 'ALERT') return 'animate-pixel-shake'
  if (props.state === 'SUCCESS') return 'animate-pixel-jump'
  return ''
})

const isBlink = computed(() => props.state === 'IDLE' && frame.value === 3)
const rotorWide = computed(() => frame.value % 2 === 0)
const sparkleAlt = computed(() => frame.value % 2 === 1)
</script>

<template>
  <div
    class="inline-flex items-center justify-center select-none"
    :class="animClass"
    :style="{ width: `${size}px`, height: `${size}px` }"
  >
    <svg
      :width="size"
      :height="size"
      viewBox="0 0 24 24"
      shape-rendering="crispEdges"
      xmlns="http://www.w3.org/2000/svg"
    >
      <!-- FLYING: Golden Bamboo-Copter -->
      <g v-if="state === 'FLYING'">
        <rect v-if="rotorWide" x="5" y="1" width="14" height="1" fill="#FFD400" />
        <rect v-if="rotorWide" x="4" y="1" width="1" height="1" fill="#1D2B53" />
        <rect v-if="rotorWide" x="19" y="1" width="1" height="1" fill="#1D2B53" />
        <rect v-else x="8" y="1" width="8" height="1" fill="#FFE866" />
        <rect x="11" y="2" width="2" height="2" fill="#D97706" />
        <rect x="10" y="3" width="4" height="1" fill="#FFD400" />
        <!-- Wind lines -->
        <rect x="2" y="9" width="2" height="1" fill="#7DD3FC" />
        <rect x="1" y="11" width="3" height="1" fill="#7DD3FC" />
      </g>

      <!-- Default Telemetry Antenna (non-flying) -->
      <g v-else>
        <rect x="11" y="2" width="2" height="2" fill="#1D2B53" />
        <rect
          x="11"
          y="1"
          width="2"
          height="1"
          :fill="state === 'ALERT' ? '#E63946' : sparkleAlt ? '#38BDF8' : '#009EE3'"
        />
      </g>

      <!-- Cat Ears (Outer Outline + Blue Fill) -->
      <rect x="5" y="3" width="3" height="1" fill="#1D2B53" />
      <rect x="16" y="3" width="3" height="1" fill="#1D2B53" />
      <rect x="5" y="4" width="1" height="2" fill="#1D2B53" />
      <rect x="6" y="4" width="2" height="2" fill="#009EE3" />
      <rect x="16" y="4" width="2" height="2" fill="#009EE3" />
      <rect x="18" y="4" width="1" height="2" fill="#1D2B53" />

      <!-- Head Outline -->
      <rect x="7" y="4" width="10" height="1" fill="#1D2B53" />
      <rect x="4" y="6" width="1" height="7" fill="#1D2B53" />
      <rect x="19" y="6" width="1" height="7" fill="#1D2B53" />
      <rect x="5" y="13" width="14" height="1" fill="#1D2B53" />

      <!-- Head Blue Fill -->
      <rect x="5" y="5" width="14" height="8" fill="#009EE3" />
      <rect x="6" y="5" width="3" height="1" fill="#38BDF8" />

      <!-- White Face Lower Area -->
      <rect x="6" y="10" width="12" height="3" fill="#FFFDF7" />
      <rect x="7" y="9" width="10" height="1" fill="#FFFDF7" />

      <!-- Visor / Eyes Area -->
      <g v-if="state === 'ALERT'">
        <!-- Spiral Dizzy Eyes -->
        <rect x="7" y="7" width="4" height="3" fill="#FFFDF7" />
        <rect x="13" y="7" width="4" height="3" fill="#FFFDF7" />
        <rect x="8" y="8" width="2" height="1" fill="#1D2B53" />
        <rect x="14" y="8" width="2" height="1" fill="#1D2B53" />
        <rect v-if="sparkleAlt" x="7" y="7" width="1" height="1" fill="#1D2B53" />
        <rect v-if="sparkleAlt" x="16" y="9" width="1" height="1" fill="#1D2B53" />
        <!-- Red Exclamation Warning -->
        <rect x="20" y="2" width="3" height="5" fill="#1D2B53" />
        <rect x="21" y="3" width="1" height="3" fill="#E63946" />
        <rect x="20" y="8" width="3" height="3" fill="#1D2B53" />
        <rect x="21" y="9" width="1" height="1" fill="#E63946" />
      </g>

      <g v-else-if="state === 'JUDGING'">
        <!-- Square Judge Glasses -->
        <rect x="6" y="7" width="5" height="3" fill="#1D2B53" />
        <rect x="13" y="7" width="5" height="3" fill="#1D2B53" />
        <rect x="11" y="8" width="2" height="1" fill="#1D2B53" />
        <rect x="7" y="8" width="3" height="1" fill="#E0F4FF" />
        <rect x="14" y="8" width="3" height="1" fill="#E0F4FF" />
        <rect x="8" y="8" width="1" height="1" fill="#1D2B53" />
        <rect x="15" y="8" width="1" height="1" fill="#1D2B53" />
      </g>

      <g v-else>
        <!-- Signature Glowing Cyber-Visor -->
        <rect x="6" y="6" width="12" height="4" fill="#1D2B53" />
        <rect x="7" y="7" width="10" height="2" fill="#0F172A" />
        <template v-if="isBlink">
          <rect x="8" y="8" width="2" height="1" fill="#38BDF8" />
          <rect x="14" y="8" width="2" height="1" fill="#38BDF8" />
        </template>
        <template v-else-if="state === 'INSPECTING'">
          <rect x="8" y="7" width="2" height="2" fill="#67E8F9" />
          <rect x="14" y="7" width="2" height="2" fill="#67E8F9" />
        </template>
        <template v-else>
          <!-- Happy ^ ^ Cyan LED Eyes -->
          <rect x="8" y="7" width="2" height="1" fill="#38BDF8" />
          <rect x="7" y="8" width="1" height="1" fill="#38BDF8" />
          <rect x="10" y="8" width="1" height="1" fill="#38BDF8" />
          <rect x="14" y="7" width="2" height="1" fill="#38BDF8" />
          <rect x="13" y="8" width="1" height="1" fill="#38BDF8" />
          <rect x="16" y="8" width="1" height="1" fill="#38BDF8" />
        </template>
      </g>

      <!-- Red Nose & Mouth + Whiskers -->
      <rect x="11" y="10" width="2" height="1" fill="#E63946" />
      <rect v-if="state === 'ALERT'" x="10" y="11" width="4" height="2" fill="#1D2B53" />
      <rect v-if="state === 'ALERT'" x="11" y="12" width="2" height="1" fill="#FF6B9D" />
      <rect v-else x="10" y="11" width="4" height="1" fill="#1D2B53" />
      <rect v-if="state !== 'ALERT' && state !== 'JUDGING'" x="11" y="12" width="2" height="1" fill="#FF6B9D" />
      <!-- Whiskers -->
      <rect x="5" y="11" width="2" height="1" fill="#38BDF8" />
      <rect x="17" y="11" width="2" height="1" fill="#38BDF8" />

      <!-- Crimson Collar + Golden Telemetry Bell -->
      <rect x="6" y="13" width="12" height="2" fill="#E63946" />
      <rect x="5" y="13" width="1" height="2" fill="#1D2B53" />
      <rect x="18" y="13" width="1" height="2" fill="#1D2B53" />
      <rect x="10" y="13" width="4" height="3" fill="#1D2B53" />
      <rect x="11" y="14" width="2" height="2" fill="#FFD400" />
      <rect v-if="sparkleAlt" x="11" y="14" width="1" height="1" fill="#FFFDF7" />

      <!-- Body + White 4D Belly Pocket -->
      <rect x="6" y="15" width="12" height="6" fill="#009EE3" />
      <rect x="5" y="15" width="1" height="6" fill="#1D2B53" />
      <rect x="18" y="15" width="1" height="6" fill="#1D2B53" />
      <rect x="8" y="16" width="8" height="4" fill="#FFFDF7" />
      <!-- 4D Pocket Semicircle Line -->
      <rect x="9" y="17" width="6" height="1" fill="#009EE3" />
      <rect x="10" y="18" width="4" height="1" fill="#E0F4FF" />

      <!-- Arms -->
      <rect x="3" y="15" width="2" height="3" fill="#009EE3" />
      <rect x="2" y="17" width="2" height="2" fill="#FFFDF7" />
      <rect x="19" y="15" width="2" height="3" fill="#009EE3" />
      <rect x="20" y="16" width="2" height="2" fill="#FFFDF7" />

      <!-- Feet -->
      <rect x="6" y="21" width="5" height="2" fill="#FFFDF7" />
      <rect x="13" y="21" width="5" height="2" fill="#FFFDF7" />
      <rect x="6" y="22" width="5" height="1" fill="#1D2B53" />
      <rect x="13" y="22" width="5" height="1" fill="#1D2B53" />
      <rect x="11" y="21" width="2" height="1" fill="#1D2B53" />

      <!-- INSPECTING: Magnifying Glass + Cyan Trace Hologram -->
      <g v-if="state === 'INSPECTING'">
        <rect x="16" y="14" width="4" height="4" fill="#1D2B53" />
        <rect x="17" y="15" width="2" height="2" fill="#BAE6FD" />
        <rect x="15" y="18" width="2" height="2" fill="#92400E" />
        <rect x="20" y="10" width="3" height="5" fill="#67E8F9" opacity="0.85" />
        <rect x="21" y="11" width="1" height="1" fill="#0284C7" />
        <rect x="21" y="13" width="2" height="1" fill="#0284C7" />
      </g>

      <!-- SUCCESS: Golden Dorayaki + Pixel Stars -->
      <g v-if="state === 'SUCCESS'">
        <rect x="9" y="16" width="6" height="3" fill="#D97706" />
        <rect x="10" y="17" width="4" height="1" fill="#78350F" />
        <rect x="10" y="16" width="4" height="1" fill="#F59E0B" />
        <!-- Pixel Stars -->
        <rect :x="sparkleAlt ? 1 : 2" y="4" width="2" height="2" fill="#FFD400" />
        <rect :x="sparkleAlt ? 21 : 20" y="5" width="2" height="2" fill="#FFD400" />
        <rect x="2" y="12" width="1" height="1" fill="#FFD400" />
        <rect x="22" y="12" width="1" height="1" fill="#FFD400" />
      </g>

      <!-- JUDGING: Checkmark Clipboard -->
      <g v-if="state === 'JUDGING'">
        <rect x="17" y="14" width="5" height="6" fill="#92400E" />
        <rect x="18" y="15" width="3" height="4" fill="#FFFDF7" />
        <rect x="18" y="17" width="1" height="1" fill="#16A34A" />
        <rect x="19" y="18" width="1" height="1" fill="#16A34A" />
        <rect x="20" y="16" width="1" height="2" fill="#16A34A" />
      </g>
    </svg>
  </div>
</template>
