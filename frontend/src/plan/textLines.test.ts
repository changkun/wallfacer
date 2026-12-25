import { beforeEach, describe, expect, it } from 'vitest';
import { aThread } from '../../tests/specs';
import { blockAt, blocksOf, mark, selectedLines, unmark } from './textLines';

let root: HTMLElement;
const TEXT = '<p data-source-line="1">Some <strong>bold</strong> words and <a href="b.md">a link</a>.</p>'
  + '<ul data-source-line="3"><li data-source-line="3">One<ul data-source-line="4"><li data-source-line="4">Inner</li></ul></li></ul>'
  + '<pre data-source-line="6"><code>code</code></pre><p data-source-line="9">Last.</p>';
beforeEach(() => {
  document.body.innerHTML = '';
  root = document.body.appendChild(document.createElement('div'));
  root.innerHTML = TEXT;
});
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
    mark(root, [aThread({ id: 't', line: 1 })]);
    expect(marked()).toEqual(['Some ', 'bold', ' words and ', '.']);
    expect(root.querySelector('a')!.textContent).toBe('a link');
  });
  it('do not cover the blocks inside', () => {
    mark(root, [aThread({ id: 't', line: 3 })]);
    expect(marked()).toEqual(['One']);
  });
  it('of code are on the block itself', () => {
    mark(root, [aThread({ id: 't', line: 6 })]);
    expect(marked()).toEqual([]);
    expect(root.querySelector('pre')!.dataset.thread).toBe('t');
  });
  it('are there once for two threads on a line, and once when set again', () => {
    const threads = [aThread({ id: 't', line: 9 }), aThread({ id: 'u', line: 9 })];
    mark(root, threads);
    mark(root, threads);
    expect(marked()).toEqual(['Last.']);
    expect(root.querySelector('mark')!.dataset.thread).toBe('t');
  });
  it('are quiet when all of the block is resolved', () => {
    mark(root, [aThread({ id: 't', line: 9, resolved: true })]);
    expect(root.querySelector('mark')!.hasAttribute('data-resolved')).toBe(true);
  });
  it('leave nothing behind', () => {
    mark(root, [aThread({ id: 't', line: 1 }), aThread({ id: 'u', line: 6 })]);
    unmark(root);
    expect(root.innerHTML).toBe(TEXT);
  });
});

describe('a selection', () => {
  const select = (from: Node, to: Node) => {
    const range = document.createRange();
    range.setStart(from, 0);
    range.setEnd(to, (to.textContent ?? '').length);
    return { rangeCount: 1, isCollapsed: false, getRangeAt: () => range, toString: () => range.toString() } as unknown as Selection;
  };
  it('covers the lines of the blocks it starts and ends in', () => {
    const got = selectedLines(root, select(root.querySelector('strong')!.firstChild!, root.querySelector('p:last-child')!.firstChild!));
    expect(got).toMatchObject({ from: 1, to: 9 });
  });
  it('outside the text is none', () => {
    const other = document.body.appendChild(document.createElement('p'));
    other.textContent = 'elsewhere';
    expect(selectedLines(root, select(other.firstChild!, other.firstChild!))).toBeNull();
    expect(selectedLines(root, null)).toBeNull();
  });
});
