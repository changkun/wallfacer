// The lines of a file in its rendered text. Each block carries the line of the
// file it starts on, in data-source-line; see lib/markdown.ts.
import type { SpecCommentThread } from '../api/types';
import { isResolved } from './threads';

export interface Block {
  line: number;
  el: HTMLElement;
}

const lineOf = (el: Element) => Number(el.getAttribute('data-source-line')) || 0;

/** One block for each line, from the top down; of a list and its first item, the item. */
export function blocksOf(root: HTMLElement): Block[] {
  const byLine = new Map<number, HTMLElement>();
  for (const el of root.querySelectorAll<HTMLElement>('[data-source-line]')) byLine.set(lineOf(el), el);
  return [...byLine].map(([line, el]) => ({ line, el })).sort((a, b) => a.line - b.line);
}

/** The block that a line is in. A line above all of them belongs to the first. */
export const blockAt = (blocks: Block[], line: number): Block | undefined => blocks.findLast((b) => b.line <= line) ?? blocks[0];

/** Takes the marks out again. */
export function unmark(root: HTMLElement) {
  for (const mark of root.querySelectorAll('mark[data-thread]')) {
    const parent = mark.parentNode!;
    mark.replaceWith(...mark.childNodes);
    parent.normalize();
  }
  for (const el of root.querySelectorAll('[data-thread]')) el.removeAttribute('data-thread');
}

const INNER = 'ul, ol, li, pre, table, blockquote, div';

/** The text of a block, without its code, its diagrams, its links, and the blocks within it. */
function textIn(block: HTMLElement): Text[] {
  const found: Text[] = [];
  const walker = document.createTreeWalker(block, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode as Text;
    const inner = node.parentElement!.closest(INNER);
    const outside = !inner || inner === block || !block.contains(inner);
    if (outside && node.data.trim() && !node.parentElement!.closest('pre, svg, a')) found.push(node);
  }
  return found;
}

/**
 * Marks what is commented on. The server knows a comment by its lines, so the
 * whole block is marked. One without text of its own, such as code, carries the
 * thread itself. data-thread names the first thread of the block.
 */
export function mark(root: HTMLElement, threads: SpecCommentThread[]) {
  unmark(root);
  const blocks = blocksOf(root);
  const byBlock = new Map<HTMLElement, SpecCommentThread[]>();
  for (const thread of threads) {
    const el = blockAt(blocks, thread.line)?.el;
    if (el) byBlock.set(el, [...byBlock.get(el) ?? [], thread]);
  }
  for (const [el, here] of byBlock) {
    const nodes = textIn(el);
    if (!nodes.length) el.dataset.thread = here[0].id;
    for (const node of nodes) {
      const around = document.createElement('mark');
      around.dataset.thread = here[0].id;
      if (here.every(isResolved)) around.dataset.resolved = '';
      node.replaceWith(around);
      around.append(node);
    }
  }
}

/** The lines that a selection covers, when it is in the text. */
export function selectedLines(root: HTMLElement, selection: Selection | null): { from: number; to: number; text: string; at: DOMRect } | null {
  if (!selection?.rangeCount || selection.isCollapsed) return null;
  const range = selection.getRangeAt(0);
  const text = selection.toString().trim();
  if (!root.contains(range.commonAncestorContainer) || text.length < 3) return null;
  const line = (node: Node) => {
    const block = (node instanceof Element ? node : node.parentElement)?.closest('[data-source-line]');
    return block && root.contains(block) ? lineOf(block) : 0;
  };
  // In the order of the text, whichever way it was selected.
  const ends = [line(range.startContainer), line(range.endContainer)].filter(Boolean);
  return ends.length ? { from: Math.min(...ends), to: Math.max(...ends), text, at: range.getBoundingClientRect() } : null;
}
