<script setup lang="ts">
import { nextTick, ref, watch } from 'vue';
import { AlertTriangle, HelpCircle } from 'lucide-vue-next';
import { confirmState, resolveConfirm } from '../../stores/adminStore';

const inputEl = ref<HTMLInputElement | null>(null);

watch(
  () => confirmState.open,
  async (open) => {
    if (open && confirmState.showInput) {
      await nextTick();
      inputEl.value?.focus();
      inputEl.value?.select();
    }
  },
);
</script>

<template>
  <Teleport to="body">
    <Transition name="confirm-fade">
      <div v-if="confirmState.open" class="confirm-backdrop" @click.self="resolveConfirm(false)">
        <div class="confirm-dialog" role="alertdialog" aria-modal="true">
          <div class="confirm-body">
            <div class="confirm-icon" :class="confirmState.danger ? 'danger' : 'info'">
              <AlertTriangle v-if="confirmState.danger" :size="20" />
              <HelpCircle v-else :size="20" />
            </div>
            <div class="confirm-text">
              <h3>{{ confirmState.title }}</h3>
              <p>{{ confirmState.message }}</p>
              <input
                v-if="confirmState.showInput"
                ref="inputEl"
                v-model="confirmState.inputValue"
                :placeholder="confirmState.inputPlaceholder"
                style="margin-top:10px"
                @keyup.enter="resolveConfirm(true)"
                @keyup.esc="resolveConfirm(false)"
              />
            </div>
          </div>
          <footer class="confirm-footer">
            <button type="button" class="btn secondary sm" @click="resolveConfirm(false)">取消</button>
            <button
              type="button"
              class="btn sm"
              :class="confirmState.danger ? 'danger' : 'primary'"
              @click="resolveConfirm(true)"
            >
              {{ confirmState.confirmText || '确认' }}
            </button>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.confirm-backdrop {
  position: fixed;
  inset: 0;
  z-index: 180;
  background: var(--bg-overlay);
  backdrop-filter: blur(2px);
  display: grid;
  place-items: center;
  padding: 20px;
}
.confirm-dialog {
  width: 100%;
  max-width: 420px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 12px;
  box-shadow: var(--shadow-md);
  overflow: hidden;
}
.confirm-body {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 20px 20px 16px;
}
.confirm-icon {
  width: 38px;
  height: 38px;
  border-radius: 10px;
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.confirm-icon.danger { background: var(--danger-bg); color: var(--danger); }
.confirm-icon.info { background: var(--brand-soft); color: var(--brand); }
.confirm-text { flex: 1; min-width: 0; }
.confirm-text h3 { margin: 0 0 4px; font-size: 15px; font-weight: 700; color: var(--text-primary); }
.confirm-text p { margin: 0; font-size: 13px; color: var(--text-secondary); line-height: 1.5; }
.confirm-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 18px;
  border-top: 1px solid var(--border-subtle);
  background: var(--bg-subtle);
}
.confirm-fade-enter-active, .confirm-fade-leave-active { transition: opacity 0.16s ease; }
.confirm-fade-enter-from, .confirm-fade-leave-to { opacity: 0; }
</style>
