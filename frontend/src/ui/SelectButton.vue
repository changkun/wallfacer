<script setup lang="ts">
// What opens a list to choose from: the chosen value and an arrow.
import AppIcon from './AppIcon.vue';

defineProps<{
  /** The chosen value in words. */
  text?: string;
  /** Shown without one. */
  placeholder?: string;
  open: boolean;
  /** The ID of the list, when it is known. */
  list?: string;
  /** Without a frame, for the content of a page: words and an arrow. */
  small?: boolean;
}>();
</script>

<template>
  <button type="button" class="select-button" :class="{ small }" role="combobox" aria-haspopup="listbox" :aria-expanded="open" :aria-controls="open ? list : undefined">
    <span class="select-button__value" :class="{ nothing: !text }">{{ text || placeholder }}</span>
    <AppIcon class="select-button__caret" name="chevron-down" :size="14" />
  </button>
</template>

<style scoped>
.select-button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: var(--h-control);
  background: var(--bg-card);
  border: 1px solid var(--rule-2);
  color: var(--ink);
  border-radius: var(--r-sm);
  padding: 3px 9px;
  font: inherit;
  font-size: var(--fs-base);
  cursor: pointer;
  text-align: left;
  transition: border-color var(--dur-hover), background var(--dur-hover);
}
.select-button.small {
  gap: 4px;
  min-height: var(--h-control-sm);
  padding: 1px 6px 1px 8px;
  border-color: transparent;
  background: none;
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.select-button:hover {
  border-color: color-mix(in srgb, var(--ink) 22%, transparent);
}
.select-button.small:is(:hover, [aria-expanded='true']) {
  border-color: transparent;
  background: var(--bg-hover);
  color: var(--ink);
}
.select-button:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.select-button__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.select-button__value.nothing {
  color: var(--ink-3);
}
.select-button__caret {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--ink-3);
}
</style>
