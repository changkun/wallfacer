/** An input method uses Enter, Escape and the arrows for itself. Safari says so only by the key code. */
export const isComposing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229;

/** Whether a key goes into a text. */
export function isTyping(target: EventTarget | null): boolean {
  return target instanceof HTMLElement
    && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
}
