<script setup lang="ts">
// Above the canvas: the name of the drawing, which leads to the others, whether
// it is saved, and what can be done with it.
import { computed, ref } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import RenameField from '../ui/RenameField.vue';
import type { SaveState } from './drawing';
import { renameDrawing, type Drawing } from './drawings';
import { REQUESTS, type Request } from './requests';

const props = defineProps<{
  drawing: Drawing;
  drawings: Drawing[];
  /** '' while it is not open. */
  state: SaveState | '';
  /** When it was saved; 0 when nothing was drawn yet. */
  savedAt: number;
  empty: boolean;
  selected: number;
  shapes: boolean;
  asking: boolean;
}>();
const emit = defineEmits<{ open: [id: string]; create: []; file: [File]; renamed: []; save: []; delete: []; shapes: []; ask: [Request] }>();

const now = useNow();
const NEW = '';
const others = computed<MenuItem[]>(() => [
  { id: NEW, label: 'New drawing', icon: 'add' },
  ...props.drawings.map((d, i) => ({ id: d.id, label: d.name, checked: d.id === props.drawing.id, separated: i === 0 })),
]);

const saved = computed(() => {
  if (props.state === 'saving') return 'Saving…';
  if (props.state === 'failed') return 'Not saved';
  return props.state && props.savedAt ? `Saved ${ago(props.savedAt, now.value)}` : '';
});

const renaming = ref(false);
const file = ref<HTMLInputElement | null>(null);
type Act = 'rename' | 'save' | 'file' | 'delete';
const actions = computed<MenuItem<Act>[]>(() => [
  { id: 'rename', label: 'Rename', icon: 'edit' },
  { id: 'save', label: 'Download as a file', icon: 'download', disabled: props.empty, hint: 'Excalidraw opens it' },
  { id: 'file', label: 'Open a file…', icon: 'file', hint: 'As a new drawing' },
  { id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true },
]);
function act(what: Act) {
  if (what === 'rename') renaming.value = true;
  else if (what === 'save') emit('save');
  else if (what === 'file') file.value?.click();
  else emit('delete');
}
function onFile() {
  const from = file.value?.files?.[0];
  if (from) emit('file', from);
  file.value!.value = ''; // so that the same file can be chosen again
}

const requests = computed<MenuItem<Request>[]>(() => REQUESTS.map(({ id, label, icon }, i) => ({
  id, label, icon, disabled: props.empty, hint: i ? undefined : props.empty ? 'Draw something first' : props.selected ? 'About what is selected' : 'About the whole drawing',
})));
</script>

<template>
  <header class="bar">
    <RenameField
      v-if="renaming" :name="drawing.name" label="Name of the drawing" failed="The drawing was not renamed."
      :rename="(to) => renameDrawing(drawing.id, to).then(() => emit('renamed'))" @done="renaming = false"
    />
    <AppMenu v-else :items="others" label="Drawings" align="start" button-class="btn quiet bar__name" @select="(id) => (id === NEW ? emit('create') : emit('open', id))">
      <span :title="drawing.name">{{ drawing.name }}</span><AppIcon name="chevron-down" :size="12" />
    </AppMenu>
    <span class="bar__saved" :class="{ failed: state === 'failed' }" role="status" :title="savedAt ? dateTime(savedAt, now) : undefined">{{ saved }}</span>
    <span class="bar__space" />
    <button type="button" class="btn quiet" :aria-pressed="shapes" :disabled="!state" @click="emit('shapes')"><AppIcon name="add" /><span>Shapes</span></button>
    <AppMenu :items="requests" label="Ask an agent" button-class="btn quiet" :disabled="!state || asking" @select="(what) => emit('ask', what)">
      <AppIcon :name="asking ? 'spinner' : 'chat'" /><span>Ask an agent</span>
    </AppMenu>
    <AppMenu :items="actions" :label="`More for “${drawing.name}”`" :disabled="!state" @select="act" />
    <input ref="file" type="file" accept=".excalidraw,application/json" hidden @change="onFile">
  </header>
</template>

<style scoped>
.bar {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
  min-height: 40px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--rule);
  background: var(--bg);
}
.bar > :deep(button) {
  flex: none;
}
.bar > :deep(.bar__name) {
  flex: 0 1 auto;
  min-width: 0;
  color: var(--ink);
}
.bar :deep(.bar__name) > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar__saved {
  overflow: hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar__saved.failed {
  color: var(--err-ink);
}
.bar__space {
  flex: 1;
}
@media (max-width: 720px) {
  .bar {
    gap: 0;
    padding: 4px 6px;
  }
  .bar__saved:not(.failed) {
    display: none;
  }
}
</style>
