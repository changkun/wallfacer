// Everything that lies over the page is a layer: a dialog, a menu, the list of
// a select. The layers form one stack, and this module alone listens for the
// keys and clicks that concern them:
//
//   - Escape closes the topmost layer and nothing else. A control inside it
//     that uses Escape itself (a rename field, the code editor) calls
//     preventDefault and is left alone.
//   - A modal layer keeps Tab inside it.
//   - A press outside a layer that is not modal closes it.
//   - A layer that closes gives the focus back to where it came from.
//   - One dialog is seen at a time: a dialog takes the place of the one that
//     opened it, and a question is asked in the dialog that is there.
//
// The page's own shortcuts rest while a layer is open; see shortcuts.ts.
//
// A page that lies over another one, such as an open task over the board, is no layer: the
// shortcuts go on, Tab leads out of it, and a press beside it is one like any other. Escape
// leaves it when no layer is open, unless somebody writes beside it. See usePageOver.
import { nextTick, onBeforeUnmount, onMounted, shallowReactive, watch, type Ref } from 'vue';
import { isComposing, isTyping } from './composing';
import { focusPlace, giveFocusBack, type FocusPlace } from './keptFocus';

interface Layer {
  panel: Ref<HTMLElement | null>;
  /** The control that opened a layer that is not modal; a press on it is no press outside. */
  anchor?: Ref<HTMLElement | null>;
  modal: boolean;
  dialog?: boolean;
  open: () => boolean;
  close: () => void;
  /** Where the focus was before. */
  cameFrom: FocusPlace | null;
}

export interface LayerOptions {
  /** Whether the page behind is out of reach while the layer is open. */
  modal: boolean;
  /** It is a dialog, which hides the dialog below it. */
  dialog?: boolean;
  /** Asks the owner to close; the owner may refuse, for instance to keep unsaved text. */
  close: () => void;
  anchor?: Ref<HTMLElement | null>;
  /** Takes the focus when the layer opens. Default: the first control in it. */
  initialFocus?: () => HTMLElement | null | undefined;
}

const stack = shallowReactive<Layer[]>([]);

interface PageOver { panel: Ref<HTMLElement | null>; leave: () => void; text: Ref<HTMLElement | null> }
/** The pages that lie over another one, the last on top. */
const over: PageOver[] = [];

/** Whether any layer is open. Reactive. */
export function layerOpen(): boolean {
  return stack.length > 0;
}

/** The dialog on which a layer lies, or would lie if it opened now. Reactive. */
export function dialogUnder(panel: Ref<HTMLElement | null>): HTMLElement | null {
  const at = stack.findIndex((l) => l.panel === panel);
  return (at < 0 ? stack : stack.slice(0, at)).findLast((l) => l.dialog)?.panel.value ?? null;
}

/** Whether another dialog has taken the place of this one. Reactive. */
export function isReplaced(panel: Ref<HTMLElement | null>): boolean {
  const at = stack.findIndex((l) => l.panel === panel);
  return at >= 0 && stack.slice(at + 1).some((l) => l.dialog);
}

const FOCUSABLE = [
  'a[href]', 'button:not([disabled])', 'textarea:not([disabled])', 'input:not([disabled])',
  'select:not([disabled])', 'summary', '[contenteditable="true"]', '[tabindex]',
].map((s) => `${s}:not([tabindex="-1"])`).join(',');

function focusables(root: HTMLElement): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(FOCUSABLE)]
    .filter((el) => el.checkVisibility?.() ?? true);
}

function keepTabInside(root: HTMLElement, e: KeyboardEvent) {
  const all = focusables(root);
  const active = document.activeElement;
  const [from, to] = e.shiftKey ? [all[0], all.at(-1)] : [all.at(-1), all[0]];
  if (to && root.contains(active) && active !== from && active !== root) return;
  e.preventDefault();
  (to ?? root).focus();
}

function onKeydown(e: KeyboardEvent) {
  const top = stack.at(-1);
  if (e.defaultPrevented || isComposing(e)) return;
  if (!top) {
    if (e.key === 'Escape') leavePage(e);
  } else if (e.key === 'Escape') {
    e.preventDefault();
    top.close();
  } else if (e.key === 'Tab' && top.modal && top.panel.value) {
    keepTabInside(top.panel.value, e);
  }
}

