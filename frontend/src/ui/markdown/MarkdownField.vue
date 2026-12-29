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
// has it only when it is asked for. A text that is a page of its own has everything above it,
// as its end can be far away.
//
// At the foot of a phone (AtFoot) it is one line while nobody writes: what can be added at its
// left, and at its right what speaks or sends. It grows with the text.
import { Transaction } from '@codemirror/state';
import { EditorView, type ViewUpdate } from '@codemirror/view';
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch, nextTick } from 'vue';
import { useMedia } from '../../lib/useSize';
import AppIcon from '../AppIcon.vue';
import AppMenu, { type MenuItem } from '../AppMenu.vue';
import { useDictationStore } from '../dictation';
import { useIsAtFoot } from '../foot';
import { usePlace } from '../place';
import { stateOf } from './editor';
import { setParts, type Part } from './parts';
import FormatBar from './FormatBar.vue';
import { formatsAt, toggle, type Format } from './formats';
import SpeakButton from './SpeakButton.vue';
import SuggestionList from './SuggestionList.vue';
import ToolsButton from './ToolsButton.vue';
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
  /** Only the text, as the value of a row. It has no frame and no tools; their keys work. */
  plain?: boolean;
  /** The text of a sheet (AppDialog paper): under it what belongs to it, and at the foot of the
      sheet one line with all that can be added, the tools, and what is in the slot. */
  sheet?: boolean;
  /** One line with what is in the slot beside it, for a field that is not in use. */
  line?: boolean;
  /** What else can be added, in one menu with the sources: in a sheet and at the foot of a phone. */
  adds?: MenuItem[];
  /** Without a frame: the text is what the window around it is for, and takes the room in it. */
  bare?: boolean;
  /** Entries of a list in the text that the screen draws itself, in the slot of that name. */
  parts?: Part[];
  /** The heading below which one stands whose entry is not in the text. */
  partsUnder?: string;
}>(), { placeholder: undefined, rows: 3, sources: () => [], adds: () => [], parts: () => [], partsUnder: '' });
const emit = defineEmits<{
  'update:modelValue': [string];
  /** Before the field uses the key. It does not when the default is prevented. */
  keydown: [KeyboardEvent];
  /** One of `adds`. */
  add: [string];
}>();
defineSlots<{
  default?: (props: { resting: boolean }) => unknown;
  /** What comes with the text, such as its files. */
  under?: () => unknown;
  /** At the foot of a phone, what stands in place of the microphone while nobody writes. */
  rest?: () => unknown;
  part?: (props: { id: string }) => unknown;
}>();

const box = ref<HTMLElement | null>(null);
const host = ref<HTMLElement | null>(null);
const suggestions = ref<InstanceType<typeof SuggestionList> | null>(null);
const list = computed(() => suggestions.value?.$el as HTMLElement | undefined ?? null);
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
const hosts = new Map<string, HTMLElement>();
function hostOf(id: string) {
  const host = hosts.get(id) ?? Object.assign(document.createElement('div'), { className: 'md-part' });
  hosts.set(id, host);
  return host;
}
const partsNow = () => ({ list: props.parts, heading: props.partsUnder, host: hostOf });
const fresh = (focused: boolean) => stateOf(props.modelValue, focused, {
  label: props.label, placeholder: props.placeholder, parts: partsNow(), onKeydown, onUpdate, onBlur: menu.close,
});

onMounted(() => {
  view = new EditorView({ state: fresh(false), parent: host.value! });
  formats.value = formatsAt(view.state);
});
// A page can take it away in the moment in which it comes, before there is an editor.
onBeforeUnmount(() => view?.destroy());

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
watch(() => props.parts, () => view.dispatch({ effects: setParts.of(partsNow()) }));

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
/** Without a frame: the window around the text is there for it. */
const isBare = computed(() => props.bare || props.sheet || props.plain);
/** Everything that can be added is in one menu. */
const oneMenu = computed(() => (atFoot.value || props.sheet) && more.value.length > 0);

// ---- at the foot of a phone ----
const atFoot = useIsAtFoot();
const focused = ref(false);
/** Until the focus is elsewhere for good: a menu or a list of the field gives it back. */
async function onFocusout(e: FocusEvent) {
  if (box.value?.contains(e.relatedTarget as Node | null)) return;
  await nextTick();
  if (!box.value?.querySelector('[aria-expanded="true"]')) focused.value = false;
}
/** In Safari a press on a button takes the focus from the text, and the button would be gone before the finger is up. */
function keepWriting(e: MouseEvent) {
  if (atFoot.value && focused.value && (e.target as Element).closest('button')) e.preventDefault();
}
// A window that is there for the text does not become smaller while something else in it is used.
const resting = computed(() => atFoot.value && !isBare.value && !focused.value && !props.modelValue && !speaker.value?.busy);
const FORMATTING = 'formatting…';
/** What goes into the text comes first, and what else belongs to it is a group of its own. */
const more = computed<MenuItem[]>(() => {
  const { adds, sources, sheet } = props;
  const own = adds.findIndex((item) => item.separated);
  const at = own < 0 ? adds.length : own;
  const intoText: MenuItem[] = sources.map((s) => ({ id: s.sign, label: s.name, icon: s.icon }));
  if (sheet) intoText.push({ id: FORMATTING, label: 'Formatting', icon: 'text-style' });
  return [...adds.slice(0, at), ...intoText, ...adds.slice(at)];
});
function add(id: string) {
  const source = props.sources.find((s) => s.sign === id);
  if (id === FORMATTING) showTools();
  else if (source) type(source);
  else emit('add', id);
}

