// Entries of a list that the screen draws itself, in the text that keeps them.
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { EditorView } from '@codemirror/view';
import { expect, it } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { key, press, settle, show, stores, textIn, wordsOf } from '../../../tests/page';
import MarkdownField from './MarkdownField.vue';

const TEXT = '## Summary\n\nWe ship.\n\n## To do\n\n- Bob: Add a **search**\n- New logo\n\nMine';
const field = () => document.querySelector<HTMLElement>('[role="textbox"]')!;
const editor = () => EditorView.findFromDOM(field())!;
/** What is in the field from top to bottom, without empty lines. */
const lines = () => [...field().children].map((l) => wordsOf(l as HTMLElement).replaceAll('\u200b', '')).filter(Boolean);

async function open(text = TEXT, parts = [{ id: 'a', words: 'Bob: Add a search' }, { id: 'b', words: 'New logo' }]) {
  const now = { text: ref(text), parts: ref(parts) };
  await show(defineComponent(() => () => h(MarkdownField, {
    label: 'Text', modelValue: now.text.value, 'onUpdate:modelValue': (v: string) => { now.text.value = v; }, parts: now.parts.value, partsUnder: 'To do',
  }, { part: ({ id }: { id: string }) => h('button', { type: 'button', onClick: () => { now.parts.value = now.parts.value.filter((p) => p.id !== id); } }, `Part ${id}`) })), { pinia: stores() });
  await settle();
  return now;
}
async function type(at: number, insert: string) {
  editor().dispatch({ changes: { from: at, insert }, selection: { anchor: at + insert.length }, userEvent: 'input.type' });
  await settle();
}

it('are drawn in their place, and the text keeps them', async () => {
  const { text, parts } = await open();
  expect(lines()).toEqual(['Summary', 'We ship.', 'To do', 'Part a', 'Part b', 'Mine']);
  await press('Part a');
  expect(parts.value).toHaveLength(1);
  // Without a part it is an entry like any other.
  expect(lines()).toEqual(['Summary', 'We ship.', 'To do', '•Bob: Add a search', 'Part b', 'Mine']);
  expect(text.value).toBe(TEXT);
});

it.each([
  ['below the others', '## To do\n\n- New logo\n\nMine', ['To do', 'Part b', 'Part a', 'Mine']],
  ['below the heading', 'Before\n\n## To do\n\nMine', ['Before', 'To do', 'Part a', 'Part b', 'Mine']],
  ['at the end', 'Mine', ['Mine', 'Part a', 'Part b']],
])('stand %s when the text has not got them', async (_, text, there) => {
  await open(text);
  expect(lines()).toEqual(there);
});

it('are never written in: what is typed beside one is a line of its own', async () => {
  const { text } = await open();
  const end = TEXT.indexOf('New logo') + 'New logo'.length;
  await type(end, 'x');
  expect(text.value).toBe(TEXT.replace('New logo', 'New logo\nx'));
  expect(editor().state.selection.main.head).toBe(end + 2);
  await type(TEXT.indexOf('- Bob'), 'y');
  expect(text.value).toContain('\n\ny\n- Bob');
  expect(lines()).toEqual(['Summary', 'We ship.', 'To do', 'y', 'Part a', 'Part b', 'x', 'Mine']);
});

it('stay whole when the line below is taken back', async () => {
  const { text } = await open('- New logo\nMine', [{ id: 'b', words: 'New logo' }]);
  editor().focus();
  editor().dispatch({ selection: { anchor: '- New logo\n'.length } });
  await key(field(), 'Backspace');
  expect(text.value).toBe('- New logo\nMine');
  expect(lines()).toEqual(['Part b', 'Mine']);
  expect(textIn(field())).toBe('- New logo\nMine');
});

it('has its own words without the spaces that the text around it keeps', async () => {
  const style = document.head.appendChild(document.createElement('style'));
  style.textContent = `.cm-content { white-space: pre-wrap } ${readFileSync(resolve(process.cwd(), 'src/styles/markdown-field.css'), 'utf8')}`;
  await open();
  expect(getComputedStyle(document.querySelector('.md-part')!).whiteSpace).toBe('normal');
  style.remove();
});
