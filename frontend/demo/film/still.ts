// The console moves the focus and scrolls to what it shows. The browser would take both further, to
// the page around the window, where somebody may be reading something else.

/** The parts around an element that scroll, from the inside out. */
function* scrollers(el: Element) {
  for (let up = el.parentElement; up; up = up.parentElement) {
    const { overflowX, overflowY } = getComputedStyle(up);
    if (/auto|scroll|hidden/.test(overflowX + overflowY) && (up.scrollHeight > up.clientHeight || up.scrollWidth > up.clientWidth)) yield up;
  }
}

/** How far a part has to scroll so that something from `start` to `end` is where it should be. */
function way(where: ScrollLogicalPosition, start: number, end: number, from: number, to: number): number {
  if (where === 'start') return start - from;
  if (where === 'end') return end - to;
  if (where === 'center') return (start + end - from - to) / 2;
  if (start >= from && end <= to) return 0;
  return end - start > to - from || start < from ? start - from : end - to;
}

/** Has `scrollIntoView` end at the edge of the window. */
export function keepScrollInside() {
  Element.prototype.scrollIntoView = function scrollIntoView(how: boolean | ScrollIntoViewOptions = true) {
    const { block = 'start', inline = 'nearest', behavior } = typeof how === 'object' ? how : { block: how ? 'start' as const : 'end' as const };
    let { top, bottom, left, right } = this.getBoundingClientRect();
    const margin = parseFloat(getComputedStyle(this).scrollMarginTop) || 0;
    top -= margin;
    for (const part of scrollers(this)) {
      const box = part.getBoundingClientRect();
      const [y, x] = [box.top + part.clientTop, box.left + part.clientLeft];
      const down = Math.max(-part.scrollTop, Math.min(way(block, top, bottom, y, y + part.clientHeight), part.scrollHeight - part.clientHeight - part.scrollTop));
      const across = Math.max(-part.scrollLeft, Math.min(way(inline, left, right, x, x + part.clientWidth), part.scrollWidth - part.clientWidth - part.scrollLeft));
      if (down || across) part.scrollBy({ top: down, left: across, behavior });
      [top, bottom, left, right] = [top - down, bottom - down, left - across, right - across];
    }
  };
}

/** Nothing gets the focus, until what is returned is called. */
export function holdFocus(): () => void {
  const { focus } = HTMLElement.prototype;
  HTMLElement.prototype.focus = () => {};
  return () => { HTMLElement.prototype.focus = focus; };
}
