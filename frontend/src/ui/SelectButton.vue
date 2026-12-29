<script setup lang="ts">
// What opens a list to choose from: the chosen value and an arrow. As a row of a sheet it is
// the name of what is set, and its value.
import { computed, ref } from 'vue';
import AppIcon from './AppIcon.vue';

const props = withDefaults(defineProps<{
  /** The chosen value in words. */
  text?: string;
  /** Shown without one. */
  placeholder?: string;
  open: boolean;
  /** The ID of the list, when it is known. */
  list?: string;
  /** Without a frame, for the content of a page: words and an arrow. */
  small?: boolean;
  /** The name of a row, see styles/options.css. */
  row?: string;
  /** What a press opens. */
  opens?: 'listbox' | 'dialog';
}>(), { text: undefined, placeholder: undefined, list: undefined, row: undefined, opens: 'listbox' });

const button = ref<HTMLElement | null>(null);
const value = ref<HTMLElement | null>(null);
/** What it opens lies at the value, which in a row does not begin where the button does. */
defineExpose({ anchor: computed(() => (props.row ? value.value : button.value)) });
</script>

<template>
  <button
    ref="button" type="button" class="select-button" :class="{ small, option: row, reach: small }" :role="opens === 'listbox' ? 'combobox' : undefined" :aria-haspopup="opens"
    :aria-expanded="open" :aria-controls="open ? list : undefined"
  >
    <span v-if="row" class="option__name">{{ row }}</span>
    <span ref="value" class="select-button__value" :class="{ nothing: !text }">{{ text || placeholder }}</span>
    <AppIcon v-if="!row" class="select-button__caret" name="chevron-down" :size="14" />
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
.select-button.option {
  gap: 0;
  padding: 0 8px;
  border: none;
  background: none;
}
.select-button.option:hover,
.select-button.option[aria-expanded='true'] {
  background: var(--bg-hover);
}
.select-button:hover {
  border-color: color-mix(in srgb, var(--ink) 22%, transparent);
}
.select-button.small:hover,
.select-button.small[aria-expanded='true'] {
  border-color: transparent;
  background: var(--bg-hover);
  color: var(--ink);
}
.select-button:disabled {
  border-color: transparent;
  background: var(--bg-active);
  color: var(--ink-3);
  cursor: default;
}
.select-button:is(.small, .option):disabled {
  background: none;
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .select-button:not(.small, .option) {
    padding-inline: 12px;
  }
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
