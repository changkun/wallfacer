<script setup lang="ts">
// What a word can become while it is typed. The focus stays in the text.
import { nextTick, ref, watch } from 'vue';
import ThingMark from '../ThingMark.vue';
import type { Suggestion } from './useSuggestions';

defineProps<{ items: Suggestion[]; error: string }>();
defineEmits<{ choose: [Suggestion] }>();
/** The one that Enter takes. */
const at = defineModel<number>('at', { required: true });
const list = ref<HTMLElement | null>(null);
watch(at, async (i) => {
  await nextTick();
  // The heading above the first one comes into view with it.
  const row = i ? list.value?.querySelector('[aria-selected="true"]') : list.value?.firstElementChild;
  row?.scrollIntoView({ block: 'nearest' });
});
</script>

<template>
  <ul ref="list" class="suggestions" role="listbox" aria-label="Suggestions">
    <li v-if="error" class="suggestions__error" role="alert">{{ error }}</li>
    <template v-else>
      <template v-for="(item, i) in items" :key="item.insert">
        <li v-if="item.group && item.group !== items[i - 1]?.group" class="eyebrow suggestions__group" role="presentation">{{ item.group }}</li>
        <li
          role="option" class="suggestions__row" :class="{ at: i === at, 'suggestions__row--named': item.mark }"
          :aria-selected="i === at" @mousedown.prevent="$emit('choose', item)" @pointermove="at = i"
        ><ThingMark v-if="item.mark" :mark="item.mark" /><b>{{ item.label }}</b> <span>{{ item.hint }}</span></li>
      </template>
    </template>
  </ul>
</template>

<style scoped>
.suggestions {
  z-index: var(--z-layer);
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.suggestions__group {
  padding: 8px 10px 2px;
}
.suggestions__row,
.suggestions__error {
  min-height: var(--touch);
  display: flex;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.suggestions__row.at {
  background: var(--bg-active);
}
.suggestions b {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The mark tells what it is, and the name more than where that is. */
.suggestions__row--named {
  align-items: center;
}
.suggestions__row--named > b {
  max-width: calc(100% - 9em);
}
.suggestions span {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions__error {
  color: var(--err-ink);
  cursor: default;
}
</style>
