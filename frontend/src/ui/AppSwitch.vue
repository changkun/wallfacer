<script setup lang="ts">
// The one on/off control. It shows what is stored, not what was pressed: the
// owner saves on change and passes the new value back, so a failed save leaves
// the switch where it was.
defineProps<{ on: boolean; label: string; busy?: boolean; disabled?: boolean; hideLabel?: boolean }>();
const emit = defineEmits<{ change: [boolean] }>();
</script>

<template>
  <button
    type="button" class="app-switch" role="switch" :aria-checked="on" :aria-busy="busy || undefined"
    :aria-label="hideLabel ? label : undefined" :disabled="disabled || busy" @click="emit('change', !on)"
  >
    <span v-if="!hideLabel" class="app-switch__label">{{ label }}</span>
    <span class="app-switch__track" aria-hidden="true"><span class="app-switch__thumb" /></span>
  </button>
</template>

<style scoped>
.app-switch {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.app-switch:disabled {
  cursor: default;
  opacity: 0.55;
}
.app-switch__label {
  flex: 1;
}
.app-switch__track {
  position: relative;
  flex: none;
  width: 32px;
  height: 18px;
  border-radius: var(--r-pill);
  background: var(--ink-4);
  transition: background var(--dur-hover);
}
.app-switch[aria-checked='true'] .app-switch__track {
  background: var(--accent);
}
.app-switch__thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--accent-fg);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.25);
  transition: transform var(--dur-hover) var(--ease-fluid);
}
.app-switch[aria-checked='true'] .app-switch__thumb {
  transform: translateX(14px);
}
.app-switch:focus-visible {
  outline: none;
}
.app-switch:focus-visible .app-switch__track {
  outline: 2px solid var(--accent-ring);
  outline-offset: 2px;
}
</style>
