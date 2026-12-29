// The lines of a file in its rendered text. Each block carries the line of the
// file it starts on, in data-source-line; see lib/markdown.ts.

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
  for (const el of root.querySelectorAll('[data-thread]')) for (const name of ['data-thread', 'data-open', 'role', 'tabindex', 'aria-expanded']) el.removeAttribute(name);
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

export interface Marked {
  id: string;
  from: number;
  to: number;
  resolved: boolean;
}

/** The blocks that are commented on. The server knows a comment by its lines, so it is on whole blocks. */
function commented<T extends Marked>(root: HTMLElement, threads: T[]): Map<HTMLElement, T[]> {
  const blocks = blocksOf(root);
  const byBlock = new Map<HTMLElement, T[]>();
  for (const thread of threads) {
    const first = blockAt(blocks, thread.from);
    for (const block of blocks) {
      if (block !== first && (block.line <= thread.from || block.line > thread.to)) continue;
      byBlock.set(block.el, [...byBlock.get(block.el) ?? [], thread]);
    }
  }
  return byBlock;
}

/** The threads on the block that a line is in. */
export function threadsAt<T extends Marked>(root: HTMLElement, threads: T[], line: number): T[] {
  const block = blockAt(blocksOf(root), line);
  return (block && commented(root, threads).get(block.el)) ?? [];
}

/**
 * Marks what is commented on. A block without text of its own, such as code, carries the
 * mark itself. data-thread names the first thread of the block. As buttons, the marks are
 * reached with the keyboard too.
 */
export function mark(root: HTMLElement, threads: Marked[], { open = [], buttons = false }: { open?: string[]; buttons?: boolean } = {}) {
  // What is made anew loses the focus.
  const had = root.contains(document.activeElement) && document.activeElement!.matches('[data-thread]') ? document.activeElement!.closest('[data-source-line]') : null;
  unmark(root);
  for (const [el, here] of commented(root, threads)) {
    const nodes = textIn(el);
    const marks = nodes.length ? nodes.map((node) => {
      const around = document.createElement('mark');
      if (here.every((t) => t.resolved)) around.dataset.resolved = '';
      node.replaceWith(around);
      around.append(node);
      return around;
    }) : [el];
    const isOpen = here.some((t) => open.includes(t.id));
    for (const one of marks) {
      one.dataset.thread = here[0].id;
      if (isOpen) one.dataset.open = '';
    }
    if (buttons) for (const [name, value] of [['role', 'button'], ['tabindex', '0'], ['aria-expanded', String(isOpen)]]) marks[0].setAttribute(name, value);
    if (buttons && el === had) marks[0].focus({ preventScroll: true });
  }
}

/** A place for something below a block of the text. It is not a part of the text. */
export function placeBelow(block: HTMLElement): HTMLElement {
  const place = document.createElement('div');
  place.dataset.below = '';
  const whole = block.closest('table') ?? block;
  if (whole.matches('li')) whole.insertBefore(place, [...whole.children].find((el) => el.matches('ul, ol')) ?? null);
  else whole.after(place);
  return place;
}

export interface Selected {
  from: number;
  to: number;
  /** What the lines say in the file. */
  lines: string;
  at: DOMRect;
}

/** The lines of a text that a selection in it is about: all of each block that it touches. */
export function selectedLines(root: HTMLElement, selection: Selection | null, text: string): Selected | null {
  if (!selection?.rangeCount || selection.isCollapsed) return null;
  const range = selection.getRangeAt(0);
  if (!root.contains(range.commonAncestorContainer) || selection.toString().trim().length < 3) return null;
  const line = (node: Node) => {
    const block = (node instanceof Element ? node : node.parentElement)?.closest('[data-source-line], [data-below]');
    return block && root.contains(block) ? lineOf(block) : 0;
  };
  // In the order of the text, whichever way it was selected.
  const ends = [line(range.startContainer), line(range.endContainer)].filter(Boolean);
  if (!ends.length) return null;
  const all = text.split('\n');
  const from = Math.min(...ends);
  const last = Math.max(...ends);
  let to = (blocksOf(root).find((b) => b.line > last)?.line ?? all.length + 1) - 1;
  while (to > from && !all[to - 1]?.trim()) to--;
  return { from, to, lines: all.slice(from - 1, to).join('\n'), at: range.getBoundingClientRect() };
}
