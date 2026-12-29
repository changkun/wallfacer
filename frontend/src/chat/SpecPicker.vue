<script setup lang="ts">
// Finds the spec that the next message is about.
import { computed, ref } from 'vue';
import { nameScore } from '../lib/nameScore';
import AppIcon from '../ui/AppIcon.vue';
import SearchList from '../ui/SearchList.vue';
import type { SpecChoice } from './about';

const open = defineModel<boolean>('open', { required: true });
const props = defineProps<{ specs: SpecChoice[]; current: string; anchor: HTMLElement | null }>();
const emit = defineEmits<{ choose: [path: string] }>();

const words = ref('');
const found = computed(() => {
  const wanted = words.value.trim();
  if (!wanted) return props.specs;
  return props.specs.map((spec) => ({ spec, score: nameScore(spec.name, wanted) })).filter((s) => s.score > 0)
    .sort((a, b) => b.score - a.score).map((s) => s.spec);
});
function choose({ key }: SpecChoice) {
  open.value = false;
  emit('choose', key);
}
</script>

<template>
  <SearchList v-model:open="open" v-model:words="words" :anchor="anchor" :items="found" :current="current" label="Find a spec" placeholder="Find a spec" list-label="Specs" @choose="choose">
    <template #row="{ item }"><AppIcon name="plan" :size="14" /><span class="spec-picker__name">{{ item.name }}</span></template>
    <p v-if="!found.length" class="spec-picker__none">No specs found.</p>
  </SearchList>
</template>

<style scoped>
.spec-picker__name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.spec-picker__none {
  margin: 0;
  padding: 6px 8px;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
</style>
