/** An input method uses Enter, Escape and the arrows for itself. Safari says so only by the key code. */
export const isComposing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229;
