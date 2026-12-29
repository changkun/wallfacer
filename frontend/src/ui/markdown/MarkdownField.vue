<script lang="ts">
import { ref as shared } from 'vue';
import { getStored, setStored } from '../../lib/storage';

// One choice for every large field of the console, and one for those that begin without tools.
const TOOLS = 'wallfacer-text-tools';
const QUIET = `${TOOLS}-quiet`;
const choices = { [TOOLS]: shared(getStored(TOOLS)), [QUIET]: shared(getStored(QUIET)) };
</script>

<script setup lang="ts">
// A field for Markdown. It looks as it reads while it is written, and what it holds
// is the text as typed. The row of tools above it can be put away, and a small field
// has it only when it is asked for.
import { Transaction } from '@codemirror/state';
import { EditorView, type ViewUpdate } from '@codemirror/view';
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch, nextTick } from 'vue';
import { useMedia } from '../../lib/useSize';
import AppIcon from '../AppIcon.vue';
import { useDictationStore } from '../dictation';
import { usePlace } from '../place';
import { stateOf } from './editor';
import FormatBar from './FormatBar.vue';
import { formatsAt, toggle, type Format } from './formats';
import SpeakButton from './SpeakButton.vue';
import { useSuggestions, type Source } from './useSuggestions';

const props = withDefaults(defineProps<{
  modelValue: string;
  label: string;
  placeholder?: string;
  /** How many lines it shows at least. It grows with the text. */
  rows?: number;
  /** What a word can become while it is typed, such as a file after "@". */
  sources?: Source[];
  /** One field of several, or a short text: smaller type and a plain frame. */
  small?: boolean;
  /** A large field whose tools are there only once somebody wants them. */
  quiet?: boolean;
  /** One line with what is in the slot beside it, for a field that is not in use. */
  line?: boolean;
  /** Without a frame: the text is what the window around it is for, and takes the room in it. */
  bare?: boolean;
}>(), { placeholder: undefined, rows: 3, sources: () => [] });
const emit = defineEmits<{
  'update:modelValue': [string];
  /** Before the field uses the key. It does not when the default is prevented. */
  keydown: [KeyboardEvent];
}>();

const box = ref<HTMLElement | null>(null);
const host = ref<HTMLElement | null>(null);
const list = ref<HTMLElement | null>(null);
const speaker = ref<InstanceType<typeof SpeakButton> | null>(null);
const dictation = useDictationStore();
const listId = useId();
const formats = shallowRef<Format[]>([]);
let view: EditorView;

const textOf = () => view.state.sliceDoc();

const menu = useSuggestions(() => props.sources, (from, to, { insert, select }) => {
  const anchor = from + (select ? insert.indexOf(select) : insert.length);
  view.dispatch({ changes: { from, to, insert }, selection: { anchor, head: anchor + (select?.length ?? 0) }, scrollIntoView: true, userEvent: 'input.complete' });
  view.focus();
});
const { open, items, activeIndex, error } = menu;
const place = usePlace(box, list, () => open.value, { matchWidth: true, maxHeight: 260 });
watch(activeIndex, async (i) => {
  await nextTick();
  list.value?.children[i]?.scrollIntoView({ block: 'nearest' });
});
watch(open, (now) => {
  if (now) view.contentDOM.setAttribute('aria-controls', listId);
  else view.contentDOM.removeAttribute('aria-controls');
}, { flush: 'post' });

function onUpdate(update: ViewUpdate) {
  if (update.docChanged) emit('update:modelValue', textOf());
  if (update.docChanged || (update.selectionSet && open.value)) void menu.look(textOf(), update.state.selection.main.head);
  if (update.docChanged || update.selectionSet) formats.value = formatsAt(update.state);
}
function onKeydown(e: KeyboardEvent): boolean {
  if (menu.onKeydown(e)) return true;
  emit('keydown', e);
  return e.defaultPrevented;
}
const fresh = (focused: boolean) => stateOf(props.modelValue, focused, {
  label: props.label, placeholder: props.placeholder, onKeydown, onUpdate, onBlur: menu.close,
});

