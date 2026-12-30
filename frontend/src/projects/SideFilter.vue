<script setup lang="ts">
// The filter for the names in a tab of a project, in the line of the tabs. It is there from a press
// on its icon until Escape, or until the person leaves it with nothing in it.
import { onMounted, ref } from 'vue';
import SearchField from '../ui/SearchField.vue';
import type { SideTools } from './sideTools';

const props = defineProps<{ of: SideTools }>();
const { words, filter, finds } = props.of;

const box = ref<HTMLElement | null>(null);
onMounted(() => box.value?.querySelector('input')?.focus());
</script>

<template>
  <div ref="box" class="side-filter" @keydown.esc="filter(false)" @focusout="words || filter(false)">
    <SearchField v-model="words" icon="filter" :label="finds" placeholder="Filter" />
  </div>
</template>

<style scoped>
.side-filter {
  flex: 0 1 200px;
  display: flex;
  min-width: 104px;
  animation: fade var(--dur-in) var(--ease-fluid);
}
</style>
