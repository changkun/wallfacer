<script setup lang="ts">
// The card of a comment on lines, whoever wrote it and wherever it is kept. One that folds is a
// row with its first words, which opens with a press.
import { plainText } from '../lib/plainText';

defineProps<{ folds?: boolean; /** Whom the row names. */ who?: string; text?: string; state?: string; resolved?: boolean }>();
const open = defineModel<boolean>('open', { default: false });
</script>

<template>
  <article class="comment">
    <button v-if="folds && !open" type="button" class="comment__row" aria-expanded="false" @click="open = true">
      <span v-if="who" class="comment__quiet">{{ who }}</span>
      <span class="comment__first" :class="{ 'is-done': resolved }" :title="plainText(text)">{{ plainText(text) }}</span>
      <span class="comment__quiet">{{ state }}</span>
    </button>
    <slot v-else />
  </article>
</template>

<style scoped>
.comment {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px 12px 8px 16px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-float);
  background: var(--bg-card);
  font: var(--fs-base) / 1.5 var(--font-sans);
  overflow-wrap: anywhere;
}
.comment + .comment {
  margin-top: 6px;
}
.comment__row {
  min-height: var(--touch);
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin: -8px -12px -8px -16px;
  padding: 6px 16px;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.comment__quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.comment__first {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.comment__first.is-done {
  color: var(--ink-3);
}
</style>