onMounted(() => {
  view = new EditorView({ state: fresh(false), parent: host.value! });
  formats.value = formatsAt(view.state);
});
onBeforeUnmount(() => view.destroy());

/** Another text takes the place of this one, so that Undo does not bring this one back. */
function begin() {
  menu.close();
  view.setState(fresh(view.hasFocus));
  formats.value = formatsAt(view.state);
}
/** Text that comes in front of what somebody writes at this moment leaves the cursor in their words. */
function putBefore(before: string) {
  view.dispatch({ changes: { from: 0, insert: before }, annotations: Transaction.addToHistory.of(false) });
}
watch(() => props.modelValue, (to) => {
  const now = textOf();
  if (to === now) return;
  if (now && view.hasFocus && to.endsWith(now)) putBefore(to.slice(0, -now.length));
  else begin();
});
watch(() => [props.label, props.placeholder], begin);

function use(format: Format) {
  toggle(format)(view);
  view.focus();
}
/** Puts the sign of a source at the cursor, as if it were typed. */
function type({ sign, first }: Source) {
  const at = first ? 0 : view.state.selection.main.head;
  const insert = at > 0 && !/\s/.test(view.state.sliceDoc(at - 1, at)) ? ` ${sign}` : sign;
  view.focus();
  view.dispatch({ changes: { from: at, insert }, selection: { anchor: at + insert.length }, scrollIntoView: true, userEvent: 'input.type' });
}
/** Puts what somebody said at the cursor, as words of its own. */
function say(words: string) {
  const { from, to } = view.state.selection.main;
  const beside = (at: number, side: -1 | 1) => view.state.sliceDoc(Math.min(at, at + side), Math.max(at, at + side));
  const insert = `${/\S/.test(beside(from, -1)) ? ' ' : ''}${words}${/\w/.test(beside(to, 1)) ? ' ' : ''}`;
  view.dispatch({ changes: { from, to, insert }, selection: { anchor: from + insert.length }, scrollIntoView: true, userEvent: 'input.dictate' });
  view.focus();
}
/** Before the text or what is around the field uses the key. */
function giveUpSpeaking(e: KeyboardEvent) {
  if (!speaker.value?.giveUp()) return;
  e.preventDefault();
  e.stopPropagation();
}
const asked = ref(false);
// On a phone the text has the room, until somebody wants the tools.
const onPhone = useMedia('(max-width: 768px)');
const kept = props.quiet ? QUIET : TOOLS;
const chosen = choices[kept];
const wanted = computed(() => (chosen.value ? chosen.value !== 'off' : !props.quiet && !onPhone.value));
// Whoever is speaking has to see it, and how to stop.
const oneLine = computed(() => props.line && !speaker.value?.busy);
const tools = computed(() => !oneLine.value && (props.small ? asked.value : wanted.value));
function showTools() {
  if (props.small) {
    asked.value = !asked.value;
    return;
  }
  chosen.value = wanted.value ? 'off' : 'on';
  setStored(kept, chosen.value);
}

defineExpose({ focus: () => view.focus(), element: () => view.contentDOM });
</script>

<template>
  <div ref="box" class="prompt-box md-field" :class="{ 'md-field--small': small, 'md-field--line': oneLine, 'md-field--bare': bare }" @keydown.esc.capture="giveUpSpeaking">
    <FormatBar v-if="tools" class="md-field__tools" :on="formats" @use="use" />
    <div ref="host" class="md-field__text" :style="{ '--rows': rows }" />
    <slot name="under" />
    <div class="prompt-box__bar">
      <template v-if="!oneLine">
        <button type="button" class="icon-btn sm" :class="{ on: tools }" aria-label="Formatting" :aria-pressed="tools" :title="tools ? 'Hide formatting' : 'Show formatting'" @mousedown.prevent @click="showTools"><AppIcon name="text-style" :size="16" /></button>
        <button v-for="source in sources" :key="source.sign" type="button" class="icon-btn sm" :aria-label="source.name" :title="`${source.name} (${source.sign})`" @mousedown.prevent @click="type(source)"><AppIcon :name="source.icon" :size="15" /></button>
        <SpeakButton v-if="dictation.listen" ref="speaker" @text="say" />
      </template>
      <slot />
    </div>
    <Teleport to="body">
      <ul v-if="open" :id="listId" ref="list" class="suggestions" role="listbox" aria-label="Suggestions" :style="place">
        <li v-if="error" class="suggestions__error" role="alert">{{ error }}</li>
        <template v-else>
          <li
            v-for="(item, i) in items" :key="item.insert" role="option" :class="{ at: i === activeIndex }"
            :aria-selected="i === activeIndex" @mousedown.prevent="menu.choose(item)" @pointermove="activeIndex = i"
          ><b>{{ item.label }}</b> <span>{{ item.hint }}</span></li>
        </template>
      </ul>
    </Teleport>
  </div>
