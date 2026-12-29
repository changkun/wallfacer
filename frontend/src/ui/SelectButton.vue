<script setup lang="ts">
// What opens a list to choose from: the chosen value and an arrow. In a line of several, a
// mark says what the value is of, and there is no arrow.
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';

withDefaults(defineProps<{
  /** The chosen value in words. */
  text?: string;
  /** Shown without one. */
  placeholder?: string;
  open: boolean;
  /** The ID of the list, when it is known. */
  list?: string;
  /** Without a frame, for the content of a page: words and an arrow. */
  small?: boolean;
  /** One of several in a line under a text: a mark and the value. */
  inline?: boolean;
  /** The mark of one in a line. The slot "mark" takes its place. */
  icon?: IconName;
  /** The value is the one that holds without a choice. In a line it is grey. */
  usual?: boolean;
  /** What a press opens. */
  opens?: 'listbox' | 'dialog';
}>(), { text: undefined, placeholder: undefined, list: undefined, icon: undefined, opens: 'listbox' });
</script>

<template>
  <button
    type="button" class="select-button" :class="{ small, inline, usual, reach: small || inline }" :role="opens === 'listbox' ? 'combobox' : undefined" :aria-haspopup="opens"
    :aria-expanded="open" :aria-controls="open ? list : undefined"
  >
    <slot name="mark"><AppIcon v-if="icon" class="select-button__mark" :name="icon" :size="14" /></slot>
    <span class="select-button__value" :class="{ nothing: !text }">{{ text || placeholder }}</span>
    <AppIcon v-if="!inline" class="select-button__caret" name="chevron-down" :size="14" />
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
.select-button.inline {
  gap: 6px;
  width: auto;
  max-width: 100%;
  min-height: var(--h-control-sm);
  padding: 1px 7px;
  border-color: transparent;
  background: none;
  font-size: var(--fs-sm);
}
.select-button.inline.usual {
  color: var(--ink-3);
}
/* A name that is still loading has its room. */
.select-button.inline .select-button__value:empty {
  min-width: 52px;
}
.select-button__mark {
  flex-shrink: 0;
  color: var(--ink-3);
}
.select-button:hover {
  border-color: color-mix(in srgb, var(--ink) 22%, transparent);
}
.select-button:is(.small, .inline):hover,
.select-button:is(.small, .inline)[aria-expanded='true'] {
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
.select-button:is(.small, .inline):disabled {
  background: none;
  color: var(--ink-3);
}
@media (max-width: 860px) {
  .select-button:not(.small, .inline) {
    padding-inline: 12px;
  }
  .select-button.inline {
    font-size: var(--fs-base);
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
