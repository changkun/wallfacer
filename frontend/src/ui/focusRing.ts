// The frame around the control that has the focus is for whoever moves the focus with keys.
// `:focus-visible` alone says more than that: any key makes it true for what was clicked before,
// also the ⌘ of a shortcut, and so does focus that the console sets when a dialog closes. So the
// frame has a color (--focus-ring) only from the first Tab or arrow that moves the focus to the
// next press of the pointer.

const MOVES = new Set(['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Home', 'End', 'PageUp', 'PageDown']);

/** Notes on the page whether the focus is moved with keys. */
export function ringForKeys() {
  let moving = false;
  const still = () => { moving = false; };
  document.addEventListener('keydown', (e) => { moving = MOVES.has(e.key) && !e.metaKey && !e.ctrlKey && !e.altKey; }, true);
  document.addEventListener('keyup', still, true);
  window.addEventListener('blur', still);
  document.addEventListener('focusin', () => { if (moving) document.documentElement.dataset.keys = ''; });
  document.addEventListener('pointerdown', () => { still(); delete document.documentElement.dataset.keys; }, true);
}
