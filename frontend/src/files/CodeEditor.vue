<script setup lang="ts">
// The text of a file in CodeMirror, exactly as it is, its line ends included.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { indentWithTab } from '@codemirror/commands';
import { LanguageDescription } from '@codemirror/language';
import { languages } from '@codemirror/language-data';
import { Compartment, EditorState } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { basicSetup } from 'codemirror';
import { consoleTheme } from './editorTheme';

const props = defineProps<{ text: string; /** The name of the file, which tells the language. */ name: string }>();
const emit = defineEmits<{ change: [string] }>();

const host = ref<HTMLElement | null>(null);
const language = new Compartment();
const theme = new Compartment();
let view: EditorView;
defineExpose({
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

/** What ends a line. In a file with both kinds each "\r" stays where it is, as a sign of its own. */
const lineEnd = (text: string) => (/\r\n/.test(text) && !/(^|[^\r])\n/.test(text) ? '\r\n' : '\n');

function stateOf(text: string): EditorState {
  const end = lineEnd(text);
  return EditorState.create({
    doc: text,
    extensions: [
      EditorState.lineSeparator.of(end),
      EditorView.clipboardInputFilter.of((pasted) => pasted.replace(/\r\n?|\n/g, end)),
      basicSetup,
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

const themes = new MutationObserver(() => view.dispatch({ effects: theme.reconfigure(consoleTheme(isDark())) }));
onMounted(() => {
  view = new EditorView({ state: stateOf(props.text), parent: host.value! });
  void speak();
  themes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
});
onBeforeUnmount(() => {
  themes.disconnect();
  view.destroy();
});

// Another text came from the disk. The place in it stays.
watch(() => props.text, (text) => {
  if (text === view.state.sliceDoc()) return;
  const { scrollTop } = view.scrollDOM;
  const at = Math.min(view.state.selection.main.head, text.length);
  const state = stateOf(text);
  view.setState(state.update({ selection: { anchor: Math.min(at, state.doc.length) } }).state);
  void speak();
  requestAnimationFrame(() => { view.scrollDOM.scrollTop = scrollTop; });
});
</script>

<template>
  <div ref="host" class="code-editor" />
</template>

<style scoped>
.code-editor {
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.code-editor :deep(.cm-editor) {
  height: 100%;
}
.code-editor :deep(.cm-focused) {
  outline: none;
}
</style>
