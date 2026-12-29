// A control that is disabled while it works loses the focus, and so does one that a change
// takes away. Whoever uses the keyboard would be at the top of the page again.
//
// The focus comes back to a control once it can be used. When the control is gone, it goes to
// the first one in the element that has the same `data-keeps-focus` as the one around it had:
// the card of the same task, for example, in another column.
//
// Whoever uses the mouse is not followed. The keys of a card would act on it after each press.

const NAME = 'data-keeps-focus';

export interface FocusPlace {
  control: HTMLElement;
  thing?: string;
  byKeys: boolean;
}

// Where the focus was last, as long as it was brought there with the keyboard or by the page.
let last: FocusPlace | null = null;

/** Where the focus is, or will be again; null when it is nowhere. */
export function focusPlace(): FocusPlace | null {
  const control = document.activeElement;
  // A control that was disabled since says no more how it got the focus.
  if (control === last?.control || control === document.body || !(control instanceof HTMLElement)) return last;
  return { control, thing: control.closest(`[${NAME}]`)?.getAttribute(NAME) ?? undefined, byKeys: control.matches(':focus-visible') };
}

/** Gives the focus to where it was, now or as soon as that is possible. */
export function giveFocusBack(to: FocusPlace, how?: FocusOptions) {
  if (to.control.isConnected && !to.control.matches(':disabled')) to.control.focus(how);
  else last = to;
}

function restore() {
  if (!last?.byKeys || document.activeElement !== document.body) return;
  const to = last.control.isConnected ? last.control : sameThing(last.thing);
  if (to && !to.matches(':disabled')) to.focus({ preventScroll: true });
}

const sameThing = (thing?: string) =>
  thing ? document.querySelector<HTMLElement>(`[${NAME}="${CSS.escape(thing)}"] :is(a, button)`) : null;

/** Keeps the focus of the page from getting lost. Called once. */
export function keepFocus() {
  document.addEventListener('focusin', () => { last = focusPlace(); });
  document.addEventListener('pointerdown', () => { last = null; }, true);
  new MutationObserver(restore).observe(document.body, { subtree: true, childList: true, attributeFilter: ['disabled'] });
}
