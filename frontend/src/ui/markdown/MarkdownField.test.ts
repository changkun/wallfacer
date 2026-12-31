import { EditorView } from '@codemirror/view';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { aDrawing, drawWith } from '../../../tests/diagrams';
import { control, fill, key, press, settle, show, stores, textIn, windowIs } from '../../../tests/page';
import { useDictationStore } from '../dictation';
import type { TextKind } from './textKinds';
import type { Source } from './useSuggestions';
import MarkdownField from './MarkdownField.vue';

const text = () => document.querySelector<HTMLElement>('[role="textbox"]')!;
const editor = () => EditorView.findFromDOM(text())!;
const names = () => [...document.querySelectorAll('[role="toolbar"] button')].map((b) => b.getAttribute('aria-label'));
const pressed = () => [...document.querySelectorAll('[role="toolbar"] [aria-pressed="true"]')].map((b) => b.getAttribute('aria-label'));

/** Shows a field with a text; "|" is the cursor, or two of them the selection. */
async function write(marked: string, props: Record<string, unknown> = {}) {
  const [from, to] = [marked.indexOf('|'), marked.lastIndexOf('|') - 1];
  const value = ref(marked.replaceAll('|', ''));
  await show(defineComponent(() => () => h(MarkdownField, {
    label: 'Text', modelValue: value.value, 'onUpdate:modelValue': (v: string) => { value.value = v; }, ...props,
  })), { pinia: stores() });
  editor().focus();
  await select(from, Math.max(from, to));
  return value;
}
async function select(from: number, to = from) {
  editor().dispatch({ selection: { anchor: from, head: to } });
  await settle();
}
/** The text with the cursor or the selection in it. */
function marked(): string {
  const { from, to } = editor().state.selection.main;
  const all = textIn(text());
  return from === to ? `${all.slice(0, from)}|${all.slice(from)}` : `${all.slice(0, from)}|${all.slice(from, to)}|${all.slice(to)}`;
}
/** The lines as they are seen. */
const lines = () => [...document.querySelectorAll('.cm-line')].map((l) => (l.textContent ?? '').replaceAll('\u200b', ''));

/** The same field, or another one, on the next page. */
async function writeNext(props: Record<string, unknown> = {}) {
  document.body.replaceChildren();
  await write('|', props);
}

/** A text that is a page of its own has the row of tools above it. */
const writePage = (marked: string) => write(marked, { bare: true });
/** Chooses what the one button of a field has. */
async function insert(name: string) {
  await press('Insert');
  await press(name);
}
const files: Source = {
  sign: '@', icon: 'at', name: 'Name a file', failed: 'The files could not be loaded.',
  at: (all, caret) => { const word = /(?:^|\s)@(\w*)$/.exec(all.slice(0, caret)); return word && { query: word[1], from: caret - word[1].length - 1 }; },
  load: async () => ['main', 'other'].map((f) => ({ insert: `@${f} `, label: f, hint: f })),
  match: (all, query) => all.filter((s) => s.label.startsWith(query)),
};

const offers = () => [...document.querySelectorAll('[role^="menuitem"]')].map((item) => item.textContent!.trim());
const beside = () => [...document.querySelectorAll('.md-field button')].map((b) => b.getAttribute('aria-label') ?? b.textContent);

async function choose(tool: string) {
  if (!/^(Text|Heading)/.test(tool)) return press(tool);
  await press('Text style');
  await press(tool);
}

