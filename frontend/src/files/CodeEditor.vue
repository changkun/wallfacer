<script setup lang="ts">
// The text of a file in CodeMirror, exactly as it is, its line ends included.
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';
import { indentWithTab } from '@codemirror/commands';
import { LanguageDescription } from '@codemirror/language';
import { languages } from '@codemirror/language-data';
import { Compartment, EditorState } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { basicSetup, minimalSetup } from 'codemirror';
import { belowLines, commentLines, linesAt, showLines, type Sign } from './commentLines';
import { consoleTheme } from './editorTheme';
import { editorWords } from './editorWords';
import { lineHistory, showHistory, type History } from './lineHistory';

const props = withDefaults(defineProps<{
  text: string;
  /** The name of the file, which tells the language. */
  name: string;
  /** What is on lines already. Without it, nobody can comment now. */
  signs?: Map<number, Sign>;
  /** The lines below which there is something, in the slot. */
  below?: number[];
  /** Who changed the lines, which is told of the one with the cursor. */
  history?: History;
  /** Without anything beside the lines, which are broken where the window ends. */
  plain?: boolean;
}>(), { signs: undefined, below: () => [], history: undefined });
const emit = defineEmits<{ change: [string]; comment: [at: { from: number; to: number; lines: string }] }>();
defineSlots<{ below?(props: { line: number }): unknown }>();

const host = ref<HTMLElement | null>(null);
const language = new Compartment();
const theme = new Compartment();
const setup = new Compartment();
let view: EditorView;
defineExpose({
  /** The lines that are selected, or the one that the cursor is in. */
  linesHere: () => linesAt(view.state, view.state.doc.lineAt(view.state.selection.main.head).number),
  /** Puts the cursor into the text, at the beginning of a line when one is named. */
  focus(line?: number) {
    if (line) {
      const { doc } = view.state;
      const { from } = doc.line(Math.min(line, doc.lines));
      view.dispatch({ selection: { anchor: from }, effects: EditorView.scrollIntoView(from, { y: 'center' }) });
    }
    view.focus();
  },
});

const isDark = () => document.documentElement.dataset.theme === 'dark';

/** Text for people, of which a line is a paragraph. */
const isProse = /\.(md|markdown|mdx|txt)$/i;

const setupNow = () => (props.plain
  ? [belowLines, minimalSetup, EditorView.lineWrapping]
  : [commentLines((line) => emit('comment', linesAt(view.state, line))), basicSetup, lineHistory, isProse.test(props.name) ? EditorView.lineWrapping : []]);

/** What ends a line. In a file with both kinds each "\r" stays where it is, as a sign of its own. */
const lineEnd = (text: string) => (/\r\n/.test(text) && !/(^|[^\r])\n/.test(text) ? '\r\n' : '\n');

function stateOf(text: string): EditorState {
  const end = lineEnd(text);
  return EditorState.create({
    doc: text,
    extensions: [
      EditorState.lineSeparator.of(end),
      EditorView.clipboardInputFilter.of((pasted) => pasted.replace(/\r\n?|\n/g, end)),
      setup.of(setupNow()),
      editorWords,
      keymap.of([indentWithTab]),
      language.of([]),
      theme.of(consoleTheme(isDark())),
      EditorView.updateListener.of((u) => { if (u.docChanged) emit('change', u.state.sliceDoc()); }),
    ],
  });
}

async function speak() {
  try {
    const support = await LanguageDescription.matchFilename(languages, props.name)?.load();
    if (support) view.dispatch({ effects: language.reconfigure(support) });
  } catch { /* Then the text has no colours. */ }
}

// --- Below lines ---

const boxes = shallowRef(new Map<number, HTMLElement>());
const heights = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(() => view.requestMeasure());
function newBox() {
  const el = document.createElement('div');
  el.className = 'code-editor__box';
  heights?.observe(el);
  return el;
}
function showBoxes() {
  const before = boxes.value;
  boxes.value = new Map(props.below.map((line) => [line, before.get(line) ?? newBox()]));
  for (const [line, el] of before) if (!boxes.value.has(line)) heights?.unobserve(el);
  showLines(view, props.signs, boxes.value);
}
watch(() => [props.signs, props.below], showBoxes);
watch(() => props.history, (history) => showHistory(view, history));
watch(() => props.plain, () => {
  view.dispatch({ effects: setup.reconfigure(setupNow()) });
  showBoxes();
  showHistory(view, props.history);
});

const themes = new MutationObserver(() => view.dispatch({ effects: theme.reconfigure(consoleTheme(isDark())) }));
onMounted(() => {
  view = new EditorView({ state: stateOf(props.text), parent: host.value! });
  showBoxes();
  showHistory(view, props.history);
  void speak();
  themes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
});
onBeforeUnmount(() => {
  themes.disconnect();
  heights?.disconnect();
  view.destroy();
});

// Another text came from the disk. The place in it stays.
watch(() => props.text, (text) => {
  if (text === view.state.sliceDoc()) return;
  const { scrollTop } = view.scrollDOM;
  const at = Math.min(view.state.selection.main.head, text.length);
  const state = stateOf(text);
  view.setState(state.update({ selection: { anchor: Math.min(at, state.doc.length) } }).state);
  showBoxes();
  // That of the text before is not true any more, and the next one is on its way.
  if (props.history?.text === text) showHistory(view, props.history);
  void speak();
  requestAnimationFrame(() => { view.scrollDOM.scrollTop = scrollTop; });
});
</script>

<template>
  <div ref="host" class="code-editor" :class="{ 'code-editor--plain': plain }">
    <Teleport v-for="[line, el] in boxes" :key="line" :to="el"><slot name="below" :line="line" /></Teleport>
  </div>
</template>

<style scoped>
.code-editor {
  container-type: inline-size;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.code-editor :deep(.cm-editor) {
  height: 100%;
}
.code-editor :deep(.cm-content) {
  padding-bottom: calc(8px + var(--foot-room));
}
.code-editor :deep(.cm-focused) {
  outline: none;
}
/* It stays in sight when a long line is scrolled. */
.code-editor :deep(.code-editor__box) {
  position: sticky;
  left: 72px;
  box-sizing: border-box;
  width: min(640px, 100cqw - 100px);
  padding: 6px 0 8px 8px;
  white-space: normal;
}
.code-editor--plain :deep(.cm-line) {
  padding: 0 16px;
}
.code-editor--plain :deep(.code-editor__box) {
  left: 0;
  width: 100%;
  padding: 6px 16px 8px;
}
</style>
