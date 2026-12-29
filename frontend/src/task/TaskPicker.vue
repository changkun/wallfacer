<script setup lang="ts">
// Chooses the tasks that a task waits for: a control that says how many there are, and a
// list of those that there are.
import { computed, ref, type ComponentPublicInstance } from 'vue';
import type { TaskStatus } from '../api/types';
import { plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import AppIcon from '../ui/AppIcon.vue';
import SearchList from '../ui/SearchList.vue';
import SelectButton from '../ui/SelectButton.vue';
import StateGlyph from '../ui/StateGlyph.vue';

const props = defineProps<{
  modelValue: string[];
  /** Those that are chosen, with what to call them. */
  chosen: { id: string; name: string }[];
  /** Those to choose from. */
  tasks: { id: string; name: string; status: TaskStatus }[];
}>();
const emit = defineEmits<{ 'update:modelValue': [string[]] }>();
const open = defineModel<boolean>('open', { default: false });

const words = ref('');
const trigger = ref<ComponentPublicInstance | null>(null);
const button = computed(() => trigger.value?.$el as HTMLElement | undefined ?? null);
const text = computed(() => (props.chosen.length ? `Blocked by ${plural(props.chosen.length, 'task')}` : 'Blocked by'));

// Work that is under way first: that is what one waits for.
const ORDER = ['in_progress', 'committing', 'waiting', 'failed', 'backlog', 'done'];
interface Row { key: string; name: string; status?: TaskStatus }
const all = computed((): Row[] => {
  const listed = props.tasks.filter((t) => ORDER.includes(t.status)).map(({ id, name, status }) => ({ key: id, name, status }))
    .sort((a, b) => ORDER.indexOf(a.status) - ORDER.indexOf(b.status));
  // One that was deleted or cancelled since can still be taken away.
  const others = props.chosen.filter((c) => !listed.some((t) => t.key === c.id)).map(({ id, name }) => ({ key: id, name }));
  return [...others, ...listed];
});
const found = computed(() => {
  const wanted = words.value.toLowerCase().split(/\s+/).filter(Boolean);
  return all.value.filter((t) => wanted.every((w) => t.name.toLowerCase().includes(w)));
});

function toggle(id: string) {
  const rest = props.modelValue.filter((d) => d !== id);
  emit('update:modelValue', rest.length < props.modelValue.length ? rest : [...props.modelValue, id]);
}
</script>

<template>
  <SelectButton
    ref="trigger" inline icon="lock" :text="text" :usual="!chosen.length" :open="open" :title="chosen.map((c) => c.name).join(', ') || undefined"
    @click="open = !open" @keydown.down.prevent="open = true"
  />
  <SearchList v-model:open="open" v-model:words="words" :anchor="button" :items="found" :chosen="modelValue" label="Find a task" placeholder="Find a task" list-label="Tasks" @choose="toggle($event.key)">
    <template #row="{ item }">
      <AppIcon name="check" :size="14" :class="{ off: !modelValue.includes(item.key) }" />
      <StateGlyph v-if="item.status" :glyph="TASK_STATUS[item.status].glyph" :label="TASK_STATUS[item.status].label" :size="14" />
      <span class="dependency__name">{{ item.name }}</span>
    </template>
    <p v-if="!found.length" class="dependency__quiet dependency__none">{{ words ? 'No matching tasks.' : 'No other tasks.' }}</p>
  </SearchList>
</template>

<style scoped>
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
