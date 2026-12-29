import { beforeEach, describe, expect, it } from 'vitest';
import { blockAt, blocksOf, mark, placeBelow, selectedLines, unmark } from './textLines';

let root: HTMLElement;
const TEXT = '<p data-source-line="1">Some <strong>bold</strong> words and <a href="b.md">a link</a>.</p>'
  + '<ul data-source-line="3"><li data-source-line="3">One<ul data-source-line="4"><li data-source-line="4">Inner</li></ul></li></ul>'
  + '<pre data-source-line="6"><code>code</code></pre><p data-source-line="9">Last.</p>';
beforeEach(() => {
  document.body.innerHTML = '';
  root = document.body.appendChild(document.createElement('div'));
  root.innerHTML = TEXT;
});
const on = (id: string, from: number, to = from, resolved = false) => ({ id, from, to, resolved });
const marked = () => [...root.querySelectorAll('mark')].map((m) => m.textContent);

describe('the block of a line', () => {
  it('is the last one that starts at it or above', () => {
    const blocks = blocksOf(root);
    expect(blockAt(blocks, 7)?.el.tagName).toBe('PRE');
    expect(blockAt(blocks, 3)?.el.tagName).toBe('LI');
    expect(blockAt(blocks, 0)?.line).toBe(1);
    expect(blockAt([], 3)).toBeUndefined();
  });
});

describe('marks', () => {
  it('cover the text of the block with its emphasis, and leave links alone', () => {
    mark(root, [on('t', 1)]);
    expect(marked()).toEqual(['Some ', 'bold', ' words and ', '.']);
    expect(root.querySelector('a')!.textContent).toBe('a link');
  });
  it('cover every block of its lines', () => {
    mark(root, [on('t', 1, 3)]);
    expect(marked()).toEqual(['Some ', 'bold', ' words and ', '.', 'One']);
  });
  it('do not cover the blocks inside', () => {
    mark(root, [on('t', 3)]);
    expect(marked()).toEqual(['One']);
  });
  it('of code are on the block itself', () => {
    mark(root, [on('t', 6)]);
    expect(marked()).toEqual([]);
    expect(root.querySelector('pre')!.dataset.thread).toBe('t');
  });
  it('are there once for two threads on a line, and once when set again', () => {
    const threads = [on('t', 9), on('u', 9)];
    mark(root, threads);
    mark(root, threads);
    expect(marked()).toEqual(['Last.']);
    expect(root.querySelector('mark')!.dataset.thread).toBe('t');
  });
  it('are quiet when all of the block is resolved', () => {
    mark(root, [on('t', 9, 9, true)]);
    expect(root.querySelector('mark')!.hasAttribute('data-resolved')).toBe(true);
  });
  it('leave nothing behind', () => {
    mark(root, [on('t', 1), on('u', 6)], { open: ['u'], buttons: true });
    unmark(root);
    expect(root.innerHTML).toBe(TEXT);
  });
});

describe('a place below a block', () => {
  const below = (line: number) => placeBelow(blockAt(blocksOf(root), line)!.el);
  it('is after it, and in an item of a list before the items of that', () => {
    expect(below(1).previousElementSibling!.tagName).toBe('P');
    expect(below(3).nextElementSibling!.textContent).toBe('Inner');
    expect(below(4).parentElement!.tagName).toBe('LI');
  });
  it('is after the whole table of a row', () => {
    root.innerHTML = '<table data-source-line="1"><tbody><tr data-source-line="3"><td>One</td></tr></tbody></table>';
    expect(below(3).previousElementSibling!.tagName).toBe('TABLE');
  });
});

describe('a selection', () => {
  const select = (from: Node, to: Node) => {
    const range = document.createRange();
    range.setStart(from, 0);
    range.setEnd(to, (to.textContent ?? '').length);
    return { rangeCount: 1, isCollapsed: false, getRangeAt: () => range, toString: () => range.toString() } as unknown as Selection;
  };
  const FILE = 'Some **bold** words\nand [a link](b.md).\n- One\n  - Inner\n\n```\ncode\n```\nLast.\nIt goes on.\n\n';
  it('covers all lines of the blocks it starts and ends in', () => {
    const bold = root.querySelector('strong')!.firstChild!;
    expect(selectedLines(root, select(bold, bold), FILE)).toMatchObject({ from: 1, to: 2, lines: 'Some **bold** words\nand [a link](b.md).' });
    expect(selectedLines(root, select(bold, root.querySelector('li li')!.firstChild!), FILE)).toMatchObject({ from: 1, to: 4 });
    expect(selectedLines(root, select(bold, root.querySelector('p:last-child')!.firstChild!), FILE)).toMatchObject({ from: 1, to: 10 });
  });
  it('in what stands below a block is none', () => {
    const place = placeBelow(blockAt(blocksOf(root), 3)!.el);
    place.append('A comment');
    expect(selectedLines(root, select(place.firstChild!, place.firstChild!), FILE)).toBeNull();
  });
  it('outside the text is none', () => {
    const other = document.body.appendChild(document.createElement('p'));
    other.textContent = 'elsewhere';
    expect(selectedLines(root, select(other.firstChild!, other.firstChild!), FILE)).toBeNull();
    expect(selectedLines(root, null, FILE)).toBeNull();
  });
});
