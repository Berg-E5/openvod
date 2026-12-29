<script setup lang="ts">
import { AlertCircle, CheckCircle2, Info, X } from 'lucide-vue-next';
import { dismissToast, toasts } from '../../stores/adminStore';
</script>

<template>
  <Teleport to="body">
    <div class="toast-stack" aria-live="polite">
      <TransitionGroup name="toast-slide">
        <div v-for="t in toasts" :key="t.id" class="toast-item" :class="t.type">
          <CheckCircle2 v-if="t.type === 'success'" :size="17" class="toast-icon" />
          <AlertCircle v-else-if="t.type === 'error'" :size="17" class="toast-icon" />
          <Info v-else :size="17" class="toast-icon" />
          <span class="toast-msg">{{ t.message }}</span>
          <button type="button" class="toast-close" aria-label="关闭通知" @click="dismissToast(t.id)">
            <X :size="14" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.toast-stack {
  position: fixed;
  top: 66px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 200;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  width: min(420px, calc(100vw - 32px));
  pointer-events: none;
}
.toast-item {
  width: 100%;
  pointer-events: auto;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 11px 14px;
  border-radius: 10px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  box-shadow: var(--shadow-md);
  font-size: 13px;
  color: var(--text-primary);
}
.toast-item.success { border-left: 3px solid var(--success); }
.toast-item.success .toast-icon { color: var(--success); }
.toast-item.error { border-left: 3px solid var(--danger); }
.toast-item.error .toast-icon { color: var(--danger); }
.toast-item.info { border-left: 3px solid var(--brand); }
.toast-item.info .toast-icon { color: var(--brand); }
.toast-icon { flex-shrink: 0; margin-top: 1px; }
.toast-msg { flex: 1; line-height: 1.45; }
.toast-close {
  border: none;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
  padding: 2px;
  border-radius: 4px;
}
.toast-close:hover { color: var(--text-primary); background: var(--bg-hover); }

.toast-slide-enter-active, .toast-slide-leave-active { transition: all 0.22s ease; }
.toast-slide-enter-from { opacity: 0; transform: translateX(24px); }
.toast-slide-leave-to { opacity: 0; transform: translateX(24px); }
</style>