describe('a tool of the row', () => {
  it.each([
    ['Bold', 'a |word| here', 'a **|word|** here'],
    ['Bold', 'a wo|rd here', 'a **wo|rd** here'],
    ['Bold', 'a | here', 'a **|** here'],
    ['Italic', 'a |word| here', 'a *|word|* here'],
    ['Strikethrough', 'a |word| here', 'a ~~|word|~~ here'],
    ['Code', 'a |word| here', 'a `|word|` here'],
    ['Heading 2', 'a t|itle', '## a t|itle'],
    ['Bullets', '|one\ntwo|', '- |one\n- two|'],
    ['Numbered list', '|one\ntwo|', '1. |one\n2. two|'],
    ['Quote', '|one\n\ntwo|', '> |one\n> \n> two|'],
    ['Code block', '|let a\nlet b|', '```\n|let a\nlet b|\n```'],
  ])('%s changes the text, and a second press takes it back: %s', async (tool, before, after) => {
    await writePage(before);
    await choose(tool);
    expect(marked()).toBe(after);
    await choose(tool.startsWith('Heading') ? 'Text' : tool);
    expect(textIn(text())).toBe(before.replaceAll('|', ''));
  });

  it.each([
    ['Bullets', '1. on|e\n', '- on|e\n'],
    ['Numbered list', '- [ ] on|e', '1. on|e'],
    ['Bullets', '## on|e', '- on|e'],
    ['Heading 1', '### on|e', '# on|e'],
    ['Text', '- on|e', 'on|e'],
    ['Bullets', '- one\n- tw|o', '- one\n\ntw|o'],
    ['Quote', '> one\n>\n> - two\n\n> thr|ee', '> one\n>\n> - two\n\nthr|ee'],
    ['Quote', '- one\n> tw|o', '- one\n\ntw|o'],
  ])('%s takes the place of what the line was: %s', async (tool, before, after) => {
    await writePage(before);
    await choose(tool);
    expect(marked()).toBe(after);
  });

  it('marks each line of a list by itself, and not its bullet', async () => {
    await writePage('|- one\n- two|');
    await press('Bold');
    expect(textIn(text())).toBe('- **one**\n- **two**');
  });

  it('puts code with a backquote between two of them', async () => {
    await writePage('|a ` b|');
    await press('Code');
    expect(textIn(text())).toBe('`` a ` b ``');
  });

  it('goes on without the style at its end', async () => {
    await writePage('a **word|** here');
    await press('Bold');
    expect(marked()).toBe('a **word**| here');
  });

  it('makes a link and selects where its address goes', async () => {
    await writePage('see |the page|');
    await press('Link');
    expect(marked()).toBe('see [the page](|url|)');
    await press('Link');
    expect(textIn(text())).toBe('see the page');
  });

  it('puts a divider under a text, and does not make a heading of it', async () => {
    await writePage('abo|ve');
    await press('Divider');
    expect(marked()).toBe('above\n\n---\n|');
  });

  it('is pressed while the cursor is in what it makes', async () => {
    await writePage('- a **wo|rd** here');
    expect(pressed()).toEqual(['Bold', 'Bullets']);
    await select(3);
    expect(pressed()).toEqual(['Bullets']);
  });

  it('leaves the cursor in the text', async () => {
    await writePage('a |word|');
    await press('Bold');
    expect(document.activeElement).toBe(text());
  });
});

