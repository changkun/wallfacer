<script lang="ts">
import { ref as shared } from 'vue';
import { getStored, setStored } from '../../lib/storage';

// One choice for the texts that are a page of their own, and one for the fields, which begin without tools.
const TOOLS = 'wallfacer-text-tools';
const QUIET = `${TOOLS}-quiet`;
const choices = { [TOOLS]: shared(getStored(TOOLS)), [QUIET]: shared(getStored(QUIET)) };
</script>

<script setup lang="ts">
// A field for Markdown. It looks as it reads while it is written, and what it holds
// is the text as typed.
//
// It has one shape wherever somebody writes to somebody: a line with one button for all that can
// be added at its left, and at its right what speaks, a value that goes with the text, and what
// sends. It grows with the text. In a
// narrow place, such as the foot of a phone (AtFoot), the text takes the whole width while
// somebody writes, and the buttons are below it. The tools for the text come when it is selected,
// and stay once they are asked for. A text that is a page of its own has everything above it, as
// its end can be far away.
import { t } from '../../i18n';
import { Transaction } from '@codemirror/state';
import { EditorView, type ViewUpdate } from '@codemirror/view';
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, useId, watch } from 'vue';
import { useMedia, useSize } from '../../lib/useSize';
import AppIcon from '../AppIcon.vue';
import AppMenu, { type MenuItem } from '../AppMenu.vue';
import { useDictationStore } from '../dictation';
import { useIsAtFoot } from '../foot';
import { usePlace } from '../place';
import { useUsed } from '../used';
import { stateOf } from './editor';
import { setParts, type Part } from './parts';
import { writeAt } from './pressed';
import FormatBar from './FormatBar.vue';
import { formatsAt, toggle, type Format } from './formats';
import { selectedIn, type Selected } from './selected';
import SelectionTools from './SelectionTools.vue';
import SpeakButton from './SpeakButton.vue';
import SuggestionList from './SuggestionList.vue';
import ToolsButton from './ToolsButton.vue';
import { useSuggestions, type Source } from './useSuggestions';

