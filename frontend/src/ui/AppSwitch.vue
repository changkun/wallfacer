<script setup lang="ts">
// The one on/off control. It shows what is stored, not what was pressed: the
// owner saves on change and passes the new value back, so a failed save leaves
// the switch where it was.
defineProps<{
  on: boolean;
  label: string;
  /** A word in grey beside the name, such as when it happens. */
  note?: string;
  busy?: boolean;
  disabled?: boolean;
  hideLabel?: boolean;
}>();
const emit = defineEmits<{ change: [boolean] }>();
</script>

<template>
  <button
    type="button" class="app-switch" role="switch" :aria-checked="on" :aria-busy="busy || undefined"
    :aria-label="hideLabel || note ? label : undefined" :disabled="disabled || busy" @click="emit('change', !on)"
  >
    <span v-if="!hideLabel" class="app-switch__label">{{ label }} <span v-if="note" class="app-switch__note">{{ note }}</span></span>
    <span class="app-switch__track" aria-hidden="true"><span class="app-switch__thumb" /></span>
  </button>
</template>

<style scoped>
.app-switch {
  --size: 12px; /* of the thumb, from which the track follows */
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
@media (max-width: 860px) {
  .app-switch {
    --size: 22px;
    min-width: 40px;
    min-height: 40px;
    justify-content: end; /* it ends where the other controls of a page end */
  }
}
.app-switch:disabled {
  color: var(--ink-3);
  cursor: default;
}
.app-switch:disabled .app-switch__track {
  opacity: 0.55;
}
.app-switch__label {
  flex: 1;
}
.app-switch__note {
  margin-left: 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.app-switch__track {
  position: relative;
  flex: none;
  width: calc(2 * var(--size) + 4px);
  height: calc(var(--size) + 4px);
  border-radius: var(--r-pill);
  background: var(--ink-4);
  transition: background var(--dur-hover);
}
.app-switch[aria-checked='true'] .app-switch__track {
  background: var(--ink);
}
.app-switch__thumb {
  position: absolute;
  top: 2px;
  left: 2px;
  width: var(--size);
  height: var(--size);
  border-radius: 50%;
  background: var(--thumb);
  transition: transform var(--dur-hover) var(--ease-fluid);
}
.app-switch[aria-checked='true'] .app-switch__thumb {
  background: var(--bg-card);
  transform: translateX(var(--size));
}
.app-switch:focus-visible {
  outline: none;
}
.app-switch:focus-visible .app-switch__track {
  outline: 2px solid var(--focus-ring);
  outline-offset: 2px;
}
</style>