describe('the row of tools', () => {
  it('is one stop for Tab, and the arrows move in it', async () => {
    await writePage('|');
    const buttons = [...document.querySelectorAll<HTMLElement>('[role="toolbar"] button')];
    expect(buttons.filter((b) => b.tabIndex === 0)).toEqual([buttons[0]]);
    buttons[0].focus();
    await key(buttons[0], 'ArrowRight');
    expect(document.activeElement).toBe(buttons[1]);
    expect(buttons.filter((b) => b.tabIndex === 0)).toEqual([buttons[1]]);
    await key(buttons[1], 'End');
    expect(document.activeElement).toBe(buttons.at(-1));
  });

  it('stays away on a phone until somebody wants it', async () => {
    windowIs(390);
    await writePage('|');
    expect(names()).toEqual([]);
    expect(control('Formatting').getAttribute('aria-pressed')).toBe('false');
  });

  it('is put away in a text that is a page, also in the next one', async () => {
    const below = () => [...text().closest('.md-field__text')!.parentElement!.querySelectorAll('button')]
      .filter((b) => text().compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    const note = () => writeNext({ bare: true, kind: 'note' });
    await note();
    expect(names()).toContain('Bold');
    expect(below()).toEqual([]);
    await press('Formatting');
    expect(names()).toEqual([]);
    expect(below()).toEqual([]);
    await note();
    expect(names()).toEqual([]);
    await press('Formatting');
    expect(names()).toContain('Bold');
  });

  it('waits in a field until somebody chooses it, there and in the next field for the same', async () => {
    const chat = () => writeNext({ kind: 'chat' });
    await chat();
    expect(names()).toEqual([]);
    await insert('Formatting');
    expect(names()).toContain('Bold');
    expect(document.activeElement).toBe(text());
    await writeNext({ kind: 'comment' });
    expect(names()).toEqual([]);
    await writeNext();
    expect(names()).toEqual([]);
    await chat();
    expect(names()).toContain('Bold');
    await insert('Formatting');
    expect(names()).toEqual([]);
  });

  it.each([['of different kinds', ['chat', 'comment']], ['of one kind', ['comment', 'comment']]])('comes only to the field in which it is chosen, among fields %s', async (_, kinds) => {
    await show(() => kinds.map((kind, i) => h('section', { 'aria-label': `${i}` }, h(MarkdownField, { label: 'Text', modelValue: '', rows: 2, kind: kind as TextKind }))), { pinia: stores() });
    const fields = [...document.querySelectorAll('section')];
    const shown = () => fields.map((f) => [!!f.querySelector('[role="toolbar"]'), control('Formatting', f).getAttribute('aria-pressed')]);
    const [on, off] = [[true, 'true'], [false, 'false']];
    await press('Formatting', fields[1]);
    expect(shown()).toEqual([off, on]);
    await press('Formatting', fields[0]);
    expect(shown()).toEqual([on, on]);
    await press('Formatting', fields[1]);
    expect(shown()).toEqual([on, off]);
  });

  it('comes to the text that is selected, and goes with the selection', async () => {
    await write('a |word| here');
    expect(names()).toContain('Bold');
    await press('Bold');
    expect(marked()).toBe('a **|word|** here');
    expect(pressed()).toEqual(['Bold']);
    await select(0);
    expect(names()).toEqual([]);
  });

  it('waits until the pointer has chosen what is selected', async () => {
    await write('a word| here');
    text().dispatchEvent(new Event('pointerdown', { bubbles: true }));
    await select(2, 6);
    expect(names()).toEqual([]);
    window.dispatchEvent(new Event('pointerup'));
    await settle();
    expect(names()).toContain('Bold');
  });
});

describe('a field', () => {
  const show1 = (pinia = stores()) => show({ render: () => h(MarkdownField, { label: 'Text', modelValue: '' }, () => h('button', 'Send')) }, { pinia });

  it('has one button for all that can be added, and what the screen puts at its end', async () => {
    await show1();
    expect(beside()).toEqual(['Insert', 'Send']);
  });

  it('has the words that somebody speaks', async () => {
    const pinia = stores();
    useDictationStore().listen = async () => ({ text: async () => 'Shorter', drop: () => {} });
    await show1(pinia);
    expect(beside()).toEqual(['Insert', 'Dictate', 'Send']);
    await press('Dictate');
    await press('Stop dictation');
    expect(textIn(text())).toBe('Shorter');
  });

  it('has a menu with all that can be added while its buttons are beside the text', async () => {
    await write('|', { sources: [files], adds: [{ id: 'files', label: 'Files…' }, { id: 'tags', label: 'Tags', separated: true }] });
    expect(beside()).toEqual(['Insert']);
    await press('Insert');
    expect(offers()).toEqual(['Files…', 'Name a file', 'Formatting', 'Tags']);
  });

  it('has what is used while writing in a line of buttons, and only the rest in its menu', async () => {
    const adds = [{ id: 'files', label: 'Files…' }, { id: 'tags', label: 'Tags', separated: true }];
    const value = await write('see|', { rows: 2, sources: [files], adds });
    expect(beside()).toEqual(['Insert', 'Formatting', 'Name a file']);
    await press('Insert');
    expect(offers()).toEqual(['Files…', 'Tags']);
    await key(document.activeElement!, 'Escape');
    await press('Name a file');
    expect(value.value).toBe('see @');
    await press('Formatting');
    expect(names()).toContain('Bold');
    await press('Formatting');
    expect(names()).toEqual([]);
  });

  it('has the sign for the files in its menu where a narrow line is full', async () => {
    const width = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(360);
    await write('|', { rows: 2, crowded: true, sources: [files], adds: [{ id: 'files', label: 'Files…' }] });
    expect(beside()).toEqual(['Insert', 'Formatting']);
    await press('Insert');
    expect(offers()).toEqual(['Files…', 'Name a file']);
    width.mockRestore();
  });

  it('has no menu in which there is nothing', async () => {
    await write('|', { rows: 2, sources: [files] });
    expect(beside()).toEqual(['Formatting', 'Name a file']);
  });

  it('is only its text as the value of a row, whose keys work all the same', async () => {
    await write('a |word| here', { plain: true, rows: 2, sources: [files], adds: [{ id: 'files', label: 'Files…' }] });
    expect(beside()).toEqual([]);
    expect(names()).toEqual([]);
    await key(text(), 'b', { ctrlKey: true });
    expect(marked()).toBe('a **|word|** here');
  });
});

describe('the keys', () => {
  it.each([
    ['b', {}, 'a **|word|**'], ['i', {}, 'a *|word|*'], ['e', {}, 'a `|word|`'], ['U', { shiftKey: true, keyCode: 85 }, 'a [word](|url|)'], ['X', { shiftKey: true, keyCode: 88 }, 'a ~~|word|~~'],
  ])('Ctrl and %s does what the tool does', async (name, held, after) => {
    await write('a |word|');
    await key(text(), name, { ctrlKey: true, ...held });
    expect(marked()).toBe(after);
  });

  it.each([
    ['goes on with a list', '- one|', '- one\n- |'],
    ['goes on with the next number', '1. one|', '1. one\n2. |'],
    ['goes on with a box that is not ticked', '- [x] one|', '- [x] one\n- [ ] |'],
    ['ends the list on an empty item', '- one\n- |', '- one\n\n|'],
    ['ends the inner list first', '- one\n  - two\n  - |', '- one\n  - two\n- |'],
    ['takes the only bullet back', 'one\n- |', 'one\n|'],
    ['goes on with a quote', '> one|', '> one\n> |'],
    ['ends the quote on an empty line', '> one\n> |', '> one\n\n|'],
    ['ends a block of code that begins', '```ts|\nbelow', '```ts\n|\n```\nbelow'],
  ])('Enter %s', async (_, before, after) => {
    await write(before);
    await key(text(), 'Enter');
    expect(marked()).toBe(after);
  });

  it('Tab puts an item below the one before it, and Shift and Tab takes it out', async () => {
    await write('1. one\n2. |two\n3. three');
    await key(text(), 'Tab');
    expect(marked()).toBe('1. one\n   1. |two\n3. three');
    expect(lines()).toEqual(['1.one', '1.two', '2.three']);
    await key(text(), 'Tab', { shiftKey: true });
    expect(marked()).toBe('1. one\n2. |two\n3. three');
  });

  it.each(['- |one', '- one\n- tw|o', 'plain|'])('Tab leaves the field where there is nothing to put below: %s', async (before) => {
    await write(before);
    const e = new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true });
    text().dispatchEvent(e);
    expect(e.defaultPrevented).toBe(false);
    expect(marked()).toBe(before);
  });

  it('Backspace before the words of an item takes its bullet', async () => {
    await write('- |one');
    await key(text(), 'Backspace');
    expect(marked()).toBe('|one');
  });

  it('a letter that comes while the field scrolls is before the cursor', async () => {
    // The editor listens for scrolling once it knows that it can be seen.
    vi.stubGlobal('IntersectionObserver', class {
      constructor(readonly tell: (entries: { intersectionRatio: number }[]) => void) {}
      observe() { queueMicrotask(() => this.tell([{ intersectionRatio: 1 }])); }
      disconnect() {}
    });
    await write('fi|');
    const words = text().querySelector('.cm-line')!.firstChild as Text;
    words.appendData('r');
    window.getSelection()!.collapse(words, 3);
    window.dispatchEvent(new Event('scroll'));
    expect(marked()).toBe('fir|');
  });

  it('the arrow to the left goes from the first word of an item to the line above', async () => {
    await write('above\n- |one');
    await select(6);
    expect(marked()).toBe('above\n- |one');
    await key(text(), 'ArrowLeft', { keyCode: 37 });
    expect(marked()).toBe('above|\n- one');
  });

  it('gives a key to the screen first', async () => {
    const onKeydown = vi.fn((e: KeyboardEvent) => { if (e.key === 'Enter') e.preventDefault(); });
    await write('- one|', { onKeydown });
    await key(text(), 'Enter');
    expect(onKeydown).toHaveBeenCalledOnce();
    expect(marked()).toBe('- one|');
  });
});

