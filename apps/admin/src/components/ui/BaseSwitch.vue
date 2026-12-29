<script setup lang="ts">
defineProps<{
  modelValue: boolean;
  label?: string;
  disabled?: boolean;
  size?: 'sm' | 'md';
}>();

const emit = defineEmits<{
  (e: 'update:modelValue', val: boolean): void;
  (e: 'change', val: boolean): void;
}>();

function toggle(cur: boolean, disabled?: boolean) {
  if (disabled) return;
  emit('update:modelValue', !cur);
  emit('change', !cur);
}
</script>

<template>
  <button
    type="button"
    role="switch"
    :aria-checked="modelValue"
    :disabled="disabled"
    class="ov-switch-wrap"
    @click="toggle(modelValue, disabled)"
  >
    <span class="ov-switch" :class="[size || 'md', { on: modelValue }]">
      <span class="ov-switch-thumb" />
    </span>
    <span v-if="label" class="ov-switch-label">{{ label }}</span>
  </button>
</template>

<style scoped>
.ov-switch-wrap {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  background: transparent;
  border: none;
  padding: 0;
  cursor: pointer;
  color: var(--text-primary);
  font-family: inherit;
  font-size: 13px;
}
.ov-switch-wrap:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
.ov-switch {
  position: relative;
  display: inline-flex;
  align-items: center;
  width: 38px;
  height: 21px;
  border-radius: 999px;
  background: var(--border-strong);
  transition: background-color 0.18s ease;
  flex-shrink: 0;
}
.ov-switch.sm {
  width: 32px;
  height: 18px;
}
.ov-switch.on {
  background: var(--brand);
}
.ov-switch-thumb {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: #ffffff;
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.25);
  transform: translateX(2px);
  transition: transform 0.18s ease;
}
.ov-switch.sm .ov-switch-thumb {
  width: 14px;
  height: 14px;
}
.ov-switch.on .ov-switch-thumb {
  transform: translateX(19px);
}
.ov-switch.sm.on .ov-switch-thumb {
  transform: translateX(16px);
}
.ov-switch-label {
  color: var(--text-secondary);
  font-weight: 500;
}
</style>
