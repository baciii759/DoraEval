<script setup lang="ts">
import { useMessage } from './stores/message'

const message = useMessage()
</script>

<template>
  <router-view />
  <Teleport to="body">
    <div role="status" aria-live="polite" aria-atomic="true" class="global-message">
      <Transition name="message">
        <div v-if="message.current" class="global-message-content" :class="message.current.tone">
          <span aria-hidden="true">{{ message.current.tone === 'success' ? '✓' : '!' }}</span>
          {{ message.current.text }}
        </div>
      </Transition>
    </div>
  </Teleport>
</template>

<style scoped>
.global-message { position: fixed; inset: max(16px, env(safe-area-inset-top)) 12px auto; z-index: 10000; display: flex; justify-content: center; pointer-events: none; }
.global-message-content { display: flex; align-items: baseline; gap: 8px; max-width: min(100%, 34rem); padding: 9px 15px; border: 1px solid #b9cdbf; border-radius: 8px; background: #fcfffd; box-shadow: 0 4px 16px #17294a24; color: #265538; font-size: 14px; overflow-wrap: anywhere; }
.global-message-content.error { color: #842d2a; background: #fffafa; border-color: #e4c1bf; }
.message-enter-active, .message-leave-active { transition: opacity .15s ease; }
.message-enter-from, .message-leave-to { opacity: 0; }
@media (prefers-reduced-motion: reduce) { .message-enter-active, .message-leave-active { transition: none; } }
</style>
