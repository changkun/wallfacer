<script setup lang="ts">
// Chooses the tasks that a task waits for: a chip for each, and a list of those that
// there are.
import { computed, ref } from 'vue';
import type { TaskStatus } from '../api/types';
import { TASK_STATUS } from '../lib/labels';
import AppIcon from '../ui/AppIcon.vue';
import SearchList from '../ui/SearchList.vue';
import StateGlyph from '../ui/StateGlyph.vue';

const props = defineProps<{
  modelValue: string[];
  /** Those that are chosen, with what to call them. */
  chosen: { id: string; name: string }[];
  /** Those to choose from. */
  tasks: { id: string; name: string; status: TaskStatus }[];
}>();
const emit = defineEmits<{ 'update:modelValue': [string[]] }>();

const open = ref(false);
const words = ref('');
const anchor = ref<HTMLElement | null>(null);

// Work that is under way first: that is what one waits for.
const ORDER = ['in_progress', 'committing', 'waiting', 'failed', 'backlog', 'done'];
const found = computed(() => {
  const wanted = words.value.toLowerCase().split(/\s+/).filter(Boolean);
  return props.tasks
    .filter((t) => ORDER.includes(t.status))
    .map(({ id, name, status }) => ({ key: id, name, status }))
    .filter((t) => wanted.every((w) => t.name.toLowerCase().includes(w)))
    .sort((a, b) => ORDER.indexOf(a.status) - ORDER.indexOf(b.status));
});

function toggle(id: string) {
  const rest = props.modelValue.filter((d) => d !== id);
  emit('update:modelValue', rest.length < props.modelValue.length ? rest : [...props.modelValue, id]);
}
</script>

<template>
  <div ref="anchor" class="field chips-field">
    <span v-for="d in chosen" :key="d.id" class="chip" :title="d.name">
      <span class="chip__text">{{ d.name }}</span>
      <button type="button" class="chip__remove" :aria-label="`Remove “${d.name}”`" @click="toggle(d.id)"><AppIcon name="close" :size="11" /></button>
    </span>
    <button type="button" class="dependency-add" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open">
      <AppIcon name="add" :size="12" /> {{ chosen.length ? 'Add another' : 'Choose tasks' }}
    </button>
  </div>
  <SearchList v-model:open="open" v-model:words="words" :anchor="anchor" :items="found" :chosen="modelValue" label="Find a task" placeholder="Find a task" list-label="Tasks" @choose="toggle($event.key)">
    <template #row="{ item }">
      <AppIcon name="check" :size="14" :class="{ off: !modelValue.includes(item.key) }" />
      <StateGlyph :glyph="TASK_STATUS[item.status].glyph" :label="TASK_STATUS[item.status].label" :size="14" />
      <span class="dependency__name">{{ item.name }}</span>
    </template>
    <p v-if="!found.length" class="dependency__quiet dependency__none">{{ words ? 'No matching tasks.' : 'No other tasks.' }}</p>
  </SearchList>
</template>

<style scoped src="./chips.css"></style>
<style scoped>
.dependency-add {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 22px;
  padding: 0 5px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.dependency-add:hover {
  color: var(--ink);
}
.off {
  visibility: hidden;
}
.dependency__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dependency__quiet {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.dependency__none {
  margin: 0;
  padding: 6px 8px;
}
</style>