/**
 * While something is pulled over the page, Escape puts it back and does nothing else, whatever has the
 * focus. It returns how to stop that.
 */
export function escapePutsBack(putBack: () => void): () => void {
  const listen = (e: KeyboardEvent) => {
    if (e.key !== 'Escape') return;
    e.preventDefault();
    e.stopPropagation();
    putBack();
  };
  document.addEventListener('keydown', listen, true);
  return () => document.removeEventListener('keydown', listen, true);
}

/** The first press leaves the field in which somebody writes, and the next one the page. */
function leavePage(e: KeyboardEvent) {
  const page = over.at(-1);
  if (!page || (isTyping(e.target) && !page.panel.value?.contains(e.target as Node))) return;
  e.preventDefault();
  if (isTyping(e.target)) page.text.value?.focus({ preventScroll: true });
  else page.leave();
}

function onPointerdown(e: Event) {
  const target = e.target as Node;
  for (const layer of [...stack].reverse()) {
    if (layer.modal || layer.panel.value?.contains(target) || layer.anchor?.value?.contains(target)) return;
    layer.close();
  }
}

/** Listens for as long as there is a layer or a page over another one. */
function listen() {
  const change = stack.length || over.length ? 'addEventListener' : 'removeEventListener';
  document[change]('keydown', onKeydown as EventListener);
  document[change]('pointerdown', onPointerdown, true);
}

function push(layer: Layer) {
  stack.push(layer);
  listen();
}

function remove(layer: Layer) {
  const i = stack.indexOf(layer);
  if (i < 0) return;
  stack.splice(i, 1);
  listen();
}

/** Makes panel a layer for as long as open() is true and the component lives. */
export function useLayer(panel: Ref<HTMLElement | null>, open: () => boolean, options: LayerOptions) {
  const layer: Layer = { panel, anchor: options.anchor, modal: options.modal, dialog: options.dialog, open, close: options.close, cameFrom: null };

  async function enter() {
    // An entry of a menu that opens a dialog closes the menu in the same moment, and is gone
    // when the dialog closes.
    const closing = stack.find((l) => !l.open() && l.panel.value?.contains(document.activeElement));
    layer.cameFrom = closing ? closing.cameFrom : focusPlace();
    push(layer);
    await nextTick();
    const root = panel.value;
    if (!root || !stack.includes(layer) || root.contains(document.activeElement)) return;
    (options.initialFocus?.() ?? focusables(root)[0] ?? root).focus();
  }

  function leave() {
    if (!stack.includes(layer)) return;
    remove(layer);
    // Only when the focus would be lost: a press elsewhere has already moved it.
    const active = document.activeElement;
    const lost = !active || active === document.body || !!panel.value?.contains(active);
    if (lost && layer.cameFrom) giveFocusBack(layer.cameFrom);
    layer.cameFrom = null;
  }

  // Before the DOM changes, so that leave() still sees the focus in the panel.
  watch(open, (now) => { if (now) void enter(); else leave(); }, { immediate: true, flush: 'pre' });
  onBeforeUnmount(leave);
}

/** Where the focus was before the page over another one that has just gone. The next one takes it over. */
let before: FocusPlace | null = null;

/**
 * Makes panel a page over another one while the component lives. It gets the focus, or the part of
 * it that scrolls (text), which the keys then move, and gives it back to where it was without
 * moving what is below it. When another page over it takes its place in the same moment, that one
 * gives the focus back.
 */
export function usePageOver(panel: Ref<HTMLElement | null>, leave: () => void, text = panel) {
  const page: PageOver = { panel, leave, text };
  let cameFrom: FocusPlace | null = null;

  onMounted(() => {
    // Beside the last one the person can have pressed what opened this one.
    const active = document.activeElement;
    cameFrom = (active === document.body ? before : null) ?? focusPlace();
    before = null;
    over.push(page);
    listen();
    const isTaken = [panel, ...stack.map((l) => l.panel)].some((p) => p.value?.contains(document.activeElement));
    if (!isTaken) text.value?.focus({ preventScroll: true });
  });
  onBeforeUnmount(() => {
    over.splice(over.indexOf(page), 1);
    listen();
    before = cameFrom;
    // What is below it can have the focus only once it is shown again.
    void nextTick(() => {
      const active = document.activeElement;
      if (before && (!active || active === document.body)) giveFocusBack(before, { preventScroll: true });
      before = null;
    });
  });
}
