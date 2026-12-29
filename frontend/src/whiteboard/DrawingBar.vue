<script setup lang="ts">
// The open drawing in the bar: its name, which leads to the others, whether it is saved, and
// what can be done with it. The chat button beside that gives it to an agent.
import { computed, ref } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { barIsTight } from '../ui/bar';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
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
}>();
const emit = defineEmits<{ open: [id: string]; create: []; file: [File]; renamed: []; save: []; delete: []; shapes: []; ask: [what: Request, selection: boolean] }>();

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
type Act = Request | `${Request} selection` | 'shapes' | 'rename' | 'save' | 'file' | 'delete';
const actions = computed<MenuItem<Act>[]>(() => [
  ...(barIsTight.value ? [{ id: 'shapes', label: 'Shapes', checked: props.shapes } as const] : []),
  ...REQUESTS.map(({ id, label, icon }, i) => ({
    id, label, icon, separated: !i, disabled: props.empty, hint: !i && props.empty ? 'Draw something first' : undefined,
  })),
  ...(props.selected ? REQUESTS.map(({ id, label, icon }) => ({ id: `${id} selection` as const, label: `${label} from selection`, icon })) : []),
  { id: 'rename', label: 'Rename', icon: 'edit', separated: true },
  { id: 'save', label: 'Download', icon: 'download', disabled: props.empty, hint: 'Excalidraw file' },
  { id: 'file', label: 'Open file…', icon: 'file' },
  { id: 'delete', label: 'Delete', icon: 'trash', danger: true, separated: true },
]);
function act(what: Act) {
  const request = REQUESTS.find((r) => what.startsWith(r.id));
  if (request) emit('ask', request.id, what !== request.id);
  else if (what === 'shapes') emit('shapes');
  else if (what === 'rename') renaming.value = true;
  else if (what === 'save') emit('save');
  else if (what === 'file') file.value?.click();
  else emit('delete');
}
function onFile() {
  const from = file.value?.files?.[0];
  if (from) emit('file', from);
  file.value!.value = ''; // so that the same file can be chosen again
}

</script>

<template>
  <InBar place="beside">
    <RenameField
      v-if="renaming" :name="drawing.name" label="Drawing name" failed="The drawing was not renamed."
      :rename="(to) => renameDrawing(drawing.id, to).then(() => emit('renamed'))" @done="renaming = false"
    />
    <AppMenu v-else :items="others" label="Drawings" align="start" button-class="btn quiet" @select="(id) => (id === NEW ? emit('create') : emit('open', id))">
      <span :title="drawing.name">{{ drawing.name }}</span><AppIcon name="chevron-down" :size="12" />
    </AppMenu>
    <span class="saved" :class="{ failed: state === 'failed' }" role="status" :title="savedAt ? dateTime(savedAt, now) : undefined">{{ saved }}</span>
  </InBar>
  <InBar place="tools">
    <button v-if="!barIsTight" type="button" class="btn quiet" :aria-pressed="shapes" :disabled="!state" @click="emit('shapes')"><AppIcon name="add" :size="14" /> Shapes</button>
    <BarMenu :items="actions" :label="`More for “${drawing.name}”`" :disabled="!state" @select="act" />
    <input ref="file" type="file" accept=".excalidraw,application/json" hidden @change="onFile">
  </InBar>
</template>

<style scoped>
.saved {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.saved.failed {
  flex: none;
  color: var(--err-ink);
}
</style>