</template>

<style scoped>
.md-field {
  --md-side: 16px;
  font-family: var(--font-sans);
}
.md-field--small {
  --md-size: var(--fs-base);
  --md-side: 12px;
  border-radius: var(--r-lg);
  box-shadow: none;
}
.md-field__tools {
  padding: 8px 8px 0;
}
.md-field--small > .md-field__tools {
  padding: 5px 5px 0;
}
.md-field__text {
  min-width: 0;
  cursor: text;
}
.md-field__text :deep(.cm-editor) {
  max-height: var(--md-max, 40vh);
  outline: none;
}
.md-field__text :deep(.cm-editor .cm-scroller) {
  overflow: auto;
  overscroll-behavior-y: contain;
  font-family: inherit;
  line-height: 1.5;
}
.md-field__text :deep(.cm-editor .cm-content) {
  min-width: 0;
  min-height: calc(var(--rows) * 1.5em + 20px);
  padding: 12px 0 8px;
  color: var(--ink);
  caret-color: var(--ink);
  font-size: var(--md-size, var(--fs-md));
}
.md-field__text :deep(.cm-editor .cm-placeholder) {
  color: var(--ink-4);
}
.md-field--small .md-field__text :deep(.cm-editor .cm-content) {
  min-height: calc(var(--rows) * 1.5em + 14px);
  padding: 8px 0 6px;
}
.md-field--small > .prompt-box__bar {
  padding: 0 5px 5px;
}
.md-field--line {
  flex-direction: row;
  align-items: center;
}
.md-field--line > .md-field__text {
  flex: 1;
}
.md-field--line > .md-field__text :deep(.cm-editor .cm-content) {
  min-height: 0;
  padding: 9px 0;
}
.md-field--line > .prompt-box__bar {
  padding: 0 6px 0 0;
}
/* The text and the marks of the tools begin where everything else in the window does. */
.md-field--bare {
  --md-side: 0px;
  flex: 1;
  border: none;
  border-radius: 0;
  background: none;
  box-shadow: none;
}
.md-field--bare > .md-field__tools {
  padding: 0;
  margin-left: -5px;
}
.md-field--bare > .prompt-box__bar {
  padding: 0;
  margin-left: -4px;
}
.md-field--bare > .md-field__text {
  flex: 1;
  display: flex;
}
.md-field--bare > .md-field__text :deep(.cm-editor) {
  flex: 1;
  min-width: 0;
}
.md-field--bare > .md-field__text :deep(.cm-editor .cm-content) {
  padding-top: 4px;
}
/* A phone enlarges the page for smaller type when the field gets the focus. */
@media (max-width: 720px) {
  .md-field {
    --md-size: 16px;
  }
  /* The window scrolls: a text that scrolls inside it would leave room unused below. */
  .md-field--bare {
    --md-max: none;
  }
}
.suggestions {
  z-index: var(--z-layer);
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.suggestions > li {
  display: flex;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.suggestions > li.at {
  background: var(--bg-sunk);
}
.suggestions b {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions span {
  min-width: 0;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.suggestions > .suggestions__error {
  color: var(--err-ink);
  cursor: default;
}
</style>
