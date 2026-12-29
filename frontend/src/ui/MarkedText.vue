<script setup lang="ts">
// A text with the words that the person looks for marked in it, where they are found.
import { computed } from 'vue';
import { countsAt } from '../lib/wordPlace';

const props = defineProps<{ text: string; words: readonly string[] }>();

/** Every second part is a match. */
const parts = computed(() => {
  const wanted = props.words.filter(Boolean).sort((a, b) => b.length - a.length);
  if (!wanted.length) return [props.text];
  const any = wanted.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
  const cut: string[] = [];
  let from = 0;
  for (const { 0: word, index } of props.text.matchAll(new RegExp(any, 'gi'))) {
    if (!countsAt(props.text, index, word)) continue;
    cut.push(props.text.slice(from, index), word);
    from = index + word.length;
  }
  return [...cut, props.text.slice(from)];
});
</script>

<template>
  <template v-for="(part, i) in parts" :key="i"><mark v-if="i % 2" class="search-highlight">{{ part }}</mark><template v-else>{{ part }}</template></template>
</template>
