<script setup lang="ts">
// A field for Markdown that takes files as well: dropped on it, pasted into it or
// chosen. The server has each of them as soon as it is listed; what they go with is
// sent later, with their IDs.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { AttachedFile } from '../api/types';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { useIsAtFoot } from '../ui/foot';
import FileList, { type ListedFile } from '../ui/FileList.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import type { Source } from '../ui/markdown/useSuggestions';
import { dropped, fitting, keepFile, pasted, unsent } from './files';

const text = defineModel<string>({ required: true });
const files = defineModel<AttachedFile[]>('files', { required: true });
const props = withDefaults(defineProps<{
  label: string;
  placeholder?: string;
  rows?: number;
  sources?: Source[];
  /** One line with what is in the slot beside it, for a field that is not in use. Files can be dropped on it all the same. */
  line?: boolean;
  /** Its tools for the text are there only once somebody wants them. */
  quiet?: boolean;
  /** Without a frame, as the content of its window. */
  bare?: boolean;
  /** What can be attached beside files. */
  more?: MenuItem[];
  /** What the text is for. A file that arrives after this has changed stays away from the new one. */
  of?: string;
  /** Where a file is that is not only waiting to be sent. */
  at?: (file: AttachedFile) => ListedFile;
  /** Hands a file to the server. */
  keep?: (file: File) => Promise<AttachedFile>;
}>(), { placeholder: undefined, rows: 3, sources: () => [], more: () => [], of: '', at: unsent, keep: (file: File) => keepFile(file) });
const emit = defineEmits<{ keydown: [KeyboardEvent]; /** One of `more`. */ attach: [string] }>();

const field = ref<InstanceType<typeof MarkdownField> | null>(null);
const chooser = ref<HTMLInputElement | null>(null);
const over = ref(false);
const refused = ref('');

// One after the other, because a browser opens few connections to a server.
const coming = ref<{ file: File; of: string }[]>([]);
const adding = useAction(async () => {
  const failures: unknown[] = [];
  while (coming.value.length) {
    const { file, of } = coming.value[0];
    try {
      const kept = await props.keep(file);
      if (of === props.of) files.value = [...files.value, kept];
    } catch (e) {
      failures.push(e);
    }
    coming.value = coming.value.slice(1);
  }
  if (failures.length) throw failures[0];
}, { failed: 'A file was not added.', inline: true });

function add(chosen: File[], folder = false) {
  const { fit, problem } = fitting(chosen, files.value.length + coming.value.length);
  refused.value = [folder && 'A folder cannot be added. Add the files in it.', problem].filter(Boolean).join(' ');
  if (!fit.length) return;
  coming.value = [...coming.value, ...fit.map((file) => ({ file, of: props.of }))];
  void adding.run(); // while it runs, it takes these too
}
function remove(id: string) {
  files.value = files.value.filter((f) => f.id !== id);
  forget();
}
function forget() {
  refused.value = '';
  adding.clearError();
}
watch(() => props.of, forget);

// There the field has one button for all that can be added.
const atFoot = useIsAtFoot();
const FILES = 'files';
const kinds = computed<MenuItem[]>(() => [{ id: FILES, label: 'Files…', icon: 'folder' }, ...props.more]);
function attach(what: string) {
  if (what === FILES) chooser.value?.click();
  else emit('attach', what);
}

function onChosen() {
  const input = chooser.value!;
  add([...input.files ?? []]);
  input.value = ''; // the same file can be chosen again
  field.value?.focus();
}
// All of these see the event before the text does, which would take in what is written in a file.
const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files');
function onDragOver(e: DragEvent) {
  if (!hasFiles(e)) return;
  e.preventDefault();
  over.value = true;
}
function onDragLeave(e: DragEvent) {
  if (!(e.currentTarget as Element).contains(e.relatedTarget as Node | null)) over.value = false;
}
function onDrop(e: DragEvent) {
  if (!hasFiles(e)) return;
  e.preventDefault();
  e.stopPropagation();
  over.value = false;
  const { files: chosen, folder } = dropped(e.dataTransfer);
  add(chosen, folder);
  field.value?.focus();
}
function onPaste(e: ClipboardEvent) {
  const chosen = pasted(e.clipboardData);
  if (!chosen.length) return;
  e.preventDefault();
  e.stopPropagation();
  add(chosen);
}

// A browser opens a file that misses the field in place of the console.
function keepPage(e: DragEvent) {
  if (!hasFiles(e) || e.defaultPrevented) return;
  e.preventDefault();
  if (e.type === 'dragover') e.dataTransfer!.dropEffect = 'none';
}
onMounted(() => { for (const type of ['dragover', 'drop'] as const) window.addEventListener(type, keepPage); });
onBeforeUnmount(() => { for (const type of ['dragover', 'drop'] as const) window.removeEventListener(type, keepPage); });

defineExpose({
  focus: () => field.value?.focus(),
  element: () => field.value?.element(),
  /** Why the text cannot be sent yet, or ''. */
  problem: computed(() => (coming.value.length ? 'A file is still uploading.' : '')),
});
</script>

<template>
  <div class="files-field" :class="{ 'files-field--over': over, 'files-field--bare': bare }" @dragover.capture="onDragOver" @dragleave="onDragLeave" @drop.capture="onDrop" @paste.capture="onPaste">
    <MarkdownField ref="field" v-model="text" :label="label" :placeholder="placeholder" :rows="rows" :sources="sources" :line="line" :quiet="quiet" :bare="bare" :adds="kinds" @add="attach" @keydown="emit('keydown', $event)">
      <template #under>
        <slot name="with" />
        <FileList class="files-field__list" label="Files to attach" removable :files="files.map(at)" :coming="coming.map((c) => c.file.name)" @remove="remove" />
      </template>
      <template #default="{ resting }">
        <AppMenu v-if="more.length && !line && !atFoot" :items="kinds" label="Attach" icon="attach" align="start" button-class="icon-btn sm" @select="attach" />
        <button v-else-if="!line && !atFoot" type="button" class="icon-btn sm" aria-label="Attach files" title="Attach files. You can also drop or paste them." @mousedown.prevent @click="chooser?.click()"><AppIcon name="attach" :size="15" /></button>
        <input ref="chooser" type="file" multiple hidden aria-label="Files to add" @change="onChosen">
        <slot :resting="resting" />
      </template>
    </MarkdownField>
    <p v-if="refused || adding.error.value" class="files-field__error" role="alert">{{ refused || adding.error.value }}</p>
  </div>
</template>

<style scoped>
.files-field {
  min-width: 0;
}
.files-field--over > :deep(.prompt-box) {
  outline: 1px dashed var(--ink-3);
  outline-offset: -5px;
}
.files-field__list {
  max-height: 116px;
  padding: 2px 12px 10px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.files-field--bare {
  flex: 1;
  display: flex;
  flex-direction: column;
}
.files-field--bare.files-field--over > :deep(.prompt-box) {
  outline-offset: 6px;
}
.files-field--bare .files-field__list {
  padding: 2px 0 10px;
}
.files-field__error {
  margin: 6px 0 0;
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
