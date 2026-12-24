<script setup lang="ts">
// Filters the cards on the board. A text that starts with "@" goes to the
// search over everything instead.
import { ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { hint, useShortcuts } from '../ui/shortcuts';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';

const tasks = useTaskStore();
const ui = useUiStore();
const field = ref<HTMLInputElement | null>(null);
const text = ref(tasks.filterQuery);

watch(text, (now) => {
  const wanted = now.trim();
  if (wanted.length > 1 && wanted.startsWith('@')) {
    text.value = '';
    ui.openPaletteWith(wanted.slice(1));
  } else {
    tasks.filterQuery = wanted.toLowerCase();
  }
});
// A press on a tag filters by it; the field then shows the filter.
watch(() => tasks.filterQuery, (filter) => {
  if (filter !== text.value.trim().toLowerCase()) text.value = filter;
});

useShortcuts({ filter: () => field.value?.focus() });
function leave() {
  text.value = '';
  field.value?.blur();
}
</script>

<template>
  <div class="task-search-wrapper">
    <AppIcon class="task-search-icon" name="filter" :size="14" />
    <input
      ref="field" v-model="text" type="text" class="task-search-input" aria-label="Filter the tasks"
      placeholder="Filter the tasks" :title="`Words, #tag, or @ to search everything (${hint('filter')})`" autocomplete="off"
      @keydown.escape.prevent="leave"
    >
    <button v-if="text" type="button" class="task-search-clear" title="Clear the filter" aria-label="Clear the filter" @click="text = ''">
      <AppIcon name="close" :size="12" />
    </button>
  </div>
</template>
