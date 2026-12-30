<script setup lang="ts">
// The open drawing in the bar: its name, which leads to the others, whether it is saved, and
// what an agent makes of it. The chat button beside that is for any other question.
import { computed, ref } from 'vue';
import { t } from '../i18n';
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

/** What the page does with the drawing, and not its bar. */
export type Act = 'shapes' | 'find' | 'background' | 'shortcuts' | 'picture' | 'download' | 'clear' | 'delete';

const props = defineProps<{
  drawing: Drawing;
  drawings: Drawing[];
  /** '' while it is not open. */
  state: SaveState | '';
  /** When it was saved; 0 when nothing was drawn yet. */
  savedAt: number;
  /** It was, since it was opened. */
  savedHere: boolean;
  empty: boolean;
  selected: number;
  shapes: boolean;
  /** Whether it has its tools; undefined where it always has them. */
  editing?: boolean;
}>();
const emit = defineEmits<{ open: [id: string]; create: []; file: [File]; renamed: []; act: [Act]; ask: [what: Request, selection: boolean]; edit: [boolean] }>();

const now = useNow();
const NEW = '';
const others = computed<MenuItem[]>(() => [
  { id: NEW, label: t('New'), icon: 'add' },
  ...props.drawings.map((d, i) => ({ id: d.id, label: d.name, checked: d.id === props.drawing.id, separated: i === 0 })),
]);

const saved = computed(() => {
  if (props.state === 'saving') return t('Saving…');
  if (props.state === 'failed') return t('Not saved');
  if (props.editing === false) return ''; // nothing is drawn by hand
  return props.state && props.savedHere ? t('Saved') : '';
});
const when = computed(() => (props.savedAt ? t('Saved {0}, {1}', ago(props.savedAt, now.value), dateTime(props.savedAt, now.value)) : undefined));

const renaming = ref(false);
const file = ref<HTMLInputElement | null>(null);
/** At the foot of a phone they are beside the field for the agent. */
const requestsInMenu = computed(() => barIsTight.value && props.editing !== false);
type Pick = Act | Request | `${Request} selection` | 'rename' | 'file';
const actions = computed<MenuItem<Pick>[]>(() => [
  { id: 'shapes', label: t('Shapes'), icon: 'layers', checked: props.shapes },
  { id: 'find', label: t('Find'), icon: 'search', disabled: props.empty },
  { id: 'background', label: t('Background'), icon: 'contrast' },
  ...(props.editing === undefined ? [{ id: 'shortcuts' as const, label: t('Shortcuts'), icon: 'keyboard' as const }] : []),
  ...(requestsInMenu.value ? REQUESTS.map(({ id, label, icon }, i) => ({ id, label, icon, separated: !i, disabled: props.empty })) : []),
  ...(props.selected ? REQUESTS.map(({ id, label, icon }, i) => ({ id: `${id} selection` as const, label: t('{0} from selection', label), icon, separated: !i && !requestsInMenu.value })) : []),
  { id: 'rename', label: t('Rename'), icon: 'edit', separated: true },
  { id: 'picture', label: t('Save picture'), icon: 'image', disabled: props.empty },
  { id: 'download', label: t('Download'), icon: 'download', disabled: props.empty, hint: t('Excalidraw file') },
  { id: 'file', label: t('Import…'), icon: 'file' },
  { id: 'clear', label: t('Clear', { as: 'drawing' }), icon: 'close', disabled: props.empty, separated: true },
  { id: 'delete', label: t('Delete'), icon: 'trash', danger: true },
]);
function pick(what: Pick) {
  const request = REQUESTS.find((r) => what.startsWith(r.id));
  if (request) emit('ask', request.id, what !== request.id);
  else if (what === 'rename') renaming.value = true;
  else if (what === 'file') file.value?.click();
  else emit('act', what as Act);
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
      <span class="drawing-name" :title="[drawing.name, when].filter(Boolean).join('\n')">{{ drawing.name }}</span><AppIcon name="chevron-down" :size="12" />
    </AppMenu>
    <span class="saved" :class="{ failed: state === 'failed' }" role="status" :title="when">{{ saved }}</span>
  </InBar>
  <InBar place="tools">
    <template v-if="!barIsTight">
      <button v-for="r in REQUESTS" :key="r.id" type="button" class="btn ghost" :title="r.tooltip" :disabled="!state || empty" @click="emit('ask', r.id, false)"><AppIcon :name="r.icon" :size="14" /> {{ r.label }}</button>
    </template>
    <button v-if="editing !== undefined" type="button" class="btn quiet" :disabled="!state" @click="emit('edit', !editing)">{{ editing ? t('Done', { as: 'drawing' }) : t('Edit') }}</button>
    <BarMenu :items="actions" :label="t('More for “{0}”', drawing.name)" :disabled="!state" @select="pick" />
    <input ref="file" type="file" accept=".excalidraw,application/json" hidden @change="onFile">
  </InBar>
</template>

<style scoped>
.drawing-name {
  overflow: hidden;
  line-height: 1.4;
  text-overflow: ellipsis;
}
.saved {
  flex: 0 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.saved.failed {
  flex: none;
  color: var(--err-ink);
}
</style>
