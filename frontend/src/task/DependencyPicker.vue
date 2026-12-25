<script setup lang="ts">
// The tasks that a task waits for: a chip for each, and a list of the board's
// tasks to choose from.
import { computed, ref, useId, watch } from 'vue';
import { TASK_STATUS } from '../lib/labels';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { isComposing } from '../ui/composing';
import { dependencies, taskName } from './dependencies';

const props = defineProps<{
  modelValue: string[];
  /** The task itself, which cannot wait for itself. */
  not?: string;
}>();
const emit = defineEmits<{ 'update:modelValue': [string[]] }>();

const tasks = useTaskStore();
watch(() => props.modelValue, (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* The chip shows the ID. */ });
}, { immediate: true });
const chosen = computed(() => dependencies({ depends_on: props.modelValue }, tasks.find));

const open = ref(false);
const words = ref('');
const at = ref(0);
const anchor = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const listId = useId();
const style = usePlace(anchor, panel, () => open.value, { matchWidth: true });
useLayer(panel, () => open.value, { modal: false, anchor, close: () => { open.value = false; }, initialFocus: () => field.value });

// Work that is under way first: that is what one waits for.
const ORDER = ['in_progress', 'committing', 'waiting', 'failed', 'backlog', 'done'];
const found = computed(() => {
  const wanted = words.value.toLowerCase().split(/\s+/).filter(Boolean);
  return tasks.tasks
    .filter((t) => t.id !== props.not && t.kind !== 'routine' && ORDER.includes(t.status))
    .map((t) => ({ id: t.id, name: taskName(t), status: t.status }))
    .filter((t) => wanted.every((w) => t.name.toLowerCase().includes(w)))
    .sort((a, b) => ORDER.indexOf(a.status) - ORDER.indexOf(b.status));
});
watch(found, () => { at.value = 0; });
watch(open, () => { words.value = ''; at.value = 0; });

function toggle(id: string | undefined) {
  if (!id) return;
  const rest = props.modelValue.filter((d) => d !== id);
  emit('update:modelValue', rest.length < props.modelValue.length ? rest : [...props.modelValue, id]);
}
function onKeydown(e: KeyboardEvent) {
  if (isComposing(e)) return;
  const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
  if (step && found.value.length) {
    at.value = (at.value + step + found.value.length) % found.value.length;
    document.getElementById(`${listId}-${at.value}`)?.scrollIntoView({ block: 'nearest' });
  } else if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey) {
    toggle(found.value[at.value]?.id);
  } else if (e.key === 'Tab') {
    open.value = false;
  } else return;
  e.preventDefault();
}
</script>

<template>
  <div ref="anchor" class="field chips-field">
    <span v-for="d in chosen" :key="d.id" class="chip" :title="d.name">
      <span class="chip__text">{{ d.name }}</span>
      <button type="button" class="chip__remove" :aria-label="`Do not wait for “${d.name}”`" @click="toggle(d.id)"><AppIcon name="close" :size="11" /></button>
    </span>
    <button type="button" class="dependency-add" aria-haspopup="listbox" :aria-expanded="open" @click="open = !open">
      <AppIcon name="add" :size="12" /> {{ chosen.length ? 'Another task' : 'Choose tasks' }}
    </button>
  </div>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="dependency-list" :style="style">
      <input
        ref="field" v-model="words" type="text" class="field" placeholder="Find a task" aria-label="Find a task to wait for" autocomplete="off"
        role="combobox" aria-expanded="true" :aria-controls="listId" :aria-activedescendant="found.length ? `${listId}-${at}` : undefined" @keydown="onKeydown"
      >
      <ul :id="listId" role="listbox" aria-multiselectable="true" aria-label="Tasks to wait for">
        <li
          v-for="(t, i) in found" :id="`${listId}-${i}`" :key="t.id" class="dependency-list__task" :class="{ at: i === at }"
          role="option" :aria-selected="modelValue.includes(t.id)" @pointermove="at = i" @click="toggle(t.id)"
        >
          <AppIcon name="check" :size="14" :class="{ off: !modelValue.includes(t.id) }" />
          <span class="dependency-list__name">{{ t.name }}</span>
          <span class="dependency-list__state">{{ TASK_STATUS[t.status].label }}</span>
        </li>
      </ul>
      <p v-if="!found.length" class="dependency-list__none">{{ words ? 'No task matches.' : 'There is no other task.' }}</p>
    </div>
  </Teleport>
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
.dependency-list {
  z-index: var(--z-layer);
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 260px;
  max-height: 300px;
  padding: 6px;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.dependency-list > ul {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
}
.dependency-list__task {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.dependency-list__task.at {
  background: var(--bg-active);
}
.off {
  visibility: hidden;
}
.dependency-list__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.dependency-list__state,
.dependency-list__none {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.dependency-list__none {
  margin: 0;
  padding: 6px 8px;
}
</style>
