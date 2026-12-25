<script setup lang="ts">
// A text with the words that the person looks for marked in it.
import { computed } from 'vue';

const props = defineProps<{ text: string; words: readonly string[] }>();

/** Every second part is a match. */
const parts = computed(() => {
  const wanted = props.words.filter(Boolean).sort((a, b) => b.length - a.length);
  if (!wanted.length) return [props.text];
  const any = wanted.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
  return props.text.split(new RegExp(`(${any})`, 'gi'));
});
</script>

<template>
  <template v-for="(part, i) in parts" :key="i"><mark v-if="i % 2" class="search-highlight">{{ part }}</mark><template v-else>{{ part }}</template></template>
</template>
