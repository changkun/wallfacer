<script setup lang="ts">
// What a word can become while it is typed. The focus stays in the text.
import { nextTick, ref, watch } from 'vue';
import type { Suggestion } from './useSuggestions';

defineProps<{ items: Suggestion[]; error: string }>();
defineEmits<{ choose: [Suggestion] }>();
/** The one that Enter takes. */
const at = defineModel<number>('at', { required: true });
const list = ref<HTMLElement | null>(null);
watch(at, async (i) => {
  await nextTick();
  list.value?.children[i]?.scrollIntoView({ block: 'nearest' });
});
</script>

<template>
  <ul ref="list" class="suggestions" role="listbox" aria-label="Suggestions">
    <li v-if="error" class="suggestions__error" role="alert">{{ error }}</li>
    <template v-else>
      <li
        v-for="(item, i) in items" :key="item.insert" role="option" :class="{ at: i === at }"
        :aria-selected="i === at" @mousedown.prevent="$emit('choose', item)" @pointermove="at = i"
      ><b>{{ item.label }}</b> <span>{{ item.hint }}</span></li>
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
.suggestions > li + li {
  margin-top: 2px;
}
.suggestions > li {
  min-height: var(--touch);
  display: flex;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.suggestions > li.at {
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
.suggestions span {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions > .suggestions__error {
  color: var(--err-ink);
  cursor: default;
}
</style>