const asked = ref(false);
// On a phone the text has the room, until somebody wants the tools.
const onPhone = useMedia('(max-width: 768px)');
const kept = props.sheet ? QUIET : TOOLS;
const chosen = choices[kept];
const wanted = computed(() => (chosen.value ? chosen.value !== 'off' : !props.sheet && !onPhone.value));
// Whoever is speaking has to see it, and how to stop.
const oneLine = computed(() => props.line && !atFoot.value && !speaker.value?.busy);
/** A text that is a page of its own. */
const onTop = computed(() => props.bare && !props.sheet && !atFoot.value);
const isSmall = computed(() => props.small && !atFoot.value);
/** On a phone the tools take the place of what is in the line of a sheet, so they are there only while somebody uses them. */
const askedFor = computed(() => isSmall.value || (props.sheet && onPhone.value));
const tools = computed(() => !props.plain && !oneLine.value && !resting.value && (askedFor.value ? asked.value : wanted.value));
function showTools() {
  if (askedFor.value) {
    asked.value = !asked.value;
    return;
  }
  chosen.value = wanted.value ? 'off' : 'on';
  setStored(kept, chosen.value);
}

defineExpose({ focus: () => view.focus(), element: () => view.contentDOM });
</script>

<template>
  <div
    ref="box" class="prompt-box md-field"
    :class="{ 'md-field--small': isSmall, 'md-field--line': oneLine, 'md-field--bare': isBare && !atFoot, 'md-field--sheet': sheet, 'md-field--plain': plain, 'md-field--tools': sheet && tools, 'md-field--foot': atFoot, 'md-field--tall': isBare && atFoot, 'md-field--writing': atFoot && !resting, 'md-field--resting': resting }"
    @keydown.esc.capture="giveUpSpeaking" @focusout="onFocusout" @mousedown="keepWriting"
  >
    <div v-if="onTop" class="md-field__top">
      <FormatBar v-if="tools" :on="formats" @use="use" />
      <SpeakButton v-if="dictation.listen" ref="speaker" @text="say" />
      <ToolsButton :on="tools" @press="showTools" />
    </div>
    <FormatBar v-else-if="tools && !sheet" class="md-field__tools" :on="formats" @use="use" />
    <AppMenu v-if="oneMenu && !sheet" :items="more" label="Add" icon="add" align="start" button-class="icon-btn md-field__add" @select="add" />
    <div ref="host" class="md-field__text" :class="{ 'sheet-box': sheet }" :style="{ '--rows': rows }" @focusin="focused = true" />
    <div class="md-field__under"><slot name="under" /></div>
    <div v-if="!plain && (!onTop || sources.length || $slots.default)" :class="sheet ? 'sheet-bar' : 'prompt-box__bar'">
      <template v-if="!oneLine">
        <AppMenu v-if="oneMenu && sheet" :items="more" label="Add option" icon="add" align="start" button-class="icon-btn md-field__add" @select="add" />
        <ToolsButton v-if="!resting && !onTop && (!sheet || tools)" class="md-field__format" :on="tools" @press="showTools" />
        <FormatBar v-if="tools && sheet" class="md-field__inline" :on="formats" @use="use" />
        <template v-if="!oneMenu"><button v-for="source in sources" :key="source.sign" type="button" class="icon-btn sm" :aria-label="source.name" :title="`${source.name} (${source.sign})`" @mousedown.prevent @click="type(source)"><AppIcon :name="source.icon" :size="15" /></button></template>
        <slot v-if="resting && $slots.rest" name="rest" />
        <span v-else-if="dictation.listen && !onTop" :class="{ 'md-field__speak': !sheet }"><SpeakButton ref="speaker" @text="say" /></span>
      </template>
      <span v-if="sheet" class="sheet-bar__room" />
      <slot :resting="resting" />
    </div>
    <Teleport v-for="p in parts" :key="p.id" :to="hostOf(p.id)"><slot name="part" :id="p.id" /></Teleport>
    <Teleport to="body">
      <SuggestionList v-if="open" :id="listId" ref="suggestions" v-model:at="activeIndex" :items="items" :error="error" :style="place" @choose="menu.choose" />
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
.md-field__top {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
  min-height: 30px;
  margin-inline: -5px;
}
.md-field__top > :deep(.format-bar) {
  flex: 1;
  min-width: 0;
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
  font-size: var(--md-size, var(--fs-base));
}
.md-field__text :deep(.cm-editor .cm-placeholder) {
  color: var(--ink-3);
}
.md-field--small .md-field__text :deep(.cm-editor .cm-content) {
  min-height: calc(var(--rows) * 1.5em + 14px);
  padding: 8px 0 6px;
}
.md-field__under {
  display: contents;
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
.md-field--plain > .md-field__text :deep(.cm-editor .cm-content) {
  min-height: 0;
  padding: calc((var(--h-control) - 1.5em) / 2) 0;
}
/* The text of a sheet has the room that nothing else takes, and the line at the foot is where the sheet ends. */
.md-field--sheet > .md-field__text {
  flex: 1 0 auto;
}
.md-field--sheet > .md-field__text :deep(.cm-editor .cm-content) {
  padding: 10px 0;
}
.md-field__inline {
  flex: none;
}
/* A phone enlarges the page for smaller type when the field gets the focus. */
@media (max-width: 720px) {
  .md-field {
    --md-size: max(16px, var(--fs-base));
  }
  /* The window scrolls: a text that scrolls inside it would leave room unused below. */
  .md-field--bare {
    --md-max: none;
  }
  /* The tools of the text take the line, but for the button that sends. */
  .md-field--tools > .sheet-bar > :not(.md-field__format, .md-field__inline, .sheet-bar__room, .btn) {
    display: none;
  }
}
</style>
<style scoped src="./foot-field.css"></style>