const props = withDefaults(defineProps<{
  modelValue: string;
  label: string;
  placeholder?: string;
  /** How many lines it shows at least. It grows with the text. With more than one, the buttons are below it. */
  rows?: number;
  /** Its buttons are below the text from the beginning, but at the foot of a phone. */
  roomy?: boolean;
  /** So much stands beside what sends that a narrow field has no room for "@", which is in the menu then. */
  crowded?: boolean;
  /** What a word can become while it is typed, such as a file after "@". */
  sources?: Source[];
  /** One field of several in a form: as low as those. */
  small?: boolean;
  /** The value of a row in a form, without a frame and without tools. */
  plain?: boolean;
  /** Something that belongs to it and stands outside of it is used. */
  used?: boolean;
  /** What else can be added, in one menu with the sources. */
  adds?: MenuItem[];
  /** The text is what the page or the window around it is for, and takes the room in it. Its tools are above it. */
  bare?: boolean;
  /** Entries of a list in the text that the screen draws itself, in the slot of that name. */
  parts?: Part[];
  /** The heading below which one stands whose entry is not in the text. */
  partsUnder?: string;
}>(), { placeholder: undefined, rows: 1, sources: () => [], adds: () => [], parts: () => [], partsUnder: '' });
const emit = defineEmits<{
  'update:modelValue': [string];
  /** Before the field uses the key. It does not when the default is prevented. */
  keydown: [KeyboardEvent];
  /** One of `adds`. */
  add: [string];
}>();
const slots = defineSlots<{
  default?: (props: { resting: boolean }) => unknown;
  /** A value that goes with the text, such as the model, at the left of what sends it. At the foot of a phone it is there while somebody writes. */
  beside?: () => unknown;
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
const size = useSize(box);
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
  if (update.docChanged || update.selectionSet) {
    formats.value = formatsAt(update.state);
    selected.value = selectedIn(update.view);
  }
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
// ---- its shape ----
const atFoot = useIsAtFoot();
const { used: focused, onFocusout } = useUsed(() => [box.value, over.value?.$el as HTMLElement | undefined]);
/** In Safari a press on a button takes the focus from the text, and the button would be gone before the finger is up. */
function keepWriting(e: MouseEvent) {
  if (atFoot.value && focused.value && (e.target as Element).closest('button')) e.preventDefault();
}
function onPressed(e: MouseEvent) {
  keepWriting(e);
  writeAt(view, e);
}
// A window that is there for the text does not become smaller while something else in it is used.
const inUse = computed(() => props.bare || focused.value || props.used || !!props.modelValue || !!speaker.value?.busy);
const resting = computed(() => atFoot.value && !inUse.value);
/** Beside the buttons a text would have less than this left for its lines. */
const NARROW = 440;
const isNarrow = computed(() => atFoot.value || (size.width > 0 && size.width < NARROW));
// A value beside what sends takes the room of the text also while nobody writes. Only a phone leaves it out then.
const stacked = computed(() => (isNarrow.value && (inUse.value || (!!slots.beside && !atFoot.value))) || ((props.rows > 1 || props.roomy) && !atFoot.value));
/** A text that is a page of its own. */
const onTop = computed(() => props.bare && !atFoot.value);
const isSmall = computed(() => props.small && !atFoot.value);

const FORMATTING = 'formatting';
/** With a line of their own the buttons have room for what is used while writing, and that is not in the menu then. */
const mention = computed(() => (stacked.value && !(props.crowded && isNarrow.value) ? props.sources.find((s) => s.sign === '@') : undefined));
const toText = computed<MenuItem[]>(() => [
  ...props.sources.filter((s) => s !== mention.value).map((s) => ({ id: s.sign, label: s.name, icon: s.icon })),
  ...(onTop.value || stacked.value ? [] : [{ id: FORMATTING, label: t('Formatting'), icon: 'text-style' as const, checked: tools.value || undefined, separated: true }]),
]);
/** What goes into the text comes before what is set beside it, which begins with a line. */
const more = computed<MenuItem[]>(() => {
  const beside = props.adds.findIndex((add) => add.separated);
  const intoText = beside < 0 ? props.adds : props.adds.slice(0, beside);
  return [...intoText, ...toText.value, ...props.adds.slice(intoText.length)];
});
function add(id: string) {
  const source = props.sources.find((s) => s.sign === id);
  if (source) type(source);
  else if (id === FORMATTING) showTools();
  else emit('add', id);
}

// ---- the tools for the text ----
const asked = ref(false);
// On a phone the text has the room, until somebody wants the tools.
const onPhone = useMedia('(max-width: 768px)');
const kept = props.bare ? TOOLS : QUIET;
const chosen = choices[kept];
const wanted = computed(() => (chosen.value ? chosen.value !== 'off' : onTop.value && !onPhone.value));
const selected = shallowRef<Selected | null>(null);
/** The pointer is still choosing what is selected. */
const choosing = ref(false);
function onPress() {
  choosing.value = true;
  window.addEventListener('pointerup', () => { choosing.value = false; }, { once: true });
}
const selecting = computed(() => !!selected.value && focused.value && !choosing.value);
/** At the foot of a phone the field grows upwards and leaves the text where it is, and the system has its own menu over what is selected. */
const tools = computed(() => !resting.value && !props.plain && ((isSmall.value ? asked.value : wanted.value) || (atFoot.value && selecting.value)));
const over = ref<InstanceType<typeof SelectionTools> | null>(null);
function showTools() {
  if (isSmall.value) {
    asked.value = !asked.value;
    return;
  }
  chosen.value = wanted.value ? 'off' : 'on';
  setStored(kept, chosen.value);
  if (!onTop.value) view.focus();
}

defineExpose({
  focus: () => view.focus(),
  element: () => view.contentDOM,
});
</script>

<template>
  <div
    ref="box" class="prompt-box md-field"
    :class="{ 'md-field--small': isSmall, 'md-field--bare': (bare && !atFoot) || plain, 'md-field--plain': plain, 'md-field--tall': bare && atFoot, 'md-field--stacked': stacked, 'md-field--writing': atFoot && !resting, 'md-field--resting': resting }"
    @keydown.esc.capture="giveUpSpeaking" @focusout="onFocusout" @mousedown="onPressed"
  >
    <div v-if="onTop" class="md-field__top">
      <FormatBar v-if="tools" :on="formats" @use="use" />
      <SpeakButton v-if="dictation.listen" ref="speaker" @text="say" />
      <ToolsButton :on="tools" @press="showTools" />
    </div>
    <FormatBar v-else-if="tools" class="md-field__tools" :on="formats" @use="use" />
    <AppMenu v-if="(!bare || atFoot) && !plain && more.length" :items="more" label="Insert" icon="add" align="start" button-class="icon-btn md-field__add" @select="add" />
    <div ref="host" class="md-field__text" :style="{ '--rows': rows }" @focusin="focused = true" @pointerdown="onPress" />
    <div class="md-field__under"><slot name="under" /></div>
    <div v-if="!plain && (!onTop || more.length || $slots.default)" class="prompt-box__bar">
      <AppMenu v-if="bare && !atFoot && more.length" :items="more" label="Insert" icon="add" align="start" button-class="icon-btn md-field__add" @select="add" />
      <template v-if="stacked">
        <ToolsButton :on="tools" @press="showTools" />
        <button v-if="mention" type="button" class="icon-btn sm" :aria-label="mention.name" :title="`${mention.name} (${mention.sign})`" @mousedown.prevent @click="type(mention)"><AppIcon :name="mention.icon" :size="16" /></button>
        <span class="prompt-box__room" />
      </template>
      <slot v-if="resting && $slots.rest" name="rest" />
      <span v-else-if="dictation.listen && !onTop" class="md-field__speak"><SpeakButton ref="speaker" @text="say" /></span>
      <span v-if="$slots.beside && !resting" class="md-field__beside"><slot name="beside" /></span>
      <slot :resting="resting" />
    </div>
    <Teleport v-for="p in parts" :key="p.id" :to="hostOf(p.id)"><slot name="part" :id="p.id" /></Teleport>
    <Teleport to="body">
      <SuggestionList v-if="open" :id="listId" ref="suggestions" v-model:at="activeIndex" :items="items" :error="error" :style="place" @choose="menu.choose" />
      <SelectionTools v-if="selecting && !tools && !plain" ref="over" :of="selected" :on="formats" @use="use" @focusout="onFocusout" />
    </Teleport>
  </div>
</template>

<style scoped>
.md-field {
  font-family: var(--font-sans);
}
.md-field__top {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 2px;
  min-height: 30px;
}
.md-field__top > :deep(.format-bar) {
  flex: 1;
  min-width: 0;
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
  color: var(--ink);
  caret-color: var(--ink);
  font-size: var(--md-size, var(--fs-base));
}
.md-field__text :deep(.cm-editor .cm-placeholder) {
  color: var(--ink-3);
}
/* It has no frame of its own. That of a page is in page-shape.css. */
.md-field--bare {
  --md-side: 0px;
  flex: 1;
  border: none;
  border-radius: 0;
  background: none;
  box-shadow: none;
}
.md-field--bare > .md-field__under {
  display: contents;
}
.md-field--bare > .prompt-box__bar {
  margin-left: -6px;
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
  min-height: calc(var(--rows) * 1.5em + 20px);
  padding: 4px 0 8px;
}
.md-field--plain > .md-field__text :deep(.cm-editor .cm-content) {
  min-height: 0;
  padding: calc((var(--h-control) - 1.5em) / 2) 0;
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
</style>
<style scoped src="./field-shape.css"></style>
<style scoped src="./page-shape.css"></style>