describe('what is seen', () => {
  it.each([
    ['bold and italic', 'a **b** *c* ~~d~~ `e`\n|', 'a b c d e'],
    ['a heading', '## Title ##\n|', 'Title'],
    ['a link', '[the page](https://a.b/c)\n|', 'the page'],
    ['a bullet', '- one\n\n|', '•one'],
    ['a number as it is read', '3. a\n7. b\n\n|', '3.a'],
    ['a quote', '> said\n\n|', 'said'],
    ['a tag, as it was typed', '<goal>**x**</goal>\n|', '<goal>x</goal>'],
    ['a word with underscores', 'src/a_b_c.go\n|', 'src/a_b_c.go'],
    ['a name with underscores around it', 'Export it in __init__.py, __not now__\n|', 'Export it in __init__.py, not now'],
  ])('is %s', async (_, before, first) => {
    const value = await write(before);
    expect(lines()[0]).toBe(first);
    expect(value.value).toBe(before.replace('|', ''));
  });

  it('is the marks while the cursor is on them', async () => {
    await write('## Title\na **b** c|');
    expect(lines()).toEqual(['Title', 'a b c']);
    await select(15);
    expect(lines()).toEqual(['Title', 'a **b** c']);
    await select(3);
    expect(lines()).toEqual(['## Title', 'a b c']);
    text().blur();
    await vi.waitFor(() => expect(lines()).toEqual(['Title', 'a b c']));
  });

  it('is a bullet as soon as it is typed, also right below a text', async () => {
    await write('text\n- |');
    expect(lines()).toEqual(['text', '•']);
  });

  it('is a diagram, and a press on it goes to its source instead of enlarging it', async () => {
    drawWith(() => Promise.resolve(aDrawing));
    await write('|');
    await fill(text(), '```mermaid\nflowchart LR\n  A --> B\n```\n\nbelow');
    await vi.waitFor(() => expect(document.querySelector('.md-drawn iframe')).not.toBeNull());
    expect(document.querySelector('.md-drawn button')).toBeNull();
    document.querySelector('.md-drawn .mermaid-block')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
    await settle();
    expect(lines()).toContain('flowchart LR');
  });

  it('is a table, until the cursor is in it', async () => {
    const table = '| a | b |\n|---|---|\n| 1 | 2 |';
    await write('|');
    await fill(text(), `${table}\n\nbelow`);
    expect([...document.querySelectorAll('.md-drawn td')].map((c) => c.textContent)).toEqual(['1', '2']);
    await select(3);
    expect(document.querySelector('.md-drawn')).toBeNull();
    expect(lines()[0]).toBe('| a | b |');
  });

  it('is a box that can be ticked', async () => {
    const value = await write('- [ ] one\n- [x] two|');
    const boxes = () => [...document.querySelectorAll<HTMLInputElement>('.cm-line input')];
    expect(boxes().map((b) => b.checked)).toEqual([false, true]);
    boxes()[0].click();
    await settle();
    expect(value.value).toBe('- [x] one\n- [x] two');
  });
});

