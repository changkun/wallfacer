// The arrow keys go from card to card: up and down inside a column, left and
// right to the card at the same height of the next column that has one.

const CARD = '[data-card-link]';
const COLUMN = '[data-board-column]';

const cards = (column: Element) => [...column.querySelectorAll<HTMLElement>(CARD)];
const middle = (el: Element) => { const r = el.getBoundingClientRect(); return r.top + r.height / 2; };

/** Moves the focus from a card's link; answers whether the key was an arrow. */
export function moveFocus(from: HTMLElement, key: string): boolean {
  const step = { ArrowUp: -1, ArrowDown: 1, ArrowLeft: -1, ArrowRight: 1 }[key];
  const column = from.closest(COLUMN);
  if (!step || !column) return false;
  if (key === 'ArrowUp' || key === 'ArrowDown') {
    const all = cards(column);
    all[all.indexOf(from) + step]?.focus();
    return true;
  }
  const columns = [...document.querySelectorAll(COLUMN)];
  for (let i = columns.indexOf(column) + step; i >= 0 && i < columns.length; i += step) {
    const at = middle(from);
    const [nearest] = cards(columns[i]).sort((a, b) => Math.abs(middle(a) - at) - Math.abs(middle(b) - at));
    if (nearest) { nearest.focus(); break; }
  }
  return true;
}