describe('another text from the screen', () => {
  it('is shown, and Undo does not bring the one before it back', async () => {
    const value = await write('of one chat|');
    await fill(text(), 'of one chat, longer');
    value.value = 'of another';
    await settle();
    expect(textIn(text())).toBe('of another');
    await key(text(), 'z', { ctrlKey: true });
    expect(textIn(text())).toBe('of another');
  });
});

describe('what a word can become', () => {
  const offered = () => [...document.querySelectorAll('[role="option"] b')].map((o) => o.textContent);

  it('is offered after the sign, and chosen with the keyboard', async () => {
    const value = await write('see| it', { sources: [files] });
    await insert('Name a file');
    expect(value.value).toBe('see @ it');
    expect(offered()).toEqual(['main', 'other']);
    await key(text(), 'ArrowDown');
    await key(text(), 'Enter');
    expect(marked()).toBe('see @other | it');
    expect(offered()).toEqual([]);
  });

  it('goes away with Escape, which closes nothing else', async () => {
    const onKeydown = vi.fn();
    await write('|', { sources: [files], onKeydown });
    await insert('Name a file');
    await key(text(), 'Escape');
    expect(offered()).toEqual([]);
    expect(onKeydown).not.toHaveBeenCalled();
  });

  it('says what could not be loaded', async () => {
    await write('|', { sources: [{ ...files, load: async () => { throw new Error('No server.'); } }] });
    await insert('Name a file');
    expect(document.querySelector('[role="alert"]')!.textContent).toContain('The files could not be loaded.');
  });
});

describe('a press on the box of a text', () => {
  const pressOn = (selector: string) => {
    const e = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
    document.querySelector(selector)!.dispatchEvent(e);
    return e;
  };

  it.each(['.md-field', '.md-field__top', '.format-bar', '.md-field__text', '.cm-scroller'])('writes in it when it is on %s and on no line', async (around) => {
    await writePage('|Some words');
    text().blur();
    // The browser gives the focus to what is pressed, unless that is prevented.
    expect(pressOn(around).defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(text());
    expect(marked()).toBe('Some words|');
  });

  it('is left alone on a button and on what the screen draws in it', async () => {
    await write('|Some words\n\n- One', { bare: true, parts: [{ id: 'a', words: 'One' }] });
    for (const own of ['.format-bar button', '.md-part']) {
      text().blur();
      pressOn(own);
      expect(document.activeElement).not.toBe(text());
    }
  });
});

describe('a text that changes from outside', () => {
  it('leaves the cursor where somebody writes when something is put before their words', async () => {
    const value = await write('my wo|rds');
    value.value = 'A summary.\n\nmy words';
    await settle();
    expect(marked()).toBe('A summary.\n\nmy wo|rds');
  });

  it('begins anew with another text', async () => {
    const value = await write('my wo|rds');
    value.value = 'other';
    await settle();
    expect(marked()).toBe('other|');
  });
});

it('can be taken away in the moment in which it comes', async () => {
  const there = ref(false);
  const TakesItAway = defineComponent({ setup() { there.value = false; return () => null; } });
  await show(defineComponent(() => () => (there.value ? [h(MarkdownField, { label: 'Text', modelValue: '' }), h(TakesItAway)] : 'Nothing')), { pinia: stores() });
  there.value = true;
  await settle();
  expect(document.body.textContent).toContain('Nothing');
});
